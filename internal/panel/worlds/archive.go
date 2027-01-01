package worlds

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/panel/httpx"
)

// Everything in the archive is chosen by a stranger. This file only reads it;
// what it lets through goes to the node as a tar of plain files, and the node
// checks that again with the extractor it uses for everything.
const (
	maxIndex    = 32 << 20 // of the zip, which archive/zip keeps in memory
	maxEntries  = 300_000
	maxUnpacked = 64 << 30
	maxLevelDat = 16 << 20
	maxName     = 1024
	maxLevels   = 500
	readTime    = time.Minute
	maxShown    = 20 // names in one list
)

// Java Edition moved dimensions and players to other folders in 26.1.
// https://www.minecraft.net/en-us/article/minecraft-java-edition-26-1
const newLayout = "26.1"

// What a world consists of. Mods, plugins and people leave other things in the
// same folder, and an update to 26.1 may leave old folders; they stay behind.
var (
	everParts = []string{"level.dat", "level.dat_old", "icon.png", "uid.dat", "paper-world.yml", "data", "dimensions", "datapacks", "generated"}
	oldParts  = append([]string{"region", "entities", "poi", "DIM-1", "DIM1", "playerdata", "advancements", "stats", "structures", "resources.zip"}, everParts...)
	newParts  = append([]string{"players", "resourcepacks"}, everParts...)
)

// Paper keeps these with the Overworld since 26.1, and the game itself looks for
// them in the world. https://docs.papermc.io/paper/migration/#to-vanilla
var paperMoved = []string{"game_rules.dat", "scheduled_events.dat", "wandering_trader.dat", "weather.dat", "world_gen_settings.dat"}

const overworldData = "dimensions/minecraft/overworld/data/minecraft/"

type uuid [16]byte

func (u uuid) String() string {
	h := hex.EncodeToString(u[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

type entry struct {
	file *zip.File
	name string // clean, with slashes
}

// item is a file of the archive and its place in the server's directory.
type item struct {
	file *zip.File
	to   string
}

type world struct {
	api.WorldPreview
	base    string // folder of level.dat, "" or ending in "/"
	modern  bool   // the folders of 26.1
	nether  string // folders beside it that hold a dimension, as Bukkit servers had them before 26.1; "" = none
	end     string
	entries []entry
	plans   map[string][]item // by template
	sizes   map[string]int64
}

func refuse(format string, a ...any) error {
	e := httpx.Conflict(format, a...)
	return httpx.Invalid(e.Body.Message, nil)
}

var (
	errNoZip  = refuse("This is not a zip file, or it is damaged. Pack the world as zip and try again.")
	errBroken = refuse("The zip is damaged. Make or download it again.")
	errBig    = refuse("This world is too large to bring over here. Unpacked, at most 64 GB are possible.")
)

type indexReader struct {
	r    io.ReaderAt
	left int64 // -1 = no limit any more
}

func (c *indexReader) ReadAt(p []byte, off int64) (int, error) {
	if c.left >= 0 {
		if c.left -= int64(len(p)); c.left < 0 {
			return 0, refuse("This zip holds too many files.")
		}
	}
	return c.r.ReadAt(p, off)
}

// trailer checks what the end of a zip claims about its index, the way
// archive/zip finds it. That one makes room for the claimed number of files
// before it has seen a single one.
func trailer(src io.ReaderAt, size int64) (index int64, files int, err error) {
	const endLen, locatorLen, end64Len = 22, 20, 56
	var tail []byte
	at := -1
	for _, n := range []int64{1 << 10, 65 << 10} {
		tail = make([]byte, min(n, size))
		if _, err := src.ReadAt(tail, size-int64(len(tail))); err != nil && err != io.EOF {
			return 0, 0, err
		}
		if at = bytes.LastIndex(tail[:max(0, len(tail)-endLen+4)], []byte("PK\x05\x06")); at >= 0 {
			break
		}
	}
	if at < 0 {
		return 0, 0, errNoZip
	}
	le := binary.LittleEndian
	end := tail[at:]
	where := size - int64(len(tail)) + int64(at) // of the record after the index
	records, length, offset := uint64(le.Uint16(end[10:])), uint64(le.Uint32(end[12:])), uint64(le.Uint32(end[16:]))
	if records == 0xffff || length == 0xffff || length == 0xffffffff || offset == 0xffffffff {
		locator, end64 := make([]byte, locatorLen), make([]byte, end64Len)
		if where >= locatorLen {
			if _, err := src.ReadAt(locator, where-locatorLen); err != nil {
				return 0, 0, err
			}
		}
		if string(locator[:4]) == "PK\x06\x07" {
			p := le.Uint64(locator[8:])
			if p > uint64(where) {
				return 0, 0, errNoZip
			}
			if _, err := src.ReadAt(end64, int64(p)); err != nil || string(end64[:4]) != "PK\x06\x06" {
				return 0, 0, errNoZip
			}
			where = int64(p)
			records, length, offset = le.Uint64(end64[32:]), le.Uint64(end64[40:]), le.Uint64(end64[48:])
		}
	}
	const header = 46 // the least that the index holds about one file
	switch {
	case records > maxEntries || length > maxIndex:
		return 0, 0, refuse("This zip holds too many files.")
	case length > uint64(where) || offset > uint64(where)-length || records*header > length:
		return 0, 0, errNoZip
	}
	return int64(length), int(records), nil
}

// read looks at the archive without unpacking more of it than level.dat.
func read(ctx context.Context, src io.ReaderAt, size int64) (*world, error) {
	ctx, cancel := context.WithTimeout(ctx, readTime)
	defer cancel()
	length, files, err := trailer(src, size)
	if err != nil {
		return nil, err
	}
	index := &indexReader{src, length + 1<<20} // and what is read to find and to end it
	zr, err := zip.NewReader(index, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // names are checked below
		if e := (*httpx.Error)(nil); errors.As(err, &e) {
			return nil, err
		}
		return nil, errNoZip
	}
	if len(zr.File) != files {
		return nil, errNoZip
	}
	index.left = -1
	w := &world{}
	if err := w.list(ctx, zr); err != nil {
		return nil, err
	}
	level, err := w.find()
	if err != nil {
		return nil, err
	}
	data, err := readLevel(level)
	if err != nil {
		return nil, err
	}
	err = w.describe(ctx, data)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return w, err
}

func (w *world) list(ctx context.Context, zr *zip.Reader) error {
	var total uint64
	seen := map[string]bool{}
	for i, f := range zr.File {
		if i%1024 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		name := strings.ReplaceAll(f.Name, `\`, "/") // some Windows tools do that
		if len(name) > maxName || strings.IndexByte(name, 0) >= 0 || strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
			return refuse("The zip contains an unsafe path: %s", show(name))
		}
		mode := f.Mode()
		if t := mode.Type(); t != 0 && t != fs.ModeDir {
			return refuse("The zip contains a link, which a world never has: %s", show(name))
		}
		if mode.IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		if f.Flags&1 != 0 {
			return refuse("This zip has a password. Pack the world again without one.")
		}
		if total += f.UncompressedSize64; f.UncompressedSize64 > maxUnpacked || total > maxUnpacked {
			return errBig
		}
		name = path.Clean(name)
		if seen[name] {
			return refuse("The zip contains a file twice: %s", show(name))
		}
		seen[name] = true
		w.entries = append(w.entries, entry{f, name})
	}
	return nil
}

func under(name, dir string) (rest string, ok bool) { return strings.CutPrefix(name, dir) }

// any tells whether a file lies somewhere under dir.
func (w *world) any(dir string, match func(rest string) bool) bool {
	return slices.ContainsFunc(w.entries, func(e entry) bool {
		rest, ok := under(e.name, dir)
		return ok && (match == nil || match(rest))
	})
}

func (w *world) terrain(dir string) bool {
	return w.any(dir, func(rest string) bool { return strings.HasSuffix(rest, ".mca") })
}

// find settles which folder is the world. Bukkit servers before 26.1 have three
// for one world: world, world_nether and world_the_end.
func (w *world) find() (*zip.File, error) {
	levels := map[string]*zip.File{}
	for _, e := range w.entries {
		if dir, file := path.Split(e.name); file == "level.dat" && !strings.HasPrefix(e.name, "__MACOSX/") {
			levels[dir] = e.file
		}
	}
	if len(levels) > maxLevels {
		return nil, refuse("There is more than one world in this zip: %s. Pack only the folder of the one you want.", "…")
	}
	var roots []string
	for dir := range levels {
		inside := false // a copy in a world, or a part of one
		for other := range levels {
			inside = inside || other != dir && strings.HasPrefix(dir, other)
		}
		for _, suffix := range []string{"_nether/", "_the_end/"} {
			if main, ok := strings.CutSuffix(dir, suffix); ok && levels[main+"/"] != nil {
				inside = true
			}
		}
		if !inside {
			roots = append(roots, dir)
		}
	}
	slices.Sort(roots)
	switch {
	case len(roots) == 0:
		return nil, refuse("There is no world of Minecraft: Java Edition in this zip: no folder in it has a level.dat.")
	case len(roots) > 1:
		names := make([]string, 0, 5)
		for _, r := range roots[:min(len(roots), 5)] {
			names = append(names, show(cmp.Or(strings.TrimSuffix(r, "/"), "/")))
		}
		return nil, refuse("There is more than one world in this zip: %s. Pack only the folder of the one you want.", strings.Join(names, ", "))
	}
	w.base = roots[0]
	if w.any(w.base+"db/", nil) || w.any(w.base+"levelname.txt", nil) {
		return nil, refuse("This is a world of Minecraft: Bedrock Edition. Only worlds of Java Edition can be brought over.")
	}
	return levels[w.base], nil
}

func readLevel(f *zip.File) (compound, error) {
	bad := refuse("The level.dat of this world cannot be read, so nobody knows which Minecraft it needs. Open the world once in the game and pack it again.")
	if f.UncompressedSize64 > maxLevelDat {
		return nil, bad
	}
	r, err := f.Open()
	if err != nil {
		return nil, bad
	}
	defer r.Close()
	c, err := readNBT(r)
	if err != nil || c.at("Data") == nil {
		return nil, bad
	}
	return c, nil
}

var release = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,3}){1,2}$`)

// compare orders releases: 1.9 < 1.21.11 < 26.1.
func compare(a, b string) int {
	number := func(s string) []int {
		var out []int
		for part := range strings.SplitSeq(s, ".") {
			n, _ := strconv.Atoi(part)
			out = append(out, n)
		}
		return out
	}
	return slices.Compare(number(a), number(b))
}

func (w *world) describe(ctx context.Context, level compound) error {
	data := level.at("Data")
	version := data.at("Version")
	w.Name = show(data.text("LevelName"))
	w.Version = version.text("Name")
	id := version.number("Id")
	switch {
	case id == 0 || w.Version == "":
		return refuse("This world was last opened before Minecraft 1.9 and does not say in which version. Open it once in a newer version of the game and pack it again.")
	case version.number("Snapshot") != 0 || !release.MatchString(w.Version):
		return refuse("This world was last opened in %s, which is not a release of Minecraft. Worlds of snapshots, pre-releases and modified versions cannot be brought over.", show(w.Version))
	case data.number("DataVersion") != id:
		return refuse("The level.dat of this world contradicts itself about its version, so it cannot be brought over.")
	}
	if ms := data.number("LastPlayed"); ms > 0 && ms < time.Now().AddDate(1, 0, 0).UnixMilli() {
		at := time.UnixMilli(ms).UTC()
		w.LastPlayed = &at
	}
	w.modern = compare(w.Version, newLayout) >= 0
	w.rules(data)
	w.Hardcore = data.number("hardcore") != 0 || data.at("difficulty_settings").number("hardcore") != 0
	if err := w.mods(level); err != nil {
		return err
	}
	if err := w.sides(data.text("Bukkit.Version")); err != nil {
		return err
	}
	// Everything that people read comes from what will be copied.
	w.plans, w.sizes = map[string][]item{}, map[string]int64{}
	for i, template := range []string{vanilla, paper} {
		plan := w.plan(template == paper)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c := contents(plan)
		if i == 0 {
			w.Nether, w.End = c.nether, c.end
			w.DataPacks, w.DataPackCount = shown(c.packs)
			w.players(data, c.players)
		} else if c.nether != w.Nether || c.end != w.End || len(c.packs) != w.DataPackCount {
			return errBroken // plan would have a fault
		}
		w.plans[template], w.sizes[template] = plan, c.size
	}
	w.leftOut()
	return nil
}

var (
	modes        = []string{"survival", "creative", "adventure", "spectator"}
	difficulties = []string{"peaceful", "easy", "normal", "hard"}
)

// rules are the two settings of the world that a server takes from its own.
func (w *world) rules(data compound) {
	if n, ok := data["GameType"].(int64); ok && n >= 0 && int(n) < len(modes) {
		w.GameMode = modes[n]
	}
	if n, ok := data["Difficulty"].(int64); ok && n >= 0 && int(n) < len(difficulties) { // until 1.21.11
		w.Difficulty = difficulties[n]
	}
	if d := data.at("difficulty_settings").text("difficulty"); slices.Contains(difficulties, d) {
		w.Difficulty = d
	}
}

// sides finds the copies of each dimension and settles which one counts. Where
// that is not certain, it refuses: a wrong guess looks like a lost Nether.
func (w *world) sides(server string) error {
	if !w.terrain(w.base + map[bool]string{false: "region/", true: "dimensions/minecraft/overworld/region/"}[w.modern]) {
		return refuse("The Overworld is missing from this zip. Pack the whole folder of the world.")
	}
	main := strings.TrimSuffix(w.base, "/")
	for _, d := range []struct {
		name, old, now, suffix string
		side                   *string
	}{{"Nether", "DIM-1/", "the_nether/", "_nether/", &w.nether}, {"End", "DIM1/", "the_end/", "_the_end/", &w.end}} {
		now := w.base + "dimensions/minecraft/" + d.now
		beside := ""
		if main != "" && w.terrain(main+d.suffix) {
			beside = main + d.suffix
		}
		inNew, inOld := w.terrain(now), w.terrain(w.base+d.old)
		if w.modern {
			switch {
			case beside != "" && (strings.Contains(server, "Spigot") || strings.Contains(server, "CraftBukkit")):
				return refuse("Spigot keeps the %s of this world in a folder of its own, %s. Merge it into the world first, as its documentation says, or take that folder out of the zip if it is only left over.", d.name, show(strings.TrimSuffix(beside, "/")))
			case !inNew && (beside != "" || inOld):
				where := w.base + d.old
				if beside != "" {
					where = beside
				}
				return refuse("The %s of this world is only in %s, where Minecraft %s does not look for it. Open the world once in the game or on its server, so that it is moved, and pack it again.", d.name, show(strings.TrimSuffix(where, "/")), w.Version)
			}
			continue // others are left over from the update to 26.1, and stay behind
		}
		switch {
		case inNew:
			return refuse("The %s of this world is in %s, where Minecraft %s does not look for it. Open the world once in the version you play and pack it again.", d.name, show(strings.TrimSuffix(now, "/")), w.Version)
		case beside != "" && inOld:
			return refuse("There are two copies of the %s in this zip, %s and %s, and only you can tell which is right. Paper and Spigot use the second. Take the other one out and pack the world again.", d.name, show(w.base+strings.TrimSuffix(d.old, "/")), show(strings.TrimSuffix(beside, "/")))
		case beside != "" && !w.terrain(beside+d.old+"region/"):
			return refuse("The folder %s looks like the %s of this world, but has other contents. Take it out of the zip if it does not belong to it.", show(strings.TrimSuffix(beside, "/")), d.name)
		}
		*d.side = beside
	}
	return nil
}

// summary is what a plan brings along.
type summary struct {
	size        int64
	nether, end bool
	packs       map[string]bool
	players     map[string]string // by UUID: account|name
}

func contents(plan []item) summary {
	c := summary{packs: map[string]bool{}, players: map[string]string{}}
	for _, i := range plan {
		c.size += int64(i.file.UncompressedSize64)
		if strings.HasSuffix(i.to, ".mca") {
			dir := path.Dir(i.to)
			c.nether = c.nether || slices.Contains([]string{"world/DIM-1/region", "world_nether/DIM-1/region", "world/dimensions/minecraft/the_nether/region"}, dir)
			c.end = c.end || slices.Contains([]string{"world/DIM1/region", "world_the_end/DIM1/region", "world/dimensions/minecraft/the_end/region"}, dir)
		}
		rest, ok := under(i.to, "world/")
		if !ok {
			continue
		}
		if pack, ok := under(rest, "datapacks/"); ok {
			first, inside, _ := strings.Cut(pack, "/")
			// Bukkit servers make an empty one of this name.
			if first != ".DS_Store" && (first != "bukkit" || inside != "pack.mcmeta") {
				c.packs[first] = true
			}
		}
		if strings.HasPrefix(rest, "data/functions/") { // until 1.12
			c.packs["data/functions"] = true
		}
		if m := playerFile.FindStringSubmatch(rest); m != nil {
			c.players[m[2]] = "account"
			if m[3] == "3" {
				c.players[m[2]] = "name"
			}
		}
	}
	return c
}

// Servers that only add plugins. Any other name in ServerBrands may be a mod loader.
var plainBrands = []string{"vanilla", "craftbukkit", "bukkit", "spigot", "paper", "purpur", "folia", "pufferfish", "leaf", "leaves"}

var loaderIDs = []string{"minecraft", "forge", "neoforge", "fml", "mcp", "fabric", "fabricloader", "java"}

var oldModDimension = regexp.MustCompile(`^DIM-?[0-9]+/`)

// mods refuses worlds that need mods. Without them the game throws away every
// block and item it does not know, for good.
func (w *world) mods(level compound) error {
	data := level.at("Data")
	// A few names say enough; an archive can hold hundreds of thousands.
	const enough = 5
	var names []string
	add := func(name string) {
		if len(names) > enough {
			return
		}
		if name = show(name); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	loader := ""
	for _, c := range []compound{level.at("fml"), level.at("FML"), data.at("fml"), data.at("FML")} {
		if c == nil {
			continue
		}
		loader = "Forge"
		for _, m := range slices.Concat(c.compounds("LoadingModList"), c.compounds("ModList")) {
			if id := m.text("ModId"); !slices.Contains(loaderIDs, strings.ToLower(id)) {
				add(id)
			}
		}
	}
	for _, p := range slices.Concat(data.at("DataPacks").texts("Enabled"), data.at("DataPacks").texts("Disabled")) {
		for _, prefix := range []string{"mod:", "mod/"} {
			if id, ok := strings.CutPrefix(p, prefix); ok && !slices.Contains(loaderIDs, id) {
				add(id)
			}
		}
	}
	for _, b := range data.texts("ServerBrands") {
		if b = strings.ToLower(b); !slices.Contains(plainBrands, b) && loader == "" {
			loader = cmp.Or(map[string]string{"fabric": "Fabric", "quilt": "Quilt", "forge": "Forge", "neoforge": "NeoForge"}[b], show(b))
		}
	}
	beside := path.Dir(strings.TrimSuffix(w.base, "/")) + "/"
	if beside = strings.TrimPrefix(beside, "./"); w.base != "" {
		for _, e := range w.entries {
			if len(names) > enough {
				break
			}
			if rest, ok := under(e.name, beside+"mods/"); ok && strings.HasSuffix(rest, ".jar") {
				add(path.Base(rest))
			}
		}
	}
	packs := w.any(w.base+"datapacks/", nil)
	for _, e := range w.entries {
		rest, ok := under(e.name, w.base)
		if !ok {
			continue
		}
		if len(names) > enough {
			break
		}
		if dim := oldModDimension.FindString(rest); dim != "" && dim != "DIM-1/" && dim != "DIM1/" {
			add(strings.TrimSuffix(dim, "/"))
		}
		// Data packs can bring dimensions too, and those come along.
		if dim, ok := under(rest, "dimensions/"); ok && !packs && !strings.HasPrefix(dim, "minecraft/") {
			space, _, _ := strings.Cut(dim, "/")
			add(space)
		}
	}
	if len(names) > 0 {
		more := ""
		if len(names) > enough {
			more = " …"
		}
		return refuse("This world needs mods, and they cannot be brought over: %s. Without them, every block and item of theirs would be gone for good.",
			strings.Join(names[:min(len(names), enough)], ", ")+more)
	}
	w.Loader = loader
	return nil
}

var playerFile = regexp.MustCompile(`^(playerdata|players/data)/([0-9a-f]{8}-[0-9a-f]{4}-([0-9a-f])[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12})\.dat$`)

// players counts whose things are in the world. A server finds them by UUID:
// that of the account (version 4), or, without account checks, one made from
// the name (version 3).
func (w *world) players(data compound, kinds map[string]string) {
	for _, k := range kinds {
		if k == "name" {
			w.Players.ByName++
		} else {
			w.Players.ByAccount++
		}
	}
	// Who played it alone: until 1.21.11 a copy of the player in level.dat, and
	// since 26.1 only the UUID. A dedicated server ignores both.
	var owner uuid
	alone := data.at("Player")
	switch id := data["singleplayer_uuid"].(type) {
	case uuid:
		owner = id
	default:
		if alone == nil {
			return
		}
		if id, ok := alone["UUID"].(uuid); ok {
			owner = id
		} else { // until 1.15
			most, least := uint64(alone.number("UUIDMost")), uint64(alone.number("UUIDLeast"))
			for i := range 8 {
				owner[i], owner[8+i] = byte(most>>(56-8*i)), byte(least>>(56-8*i))
			}
		}
	}
	w.Players.Owner = cmp.Or(kinds[owner.String()], "lost")
}

func shown(set map[string]bool) ([]string, int) {
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, cmp.Or(show(n), "?"))
	}
	slices.Sort(names)
	return names[:min(len(names), maxShown)], len(set)
}

// leftOut lists what is in the zip and stays there.
func (w *world) leftOut() {
	taken := map[*zip.File]bool{}
	for _, plan := range w.plans {
		for _, i := range plan {
			taken[i.file] = true
		}
	}
	beside, name := path.Split(strings.TrimSuffix(w.base, "/"))
	set := map[string]bool{}
	for _, e := range w.entries {
		switch file := path.Base(e.name); {
		case taken[e.file], file == "session.lock", file == ".DS_Store", strings.HasPrefix(e.name, "__MACOSX/"):
			continue
		}
		if rest, ok := under(e.name, w.base); ok {
			first, _, _ := strings.Cut(rest, "/")
			set[strings.TrimPrefix(name+"/"+first, "/")] = true
		} else {
			rest, _ := under(e.name, beside)
			first, _, _ := strings.Cut(rest, "/")
			set[first] = true
		}
	}
	w.LeftOut, w.LeftOutCount = shown(set)
}

// plan maps files of the archive to where the server looks for them; sides has
// made sure that there is one copy of each dimension. Paper
// moves the dimensions of a single-player world by itself at the first start,
// and gets those of another Paper as they are.
func (w *world) plan(paper bool) []item {
	parts := oldParts
	if w.modern {
		parts = newParts
	}
	byPaper := map[string]bool{} // what is taken from the folder of the Overworld instead
	if w.modern && !paper {
		for _, name := range paperMoved {
			if w.any(w.base+overworldData+name, func(rest string) bool { return rest == "" }) {
				byPaper["data/minecraft/"+name] = true
			}
		}
	}
	var out []item
	for _, e := range w.entries {
		if rest, ok := under(e.name, w.base); ok {
			first, _, _ := strings.Cut(rest, "/")
			if !slices.Contains(parts, first) || path.Base(rest) == "session.lock" || byPaper[rest] {
				continue
			}
			if first == "DIM-1" && w.nether != "" || first == "DIM1" && w.end != "" {
				continue // no terrain in it, or sides would have refused
			}
			if moved, ok := under(rest, overworldData); ok && byPaper["data/minecraft/"+moved] {
				rest = "data/minecraft/" + moved
			}
			out = append(out, item{e.file, "world/" + rest})
			continue
		}
		for _, side := range []struct{ from, dim, to string }{{w.nether, "DIM-1", "world_nether/"}, {w.end, "DIM1", "world_the_end/"}} {
			rest, ok := under(e.name, side.from)
			if side.from == "" || !ok {
				continue
			}
			first, _, _ := strings.Cut(rest, "/")
			if paper && slices.Contains(parts, first) && path.Base(rest) != "session.lock" {
				out = append(out, item{e.file, side.to + rest})
			} else if !paper && first == side.dim {
				out = append(out, item{e.file, "world/" + rest})
			}
		}
	}
	return out
}

// verify reads everything once, before anything is made with it: archive/zip
// compares sizes and checksums on the way.
func verify(ctx context.Context, items []item, progress func(int64)) error {
	buf := make([]byte, 256<<10)
	for _, i := range items {
		r, err := i.file.Open()
		if err == nil {
			_, err = io.CopyBuffer(struct{ io.Writer }{io.Discard}, reader{ctx, r, progress}, buf)
			r.Close()
		}
		if err != nil {
			return blame(ctx, err)
		}
	}
	return nil
}

func blame(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, zip.ErrAlgorithm):
		return refuse("This zip uses a compression that is not supported. Pack the world again with the normal method, Deflate.")
	}
	return errBroken
}

// reader ends with ctx and counts.
type reader struct {
	ctx      context.Context
	r        io.Reader
	progress func(int64)
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(p)
	if n > 0 {
		r.progress(int64(n))
	}
	return n, err
}

var colours = regexp.MustCompile(`§.`)

// show makes a name from the archive fit for people: one short line without
// characters that reorder text.
func show(s string) string {
	s = colours.ReplaceAllString(strings.ToValidUTF8(s, "?"), "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80]) + "…"
	}
	return s
}

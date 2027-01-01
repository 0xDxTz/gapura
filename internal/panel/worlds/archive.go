package worlds

import (
	"archive/zip"
	"cmp"
	"context"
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
	maxShown    = 20 // names in one list
)

// Java Edition moved dimensions and players to other folders in 26.1.
// https://www.minecraft.net/en-us/article/minecraft-java-edition-26-1
const newLayout = "26.1"

// What a world consists of, old and new layout. Mods, plugins and people leave
// other things in the same folder; they stay behind.
var worldParts = []string{
	"level.dat", "level.dat_old", "icon.png", "uid.dat", "paper-world.yml", "resources.zip",
	"region", "entities", "poi", "data", "dimensions", "DIM-1", "DIM1",
	"playerdata", "players", "advancements", "stats",
	"datapacks", "generated", "structures", "resourcepacks",
}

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
	nether  string // of Bukkit servers before 26.1: the folders beside it
	end     string
	entries []entry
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

// read looks at the archive without unpacking more of it than level.dat.
func read(src io.ReaderAt, size int64) (*world, error) {
	index := &indexReader{src, maxIndex}
	zr, err := zip.NewReader(index, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // names are checked below
		if e := (*httpx.Error)(nil); errors.As(err, &e) {
			return nil, err
		}
		return nil, errNoZip
	}
	index.left = -1
	w := &world{}
	if err := w.list(zr); err != nil {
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
	return w, w.describe(data)
}

func (w *world) list(zr *zip.Reader) error {
	if len(zr.File) > maxEntries {
		return refuse("This zip holds too many files.")
	}
	var total uint64
	seen := map[string]bool{}
	for _, f := range zr.File {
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
	if main := strings.TrimSuffix(w.base, "/"); main != "" {
		if dir := main + "_nether/"; w.terrain(dir + "DIM-1/region/") {
			w.nether = dir
		}
		if dir := main + "_the_end/"; w.terrain(dir + "DIM1/region/") {
			w.end = dir
		}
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

func (w *world) describe(level compound) error {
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
	w.Hardcore = data.number("hardcore") != 0 || data.at("difficulty_settings").number("hardcore") != 0
	if err := w.mods(level); err != nil {
		return err
	}
	if err := w.dimensions(); err != nil {
		return err
	}
	w.players(data)
	w.packs()
	w.leftOut()
	for _, i := range w.plan(false) {
		w.SizeBytes += int64(i.file.UncompressedSize64)
	}
	return nil
}

func (w *world) dimensions() error {
	modern := w.base + "dimensions/minecraft/"
	w.Nether = w.nether != "" || w.terrain(w.base+"DIM-1/region/") || w.terrain(modern+"the_nether/region/")
	w.End = w.end != "" || w.terrain(w.base+"DIM1/region/") || w.terrain(modern+"the_end/region/")
	split := w.nether != "" || w.end != ""
	if compare(w.Version, newLayout) >= 0 {
		if !w.terrain(modern + "overworld/region/") {
			return refuse("The Overworld is missing from this zip. Pack the whole folder of the world.")
		}
		if split && !w.terrain(modern+"the_nether/region/") && !w.terrain(modern+"the_end/region/") {
			return refuse("The Nether and the End of this world are in folders of their own, as Spigot keeps them. Merge them into the world first, as its documentation says.")
		}
		w.nether, w.end = "", "" // left over from before the update to 26.1
		return nil
	}
	if !w.terrain(w.base + "region/") {
		return refuse("The Overworld is missing from this zip. Pack the whole folder of the world.")
	}
	return nil
}

// Servers that only add plugins. Any other name in ServerBrands may be a mod loader.
var plainBrands = []string{"vanilla", "craftbukkit", "bukkit", "spigot", "paper", "purpur", "folia", "pufferfish", "leaf", "leaves"}

var loaderIDs = []string{"minecraft", "forge", "neoforge", "fml", "mcp", "fabric", "fabricloader", "java"}

var oldModDimension = regexp.MustCompile(`^DIM-?[0-9]+/`)

// mods refuses worlds that need mods. Without them the game throws away every
// block and item it does not know, for good.
func (w *world) mods(level compound) error {
	data := level.at("Data")
	var names []string
	add := func(name string) {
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
		if len(names) > 5 {
			more = " …"
		}
		return refuse("This world needs mods, and they cannot be brought over: %s. Without them, every block and item of theirs would be gone for good.",
			strings.Join(names[:min(len(names), 5)], ", ")+more)
	}
	w.Loader = loader
	return nil
}

var playerFile = regexp.MustCompile(`^(playerdata|players/data)/([0-9a-f]{8}-[0-9a-f]{4}-([0-9a-f])[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12})\.dat$`)

// players counts whose things are in the world. A server finds them by UUID:
// that of the account (version 4), or, without account checks, one made from
// the name (version 3).
func (w *world) players(data compound) {
	kinds := map[string]string{}
	for _, e := range w.entries {
		rest, ok := under(e.name, w.base)
		if !ok {
			continue
		}
		if m := playerFile.FindStringSubmatch(rest); m != nil {
			kinds[m[2]] = "account"
			if m[3] == "3" {
				kinds[m[2]] = "name"
			}
		}
	}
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

func (w *world) packs() {
	set := map[string]bool{}
	for _, e := range w.entries {
		rest, ok := under(e.name, w.base)
		if !ok {
			continue
		}
		if pack, ok := under(rest, "datapacks/"); ok {
			first, inside, _ := strings.Cut(pack, "/")
			// Bukkit servers make an empty one of this name.
			if first != ".DS_Store" && (first != "bukkit" || inside != "pack.mcmeta") {
				set[first] = true
			}
		}
		if strings.HasPrefix(rest, "data/functions/") { // until 1.12
			set["data/functions"] = true
		}
	}
	w.DataPacks, w.DataPackCount = shown(set)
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
	for _, i := range append(w.plan(false), w.plan(true)...) {
		taken[i.file] = true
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

// plan maps files of the archive to where the server looks for them. Paper
// moves the dimensions of a single-player world by itself at the first start,
// and gets those of another Paper as they are.
func (w *world) plan(paper bool) []item {
	modern := compare(w.Version, newLayout) >= 0
	byPaper := map[string]bool{} // what is taken from the folder of the Overworld instead
	if modern && !paper {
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
			if !slices.Contains(worldParts, first) || path.Base(rest) == "session.lock" || byPaper[rest] {
				continue
			}
			if first == "DIM-1" && w.nether != "" || first == "DIM1" && w.end != "" {
				continue // made by a vanilla server that did not see Paper's folders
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
			if paper && slices.Contains(worldParts, first) && path.Base(rest) != "session.lock" {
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

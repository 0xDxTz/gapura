package worlds

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The smallest writer of NBT that makes a level.dat.
type pair struct {
	name  string
	value any
}

func nbtValue(b *bytes.Buffer, v any) {
	text := func(s string) {
		binary.Write(b, binary.BigEndian, uint16(len(s)))
		b.WriteString(s)
	}
	switch v := v.(type) {
	case int8, int32, int64:
		binary.Write(b, binary.BigEndian, v)
	case string:
		text(v)
	case uuid:
		binary.Write(b, binary.BigEndian, int32(4))
		b.Write(v[:])
	case []any:
		kind := byte(0)
		if len(v) > 0 {
			kind = nbtTag(v[0])
		}
		b.WriteByte(kind)
		binary.Write(b, binary.BigEndian, int32(len(v)))
		for _, x := range v {
			nbtValue(b, x)
		}
	case []pair:
		for _, p := range v {
			b.WriteByte(nbtTag(p.value))
			text(p.name)
			nbtValue(b, p.value)
		}
		b.WriteByte(0)
	}
}

func nbtTag(v any) byte {
	switch v.(type) {
	case int8:
		return 1
	case int32:
		return 3
	case int64:
		return 4
	case string:
		return 8
	case []any:
		return 9
	case []pair:
		return 10
	case uuid:
		return 11
	}
	panic("no tag")
}

func gz(b []byte) string {
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	zw.Write(b)
	zw.Close()
	return out.String()
}

// level is a level.dat whose Data holds more besides the version.
func level(version string, id int32, more ...pair) string {
	return levelWith(nil, version, id, more...)
}

func levelWith(root []pair, version string, id int32, more ...pair) string {
	data := append([]pair{{"LevelName", "§cOld\u202e home"}, {"DataVersion", id}, {"LastPlayed", int64(1_790_000_000_000)},
		{"Version", []pair{{"Id", id}, {"Name", version}, {"Series", "main"}, {"Snapshot", int8(0)}}}}, more...)
	var b bytes.Buffer
	b.Write([]byte{10, 0, 0})
	nbtValue(&b, append([]pair{{"Data", data}}, root...))
	return gz(b.Bytes())
}

type file struct {
	name, content string
	mode          fs.FileMode
}

func files(list ...string) []file {
	out := make([]file, len(list))
	for i, n := range list {
		out[i] = file{name: n, content: "content of " + n}
	}
	return out
}

func zipped(t testing.TB, list ...[]file) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range slices.Concat(list...) {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		if f.mode != 0 {
			h.SetMode(f.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f.content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func open(t testing.TB, b []byte) *world {
	t.Helper()
	w, err := read(t.Context(), bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func refused(t testing.TB, b []byte, want string) {
	t.Helper()
	_, err := read(t.Context(), bytes.NewReader(b), int64(len(b)))
	if err == nil || !strings.Contains(explain(err), want) {
		t.Errorf("got %v, want something with %q", err, want)
	}
}

func places(items []item) string {
	out := make([]string, len(items))
	for i, x := range items {
		out[i] = x.file.Name + " > " + x.to
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

const (
	ada = "1d2c3b4a-1111-4222-8333-444455556666" // an account
	bob = "1d2c3b4a-1111-3222-8333-444455556666" // from a name
)

// A world of single player, packed by the game: old layout.
func oldWorld(more ...pair) []file {
	return append([]file{{name: "Home/level.dat", content: level("1.21.11", 4671, more...)}},
		files("Home/region/r.0.0.mca", "Home/entities/r.0.0.mca", "Home/DIM-1/region/r.0.0.mca", "Home/DIM1/region/r.0.0.mca",
			"Home/data/raids.dat", "Home/playerdata/"+ada+".dat", "Home/playerdata/"+ada+".dat_old", "Home/session.lock", "Home/icon.png")...)
}

func newWorld(more ...pair) []file {
	return append([]file{{name: "level.dat", content: level("26.3", 5023, more...)}},
		files("dimensions/minecraft/overworld/region/r.0.0.mca", "dimensions/minecraft/the_nether/region/r.0.0.mca",
			"data/minecraft/world_gen_settings.dat", "players/data/"+ada+".dat", "players/data/"+bob+".dat", "session.lock")...)
}

func paperWorld() []file {
	return append([]file{{name: "server/survival/level.dat", content: level("1.21.11", 4671, pair{"ServerBrands", []any{"Paper"}})}},
		files("server/survival/region/r.0.0.mca", "server/survival/datapacks/bukkit/pack.mcmeta",
			"server/survival_nether/level.dat", "server/survival_nether/uid.dat", "server/survival_nether/DIM-1/region/r.0.0.mca",
			"server/survival_the_end/level.dat", "server/survival_the_end/DIM1/region/r.0.0.mca",
			"server/plugins/Shop.jar", "server/server.properties", "server/ops.json")...)
}

func TestSinglePlayerBefore26(t *testing.T) {
	var id uuid
	copy(id[:], []byte{0x1d, 0x2c, 0x3b, 0x4a, 0x11, 0x11, 0x42, 0x22, 0x83, 0x33, 0x44, 0x44, 0x55, 0x55, 0x66, 0x66})
	w := open(t, zipped(t, oldWorld(pair{"Player", []pair{{"UUID", id}}})))
	if w.Name != "Old home" || w.Version != "1.21.11" || !w.Nether || !w.End || w.LastPlayed == nil || w.Loader != "" || w.DataPackCount != 0 || w.LeftOutCount != 0 {
		t.Errorf("%+v", w.WorldPreview)
	}
	if p := w.Players; p.ByAccount != 1 || p.ByName != 0 || p.Owner != "account" {
		t.Errorf("%+v", p)
	}
	for _, paper := range []bool{false, true} { // Paper moves the dimensions by itself
		got := places(w.plan(paper))
		for _, want := range []string{"Home/level.dat > world/level.dat", "Home/DIM-1/region/r.0.0.mca > world/DIM-1/region/r.0.0.mca", "Home/DIM1/region/r.0.0.mca > world/DIM1/region/r.0.0.mca"} {
			if !strings.Contains(got, want) {
				t.Errorf("no %q in\n%s", want, got)
			}
		}
		if strings.Contains(got, "session.lock") {
			t.Error("the lock of the old game came along")
		}
	}
	// Before 1.16 the same number was in two parts.
	w = open(t, zipped(t, oldWorld(pair{"Player", []pair{{"UUIDMost", int64(binary.BigEndian.Uint64(id[:8]))}, {"UUIDLeast", int64(binary.BigEndian.Uint64(id[8:]))}}})))
	if w.Players.Owner != "account" {
		t.Errorf("%+v", w.Players)
	}
	if w = open(t, zipped(t, oldWorld(pair{"Player", []pair{}}))); w.Players.Owner != "lost" {
		t.Errorf("%+v", w.Players)
	}
}

func TestSinglePlayerSince26(t *testing.T) {
	var id uuid
	copy(id[:], []byte{0x1d, 0x2c, 0x3b, 0x4a, 0x11, 0x11, 0x32, 0x22, 0x83, 0x33, 0x44, 0x44, 0x55, 0x55, 0x66, 0x66})
	w := open(t, zipped(t, newWorld(pair{"singleplayer_uuid", id}), files("datapacks/one.zip", "datapacks/two/pack.mcmeta", "datapacks/two/data/a/b.mcfunction", "notes.txt")))
	if !w.Nether || w.End || w.Players.ByAccount != 1 || w.Players.ByName != 1 || w.Players.Owner != "name" {
		t.Errorf("%+v", w.WorldPreview)
	}
	if !slices.Equal(w.DataPacks, []string{"one.zip", "two"}) || !slices.Equal(w.LeftOut, []string{"notes.txt"}) {
		t.Errorf("%+v", w.WorldPreview)
	}
	if got := places(w.plan(false)); !strings.Contains(got, "data/minecraft/world_gen_settings.dat > world/data/minecraft/world_gen_settings.dat") {
		t.Error(got)
	}
}

func TestPaperBefore26(t *testing.T) {
	w := open(t, zipped(t, paperWorld()))
	if !w.Nether || !w.End || w.DataPackCount != 0 || !slices.Equal(w.LeftOut, []string{"ops.json", "plugins", "server.properties"}) {
		t.Errorf("%+v", w.WorldPreview)
	}
	if got, want := places(w.plan(false)), `server/survival/datapacks/bukkit/pack.mcmeta > world/datapacks/bukkit/pack.mcmeta
server/survival/level.dat > world/level.dat
server/survival/region/r.0.0.mca > world/region/r.0.0.mca
server/survival_nether/DIM-1/region/r.0.0.mca > world/DIM-1/region/r.0.0.mca
server/survival_the_end/DIM1/region/r.0.0.mca > world/DIM1/region/r.0.0.mca`; got != want {
		t.Errorf("for vanilla:\n%s", got)
	}
	if got := places(w.plan(true)); !strings.Contains(got, "server/survival_nether/uid.dat > world_nether/uid.dat") ||
		!strings.Contains(got, "server/survival_the_end/DIM1/region/r.0.0.mca > world_the_end/DIM1/region/r.0.0.mca") || strings.Contains(got, "world/DIM1") {
		t.Errorf("for Paper:\n%s", got)
	}
}

// Paper 26.1 keeps what the whole world shares with the Overworld.
func TestPaperSince26(t *testing.T) {
	const at = "dimensions/minecraft/overworld/data/minecraft/"
	w := open(t, zipped(t, newWorld(), files(at+"world_gen_settings.dat", at+"weather.dat", at+"raids.dat")))
	got := places(w.plan(false))
	for _, want := range []string{at + "world_gen_settings.dat > world/data/minecraft/world_gen_settings.dat", at + "weather.dat > world/data/minecraft/weather.dat", at + "raids.dat > world/" + at + "raids.dat"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Count(got, "> world/data/minecraft/world_gen_settings.dat") != 1 {
		t.Errorf("two files for one place:\n%s", got)
	}
	if got := places(w.plan(true)); !strings.Contains(got, at+"weather.dat > world/"+at+"weather.dat") {
		t.Error(got)
	}
}

// Every dimension comes along, is named as left behind, or is a reason to stop.
func TestDimensionsInTwoPlaces(t *testing.T) {
	const at = "w/dimensions/minecraft/"
	modern := func(more ...string) []byte {
		return zipped(t, []file{{name: "w/level.dat", content: level("26.3", 5023, pair{"Bukkit.Version", "Paper/26.3-278 (MC: 26.3)"})}}, files(append([]string{at + "overworld/region/r.0.0.mca"}, more...)...))
	}
	both := []string{at + "the_nether/region/r.0.0.mca", at + "the_end/region/r.0.0.mca"}

	// (a) Old folders that the update to 26.1 left.
	w := open(t, modern(append(both, "w_nether/DIM-1/region/r.0.0.mca", "w/DIM1/region/r.0.0.mca", "w/region/r.0.0.mca", "w/playerdata/"+ada+".dat")...))
	if !w.Nether || !w.End || !slices.Equal(w.LeftOut, []string{"w/DIM1", "w/playerdata", "w/region", "w_nether"}) || w.Players.ByAccount != 0 {
		t.Errorf("%+v", w.WorldPreview)
	}
	for template, plan := range w.plans {
		if got := places(plan); strings.Contains(got, "DIM") || strings.Contains(got, "> world/region") {
			t.Errorf("%s gets old folders:\n%s", template, got)
		}
	}
	// (b) One that nothing would copy, although the other is where it should be.
	refused(t, modern(both[0], "w_the_end/DIM1/region/r.0.0.mca"), "The End of this world is only in w_the_end, where Minecraft 26.3 does not look for it.")
	refused(t, modern(both[1], "w/DIM-1/region/r.0.0.mca"), "The Nether of this world is only in w/DIM-1,")
	refused(t, zipped(t, oldWorld(), files("Home/dimensions/minecraft/the_nether/region/r.0.0.mca")), "where Minecraft 1.21.11 does not look for it")
	refused(t, zipped(t, oldWorld()[:2], files("Home_nether/region/r.0.0.mca")), "has other contents")
	// (c) Two copies.
	refused(t, zipped(t, paperWorld(), files("server/survival/DIM1/region/r.0.0.mca")), "two copies of the End in this zip, server/survival/DIM1 and server/survival_the_end,")
	// Of a folder without terrain nothing is lost.
	if w := open(t, zipped(t, paperWorld(), files("server/survival/DIM1/data/raids_end.dat"))); !slices.Contains(w.LeftOut, "survival/DIM1") {
		t.Errorf("%+v", w.WorldPreview)
	}
	// One that is not there at all is no reason to stop.
	if w := open(t, modern(both[0])); !w.Nether || w.End {
		t.Errorf("%+v", w.WorldPreview)
	}
}

func TestPreviewComesFromThePlan(t *testing.T) {
	for name, b := range map[string][]byte{"old": zipped(t, oldWorld(), files("Home/junk.bin")), "paper": zipped(t, paperWorld()), "new": zipped(t, newWorld())} {
		w := open(t, b)
		for template, plan := range w.plans {
			var size int64
			for _, i := range plan {
				size += int64(i.file.UncompressedSize64)
			}
			if c := contents(plan); c.nether != w.Nether || c.end != w.End || w.sizes[template] != size {
				t.Errorf("%s for %s: %+v, %d bytes", name, template, w.WorldPreview, size)
			}
		}
	}
}

func TestRules(t *testing.T) {
	w := open(t, zipped(t, oldWorld(pair{"Difficulty", int8(3)}, pair{"GameType", int32(1)})))
	if w.Difficulty != "hard" || w.GameMode != "creative" {
		t.Errorf("%+v", w.WorldPreview)
	}
	w = open(t, zipped(t, newWorld(pair{"difficulty_settings", []pair{{"difficulty", "peaceful"}}}, pair{"GameType", int32(7)})))
	if w.Difficulty != "peaceful" || w.GameMode != "" {
		t.Errorf("%+v", w.WorldPreview)
	}
}

func TestRefusedArchives(t *testing.T) {
	good := oldWorld()
	with := func(more ...file) []byte { return zipped(t, good, more) }
	only := func(level string) []byte {
		return zipped(t, []file{{name: "Home/level.dat", content: level}}, good[1:])
	}
	refused(t, []byte("Rar!"), "not a zip file")
	refused(t, with()[:900], "not a zip file")
	refused(t, zipped(t, files("readme.txt")), "no folder in it has a level.dat")
	refused(t, with(file{name: "Home/region/r.1.1.mca", content: "/etc/passwd", mode: fs.ModeSymlink | 0o777}), "contains a link")
	refused(t, with(file{name: "elsewhere", content: "x", mode: fs.ModeNamedPipe | 0o644}), "contains a link")
	refused(t, with(files("Home/../../x")...), "unsafe path")
	refused(t, with(files(`Home\..\..\x`)...), "unsafe path")
	refused(t, with(files("/etc/x")...), "unsafe path")
	refused(t, with(files("Home//icon.png")...), "a file twice")
	refused(t, with(file{name: "Other/level.dat", content: "x"}), "more than one world in this zip: Home, Other.")
	refused(t, with(files("Home/db/CURRENT")...), "Bedrock Edition")
	refused(t, only("not compressed"), "cannot be read")
	refused(t, only(gz([]byte{10, 0, 0, 0})), "cannot be read")
	whole := level("1.21.11", 4671)
	tail := []byte(whole)
	tail[len(tail)-6] ^= 0xFF // of the checksum; all the data is there
	refused(t, only(string(tail)), "cannot be read")
	refused(t, only(whole[:len(whole)-4]), "cannot be read")
	refused(t, only(level("26.5-snapshot-1", 5200)), "not a release")
	refused(t, only(level("1.21.11; rm -rf", 4671)), "not a release")
	refused(t, only(level("1.21.11", 4671, pair{"DataVersion", int32(5023)})), "contradicts itself")
	refused(t, only(level("", 0)), "before Minecraft 1.9")
	refused(t, zipped(t, good[:1], files("Home/DIM-1/region/r.0.0.mca")), "The Overworld is missing")
	refused(t, zipped(t, []file{{name: "w/level.dat", content: level("26.3", 5023, pair{"Bukkit.Version", "4600-Spigot-1a2b3c (MC: 26.3)"})}},
		files("w/dimensions/minecraft/overworld/region/r.0.0.mca", "w_nether/DIM-1/region/r.0.0.mca")), "Spigot keeps the Nether of this world in a folder of its own, w_nether.")
}

func TestModdedWorlds(t *testing.T) {
	forge := levelWith([]pair{{"fml", []pair{{"LoadingModList", []any{[]pair{{"ModId", "minecraft"}}, []pair{{"ModId", "create"}}}}}}}, "1.21.1", 3955)
	refused(t, zipped(t, []file{{name: "w/level.dat", content: forge}}, files("w/region/r.0.0.mca")), "needs mods, and they cannot be brought over: create.")
	refused(t, zipped(t, oldWorld(pair{"DataPacks", []pair{{"Enabled", []any{"vanilla", "mod:farmersdelight"}}}})), "farmersdelight")
	refused(t, zipped(t, oldWorld(), files("mods/lithium.jar")), "lithium.jar")
	refused(t, zipped(t, oldWorld(), files("Home/DIM7/region/r.0.0.mca")), "DIM7")
	refused(t, zipped(t, oldWorld(), files("Home/dimensions/aether/the_aether/region/r.0.0.mca")), "aether")

	// A dimension that a data pack made is no mod, and a loader alone may have had only mods such as Sodium.
	if w := open(t, zipped(t, oldWorld(), files("Home/dimensions/sky/islands/region/r.0.0.mca", "Home/datapacks/sky.zip"))); w.Loader != "" {
		t.Errorf("%+v", w.WorldPreview)
	}
	if w := open(t, zipped(t, oldWorld(pair{"ServerBrands", []any{"vanilla", "fabric"}}))); w.Loader != "Fabric" {
		t.Errorf("%+v", w.WorldPreview)
	}
}

// Sizes in the index of a zip are only claims.
func TestLyingZip(t *testing.T) {
	b := zipped(t, oldWorld())
	w := open(t, b)
	if err := verify(t.Context(), w.plan(false), func(int64) {}); err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(b, []byte("Home/region/r.0.0.mca")) + len("Home/region/r.0.0.mca") + 3
	b[i] ^= 0xFF
	if err := verify(t.Context(), open(t, b).plan(false), func(int64) {}); err != errBroken {
		t.Errorf("a changed file: %v", err)
	}
}

func TestJava(t *testing.T) {
	for v, want := range map[string]string{"26.4.1": "25", "26.1": "25", "1.21.11": "21", "1.20.5": "21", "1.20.4": "17", "1.17": "17", "1.16.5": "8", "1.9": "8"} {
		if got := java(v); got != want {
			t.Errorf("Java %s for %s, want %s", got, v, want)
		}
	}
}

func TestNBTLimits(t *testing.T) {
	deep := bytes.Repeat([]byte{10, 0, 1, 'a'}, 100_000)
	wide := append([]byte{10, 0, 0, 9, 0, 1, 'a', 10, 0x7f, 0xff, 0xff, 0xff}, make([]byte, 20<<20)...)
	for name, b := range map[string][]byte{
		"deep":    append([]byte{10, 0, 0}, deep...),
		"wide":    wide,
		"bomb":    append([]byte{10, 0, 0, 7, 0, 1, 'a', 0x7f, 0xff, 0xff, 0xff}, make([]byte, 40<<20)...),
		"minus":   {10, 0, 0, 7, 0, 1, 'a', 0xff, 0xff, 0xff, 0xff},
		"nothing": {},
	} {
		if c, err := readNBT(strings.NewReader(gz(b))); err == nil {
			t.Errorf("%s: read %d values", name, len(c))
		}
	}
	// A pen as Java writes it, and a zero in two bytes.
	if got := javaString([]byte("a\xed\xa0\xbd\xed\xb6\x8a\xc0\x80b")); got != "a\U0001F58A\x00b" {
		t.Errorf("%q", got)
	}
}

func FuzzNBT(f *testing.F) {
	f.Add([]byte{10, 0, 0, 0})
	f.Add([]byte{10, 0, 0, 9, 0, 1, 'a', 10, 0, 0, 0, 2, 0, 0, 0})
	zr, _ := gzip.NewReader(strings.NewReader(level("1.21.11", 4671, pair{"Player", []pair{{"UUID", uuid{1}}}}, pair{"ServerBrands", []any{"vanilla"}})))
	var b bytes.Buffer
	b.ReadFrom(zr)
	f.Add(b.Bytes())
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := readNBT(strings.NewReader(gz(b)))
		if err != nil {
			return
		}
		w := &world{}
		w.describe(t.Context(), c) //nolint:errcheck // must not panic
	})
}

func FuzzArchive(f *testing.F) {
	f.Add(zipped(f, oldWorld()))
	f.Add(zipped(f, paperWorld()))
	f.Fuzz(func(t *testing.T, b []byte) {
		w, err := read(t.Context(), bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return
		}
		for _, paper := range []bool{false, true} {
			for _, i := range w.plan(paper) {
				if top, _, _ := strings.Cut(i.to, "/"); !strings.HasPrefix(top, "world") || strings.Contains(i.to, "..") && slices.Contains(strings.Split(i.to, "/"), "..") {
					t.Fatalf("%q goes to %q", i.file.Name, i.to)
				}
			}
		}
	})
}

// empty is a zip with a world and n more files of no content.
func empty(t testing.TB, n int, name func(int) string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range oldWorld() {
		w, _ := zw.Create(f.name)
		w.Write([]byte(f.content))
	}
	for i := range n {
		if _, err := zw.CreateRaw(&zip.FileHeader{Name: name(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestManyFilesAreReadQuickly(t *testing.T) {
	for what, c := range map[string]struct {
		name func(int) string
		want string
	}{
		"regions":    {func(i int) string { return fmt.Sprintf("Home/region/r.%d.9.mca", i) }, ""},
		"dimensions": {func(i int) string { return fmt.Sprintf("Home/dimensions/a%06d/x", i) }, "needs mods"},
		"mods":       {func(i int) string { return fmt.Sprintf("mods/m%06d.jar", i) }, "needs mods"},
		"data packs": {func(i int) string { return fmt.Sprintf("Home/datapacks/p%06d/x", i) }, ""},
		"left out":   {func(i int) string { return fmt.Sprintf("Home/other%06d/x", i) }, ""},
	} {
		b := empty(t, maxEntries-20, c.name)
		begin := time.Now()
		_, err := read(t.Context(), bytes.NewReader(b), int64(len(b)))
		took := time.Since(begin)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(explain(err), c.want) {
			t.Errorf("%s: %v", what, err)
		}
		if t.Logf("%s: %s", what, took); took > 15*time.Second { // generous, for the race detector
			t.Errorf("%s took %s", what, took)
		}
	}
	b := empty(t, maxEntries, func(i int) string { return fmt.Sprintf("Home/x%d", i) })
	refused(t, b, "too many files")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	b = zipped(t, oldWorld())
	if _, err := read(ctx, bytes.NewReader(b), int64(len(b))); err != context.Canceled {
		t.Errorf("it goes on after the end: %v", err)
	}
}

// padded is a large file of zeros with something at its end.
type padded struct {
	size int64
	end  []byte
}

func (p padded) ReadAt(b []byte, off int64) (int, error) {
	clear(b)
	from := p.size - int64(len(p.end))
	if off+int64(len(b)) > from {
		if off >= from {
			copy(b, p.end[off-from:])
		} else {
			copy(b[from-off:], p.end)
		}
	}
	if off+int64(len(b)) > p.size {
		return int(p.size - off), io.EOF
	}
	return len(b), nil
}

func TestForgedTrailers(t *testing.T) {
	le := binary.LittleEndian
	const size = 16 << 30
	trailer64 := func(records, length, offset uint64) padded {
		var b []byte
		b = append(b, "PK\x06\x06"...)
		b = append(b, make([]byte, 52)...)
		le.PutUint64(b[32:], records)
		le.PutUint64(b[40:], length)
		le.PutUint64(b[48:], offset)
		b = append(b, "PK\x06\x07"...)
		b = append(b, make([]byte, 16)...)
		le.PutUint64(b[56+8:], size-56-20-22)
		le.PutUint32(b[56+16:], 1)
		b = append(b, "PK\x05\x06"...)
		b = append(b, make([]byte, 18)...)
		for i := 76 + 8; i < 76+20; i++ {
			b[i] = 0xff
		}
		return padded{size, b}
	}
	for name, p := range map[string]padded{
		"half a billion files":         trailer64(500_000_000, 1000, 0),
		"more files than bytes":        trailer64(200_000, 1000, 0),
		"an index of gigabytes":        trailer64(1000, 10<<30, 0),
		"an index behind the end":      trailer64(1000, 1<<20, size),
		"numbers beyond all":           trailer64(1<<63, 1<<63, 1<<63),
		"a sum that turns over":        trailer64(1000, 1<<20, 1<<64-1<<19),
		"many files without any there": trailer64(200_000, 20<<20, 0),
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := read(t.Context(), p, p.size)
		runtime.ReadMemStats(&after)
		if used := (after.TotalAlloc - before.TotalAlloc) >> 20; err == nil || used > 64 {
			t.Errorf("%s: %v, with %d MB", name, err, used)
		}
	}
	// The old form can lie as well: here about a file that is not there.
	b := zipped(t, oldWorld())
	at := bytes.LastIndex(b, []byte("PK\x05\x06"))
	le.PutUint16(b[at+10:], le.Uint16(b[at+10:])+1)
	refused(t, b, "not a zip file")
}

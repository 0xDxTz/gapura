package players

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/zlib"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// A small client for Minecraft: Java Edition. No library speaks a new version
// on the day it comes out, and "latest" is what the templates install. The
// numbers of the packets are all that changes with most versions, and Mojang's
// own server prints them, so this client asks it.

// JavaVersion is what a client has to know about one version of the game.
type JavaVersion struct {
	Name     string
	Protocol int
	// In newer versions a player repeats the position they were moved to.
	repeatsPosition bool

	packets map[string]map[string]map[string]struct {
		ID int `json:"protocol_id"`
	}
}

func (v *JavaVersion) id(phase, direction, name string) int {
	if p, ok := v.packets[phase][direction]["minecraft:"+name]; ok {
		return p.ID
	}
	return -1 // which nobody ever sends
}

// LoadJavaVersion downloads the server of that version from Mojang, once, and
// has it write down its packets. java is the program that runs it.
func LoadJavaVersion(ctx context.Context, name, java, cache string) (*JavaVersion, error) {
	dir := filepath.Join(cache, "java-"+name)
	report := filepath.Join(dir, "out", "reports", "packets.json")
	jar := filepath.Join(dir, "server.jar")
	if _, err := os.Stat(report); err != nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		if err := downloadServer(ctx, name, jar); err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, java, "-Xmx1G", "-DbundlerMainClass=net.minecraft.data.Main", "-jar", "server.jar", "--reports", "--output", "out")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("the packets of Minecraft %s: %w\n%s", name, err, out)
		}
	}
	v := &JavaVersion{Name: name}
	b, err := os.ReadFile(report)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &v.packets); err != nil {
		return nil, err
	}
	z, err := zip.OpenReader(jar)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	f, err := z.Open("version.json")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var info struct {
		Protocol int `json:"protocol_version"`
	}
	if err := json.NewDecoder(f).Decode(&info); err != nil {
		return nil, err
	}
	v.Protocol = info.Protocol
	// The numbers are in the report, what is in the packets is not.
	code, err := zip.OpenReader(filepath.Join(dir, "versions", name, "server-"+name+".jar"))
	if err != nil {
		return nil, err
	}
	defer code.Close()
	class, err := code.Open("net/minecraft/network/protocol/game/ServerboundAcceptTeleportationPacket.class")
	if errors.Is(err, fs.ErrNotExist) {
		return v, nil // before 26.1 the names were scrambled, and the packet was an id
	}
	if err != nil {
		return nil, err
	}
	defer class.Close()
	b, err = io.ReadAll(class)
	v.repeatsPosition = bytes.Contains(b, []byte("xRot"))
	return v, err
}

func downloadServer(ctx context.Context, name, file string) error {
	var list struct {
		Versions []struct{ ID, URL string }
	}
	if err := getJSON(ctx, "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json", &list); err != nil {
		return err
	}
	for _, v := range list.Versions {
		if v.ID != name {
			continue
		}
		var one struct {
			Downloads struct{ Server struct{ URL, SHA1 string } }
		}
		if err := getJSON(ctx, v.URL, &one); err != nil {
			return err
		}
		res, err := get(ctx, one.Downloads.Server.URL)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		out, err := os.Create(file)
		if err != nil {
			return err
		}
		defer out.Close()
		sum := sha1.New()
		if _, err := io.Copy(io.MultiWriter(out, sum), res.Body); err != nil {
			return err
		}
		if got := hex.EncodeToString(sum.Sum(nil)); got != one.Downloads.Server.SHA1 {
			return fmt.Errorf("the server of Minecraft %s is damaged", name)
		}
		return nil
	}
	return fmt.Errorf("Mojang knows no Minecraft %s", name)
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return res, nil
}

func getJSON(ctx context.Context, url string, to any) error {
	res, err := get(ctx, url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(res.Body).Decode(to)
}

// JavaStatus is what the server list of the game shows.
type JavaStatus struct {
	Version struct {
		Name     string
		Protocol int
	}
	Players struct {
		Online, Max int
		Sample      []struct{ Name string }
	}
}

var number = regexp.MustCompile(`\d+(\.\d+)+`)

// Release is the version of the game, without the name of the software.
func (s *JavaStatus) Release() string {
	all := number.FindAllString(s.Version.Name, -1)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1]
}

// AskJava does what the server list does.
func AskJava(ctx context.Context, address string) (*JavaStatus, error) {
	c, err := dialJava(ctx, address)
	if err != nil {
		return nil, err
	}
	defer c.net.Close()
	c.net.SetDeadline(time.Now().Add(10 * time.Second))
	if err := c.hello(address, 0, 1); err != nil {
		return nil, err
	}
	if err := c.send(0, nil); err != nil {
		return nil, err
	}
	_, body, err := c.read()
	if err != nil {
		return nil, err
	}
	var st JavaStatus
	return &st, json.Unmarshal([]byte(body.str()), &st)
}

// JavaClient is a player.
type JavaClient struct {
	presence
	Name string

	net       net.Conn
	in        *bufio.Reader
	threshold int
	v         *JavaVersion

	writing sync.Mutex
	spawned bool
	listed  bool // our name was in the player list the server sent
}

func dialJava(ctx context.Context, address string) (*JavaClient, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	return &JavaClient{net: conn, in: bufio.NewReader(conn), threshold: -1}, nil
}

// JoinJava logs in and returns when the player stands in the world.
func JoinJava(ctx context.Context, address, name string, v *JavaVersion) (*JavaClient, error) {
	c, err := dialJava(ctx, address)
	if err != nil {
		return nil, err
	}
	c.Name, c.v = name, v
	stop := context.AfterFunc(ctx, func() { c.net.SetDeadline(time.Now()) })
	err = c.login(address)
	if err == nil {
		err = c.configure()
	}
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		c.net.Close()
		return nil, err
	}
	go c.play()
	if err := c.until(ctx, "standing in the world", func() bool { return c.spawned && c.listed }); err != nil {
		c.net.Close()
		return nil, err
	}
	return c, nil
}

func (c *JavaClient) login(address string) error {
	if err := c.hello(address, c.v.Protocol, 2); err != nil {
		return err
	}
	id := offlineID(c.Name)
	if err := c.send(c.v.id("login", "serverbound", "hello"), append(text(c.Name), id[:]...)); err != nil {
		return err
	}
	later := -1
	for {
		id, body, err := c.read()
		if err != nil {
			return fmt.Errorf("login: %w", err)
		}
		switch id {
		case c.v.id("login", "clientbound", "login_disconnect"):
			return fmt.Errorf("turned away at the login: %s", body.str())
		case c.v.id("login", "clientbound", "hello"), c.v.id("login", "clientbound", "key"):
			return errors.New("the server wants a Minecraft account")
		case c.v.id("login", "clientbound", "login_compression"):
			c.threshold = body.varint()
		case c.v.id("login", "clientbound", "setup_compression"):
			later = body.varint() // the name since 26.4, where it begins only after the login
		case c.v.id("login", "clientbound", "custom_query"):
			if err := c.send(c.v.id("login", "serverbound", "custom_query_answer"), append(varint(body.varint()), 0)); err != nil {
				return err
			}
		case c.v.id("login", "clientbound", "login_finished"):
			err := c.send(c.v.id("login", "serverbound", "login_acknowledged"), nil)
			if options := body.b[max(0, len(body.b)-1):]; later >= 0 && len(options) == 1 && options[0]&2 != 0 {
				c.threshold = later
			}
			return err
		}
	}
}

func (c *JavaClient) configure() error {
	out := func(name string, body []byte) error {
		return c.send(c.v.id("configuration", "serverbound", name), body)
	}
	settings := text("en_us")
	settings = append(settings, 4)       // chunks to see
	settings = append(settings, 0, 1)    // all chat, with colours
	settings = append(settings, 0x7f, 1) // skin, right hand
	settings = append(settings, 0, 1, 0) // no filter, may be listed, all particles
	if err := out("client_information", settings); err != nil {
		return err
	}
	for {
		id, body, err := c.read()
		if err != nil {
			return fmt.Errorf("configuration: %w", err)
		}
		is := func(name string) bool { return id == c.v.id("configuration", "clientbound", name) }
		switch {
		case is("disconnect"):
			return fmt.Errorf("turned away: %q", body.b)
		case is("select_known_packs"):
			err = out("select_known_packs", []byte{0}) // knows none, so it is told everything
		case is("keep_alive"):
			err = out("keep_alive", body.b)
		case is("ping"):
			err = out("pong", body.b)
		case is("code_of_conduct"):
			err = out("accept_code_of_conduct", nil)
		case is("finish_configuration"):
			return out("finish_configuration", nil)
		}
		if err != nil {
			return err
		}
	}
}

func (c *JavaClient) play() {
	for {
		id, body, err := c.read()
		c.update(func() {
			if err == nil {
				err = c.handle(id, body)
			}
			c.ended = err
		})
		if err != nil {
			return
		}
	}
}

// handle answers what a client has to answer to be allowed to stay.
func (c *JavaClient) handle(id int, body *reader) error {
	out := func(name string, body []byte) error { return c.send(c.v.id("play", "serverbound", name), body) }
	is := func(name string) bool { return id == c.v.id("play", "clientbound", name) }
	switch {
	case is("disconnect"):
		return fmt.Errorf("disconnected: %q", body.b)
	case is("keep_alive"):
		return out("keep_alive", body.b)
	case is("ping"):
		return out("pong", body.b)
	case is("chunk_batch_finished"):
		return out("chunk_batch_received", binary.BigEndian.AppendUint32(nil, 0x41200000)) // 10 a tick
	case is("player_position"):
		answer := varint(body.varint())
		if c.v.repeatsPosition {
			answer = append(answer, body.take(24)...)
			body.take(24) // the speed
			answer = append(answer, body.take(8)...)
		}
		first := !c.spawned
		c.spawned = true
		if err := out("accept_teleportation", answer); err != nil {
			return err
		}
		if first && c.v.id("play", "serverbound", "player_loaded") >= 0 {
			return out("player_loaded", nil)
		}
	case is("player_info_update"):
		// Our own entry: the id, which is the same behind a proxy, and the name.
		own := offlineID(c.Name)
		c.listed = c.listed || bytes.Contains(body.b, append(own[:], text(c.Name)...))
	case is("player_chat"), is("system_chat"), is("disguised_chat"):
		c.heard = append(c.heard, string(body.b))
	case is("start_configuration"):
		// A proxy moved us to another server, or this one loads its data again.
		if err := out("configuration_acknowledged", nil); err != nil {
			return err
		}
		return c.configure()
	}
	return nil
}

// Say writes in the chat.
func (c *JavaClient) Say(message string) error {
	b := text(message)
	b = binary.BigEndian.AppendUint64(b, uint64(time.Now().UnixMilli()))
	b = binary.BigEndian.AppendUint64(b, 0) // salt
	b = append(b, 0)                        // not signed
	b = append(b, 0, 0, 0, 0)               // has seen no messages
	b = append(b, 0)                        // no checksum of those
	return c.send(c.v.id("play", "serverbound", "chat"), b)
}

// Close leaves the game.
func (c *JavaClient) Close() error { return c.net.Close() }

func (c *JavaClient) hello(address string, protocol, next int) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return err
	}
	b := append(varint(protocol), text(host)...)
	b = binary.BigEndian.AppendUint16(b, uint16(n))
	return c.send(0, append(b, varint(next)...))
}

func (c *JavaClient) send(id int, body []byte) error {
	if id < 0 {
		return errors.New("this version of the game has no such packet")
	}
	b := append(varint(id), body...)
	if c.threshold >= 0 {
		if len(b) < c.threshold {
			b = append([]byte{0}, b...)
		} else {
			var z bytes.Buffer
			w := zlib.NewWriter(&z)
			w.Write(b)
			w.Close()
			b = append(varint(len(b)), z.Bytes()...)
		}
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err := c.net.Write(append(varint(len(b)), b...))
	return err
}

func (c *JavaClient) read() (int, *reader, error) {
	n, err := readVarint(c.in)
	if err != nil {
		return 0, nil, err
	}
	if n < 0 || n > 1<<23 {
		return 0, nil, fmt.Errorf("a packet of %d bytes", n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c.in, b); err != nil {
		return 0, nil, err
	}
	r := &reader{b: b}
	if c.threshold >= 0 {
		if size := r.varint(); size > 0 {
			z, err := zlib.NewReader(bytes.NewReader(r.b))
			if err != nil {
				return 0, nil, err
			}
			if r.b, err = io.ReadAll(z); err != nil {
				return 0, nil, err
			}
		}
	}
	return r.varint(), r, nil
}

// offlineID is the id of a player whose account nobody checks.
func offlineID(name string) [16]byte {
	id := md5.Sum([]byte("OfflinePlayer:" + name))
	id[6] = id[6]&0x0f | 0x30
	id[8] = id[8]&0x3f | 0x80
	return id
}

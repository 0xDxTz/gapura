package relay

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xDxTz/gapura/internal/tunnel"
)

// A relay that stands alone (gapura relay) keeps four files in its directory:
//
//	key.pem     its identity, which the pin in every code names
//	relay.json  where homes and players find it, written at every start
//	tokens.json who may use it: names and SHA-256 of tokens
//	ports.json  which public port belongs to whom
type ServerOptions struct {
	Dir         string
	Listen      string // where homes call
	Host        string // under which homes and players reach this machine
	First, Last int
	Limits      Limits
	Domain      string // see names.go; "" = no names
	Java        string // address for the players of all Java servers, with a domain
	Log         *slog.Logger
	// Ready is called with the address once homes can call.
	Ready func(net.Addr)
}

// Token lets one home use the relay.
type Token struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Hash    string    `json:"hash"`
	Created time.Time `json:"created"`
}

type place struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

const (
	maxTokens  = 100
	maxCallers = 512 // connections to the address where homes call
	perCaller  = 16  // of these from one address
	lookAgain  = 2 * time.Second
)

// RunServer runs a relay until ctx ends.
func RunServer(ctx context.Context, o ServerOptions) error {
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return err
	}
	cert, err := identity(filepath.Join(o.Dir, "key.pem"))
	if err != nil {
		return err
	}
	s := &server{o: o}
	if err := s.load(); err != nil {
		return err
	}
	var ports []Entry
	portsFile := filepath.Join(o.Dir, "ports.json")
	if err := readJSON(portsFile, &ports); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var java net.Listener
	if o.Domain != "" && o.Java != "" {
		if java, err = net.Listen("tcp", o.Java); err != nil {
			return err
		}
		defer java.Close()
	}
	s.exit = NewExit(ExitOptions{Log: o.Log, First: o.First, Last: o.Last, Limits: o.Limits, Domain: strings.ToLower(o.Domain), Java: java, Label: s.label,
		Book: NewBook(ports, func(list []Entry) {
			if err := replaceJSON(portsFile, list); err != nil {
				o.Log.Error("the ports are not saved", "err", err)
			}
		})})
	ln, err := net.Listen("tcp", o.Listen)
	if err != nil {
		return err
	}
	if err := replaceJSON(filepath.Join(o.Dir, "relay.json"), place{o.Host, ln.Addr().(*net.TCPAddr).Port}); err != nil {
		ln.Close()
		return err
	}
	reqCtx, end := context.WithCancel(context.Background())
	defer end()
	s.ctx = reqCtx
	javaDone := make(chan struct{})
	go func() { defer close(javaDone); s.exit.Run(reqCtx) }()
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8 << 10,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, NextProtos: []string{"http/1.1"}},
		ErrorLog:  slog.NewLogLogger(o.Log.Handler(), slog.LevelDebug)}
	served := make(chan error, 1)
	go func() { served <- srv.ServeTLS(&callers{Listener: ln, from: map[netip.Prefix]int{}}, "", "") }()
	if o.Ready != nil {
		o.Ready(ln.Addr())
	}
	look := time.NewTicker(lookAgain)
	defer look.Stop()
	for {
		select {
		case <-look.C:
			if err := s.load(); err != nil {
				o.Log.Error("reading the tokens failed; the old ones stay", "err", err)
			}
			continue
		case err := <-served:
			return err
		case <-ctx.Done():
		}
		break
	}
	end()
	s.exit.DropAll()
	srv.Close()
	<-served
	<-javaDone
	return nil
}

// label is the name of a home under the domain. AddToken sees to it that no two
// are the same.
func (s *server) label(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tokens {
		if t.ID == id {
			return Label(t.Name)
		}
	}
	return ""
}

type server struct {
	o    ServerOptions
	exit *Exit
	ctx  context.Context

	mu     sync.Mutex
	tokens []Token
	as     time.Time // of the file
	size   int64
}

// load reads the tokens when the file has changed and ends the links of those
// that are gone.
func (s *server) load() error {
	path := filepath.Join(s.o.Dir, "tokens.json")
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if s.exit != nil {
			return err
		}
		return replaceJSON(path, []Token{}) // so that it belongs to whoever runs the relay
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	same := info.ModTime().Equal(s.as) && info.Size() == s.size
	s.mu.Unlock()
	if same {
		return nil
	}
	var list []Token
	if err := readJSON(path, &list); err != nil {
		return err
	}
	s.mu.Lock()
	old := s.tokens
	s.tokens, s.as, s.size = list, info.ModTime(), info.Size()
	s.mu.Unlock()
	for _, t := range old {
		if !slices.ContainsFunc(list, func(n Token) bool { return n.ID == t.ID && n.Hash == t.Hash }) {
			s.o.Log.Info("a token was revoked", "name", t.Name, "id", t.ID)
			s.exit.Drop(t.ID)
		}
	}
	return nil
}

func (s *server) find(token string) (Token, bool) {
	hash := HashToken(token) // compared as hashes, so the time it takes says nothing about the token
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.tokens, func(t Token) bool { return t.Hash == hash })
	if i < 0 {
		return Token{}, false
	}
	return s.tokens[i], true
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	t, ok := s.find(token)
	if !ok || r.URL.Path != PublicPath {
		s.o.Log.Debug("somebody without a token", "from", r.RemoteAddr, "path", r.URL.Path)
		w.Header().Set("Connection", "close")
		http.NewResponseController(w).SetReadDeadline(time.Now()) //nolint:errcheck // or Go waits for the body
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	conn, err := tunnel.AcceptMany(w, r)
	if err != nil {
		return
	}
	s.o.Log.Info("a home has called", "name", t.Name, "id", t.ID, "from", r.RemoteAddr)
	err = s.exit.Serve(s.ctx, t.ID, conn, func() bool { _, ok := s.find(token); return ok })
	s.o.Log.Info("a home has gone", "name", t.Name, "id", t.ID, "why", err)
}

// callers limits the connections of people who have not shown a token yet, and
// of those who have.
type callers struct {
	net.Listener
	mu   sync.Mutex
	from map[netip.Prefix]int
	all  int
}

func (l *callers) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		h := household(addrOf(c.RemoteAddr()).Addr())
		l.mu.Lock()
		ok := l.all < maxCallers && l.from[h] < perCaller
		if ok {
			l.all++
			l.from[h]++
		}
		l.mu.Unlock()
		if ok {
			return &caller{Conn: c, leave: sync.OnceFunc(func() { l.left(h) })}, nil
		}
		reset(c)
	}
}

func (l *callers) left(h netip.Prefix) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all--
	if l.from[h]--; l.from[h] <= 0 {
		delete(l.from, h)
	}
}

type caller struct {
	net.Conn
	leave func()
}

func (c *caller) Close() error {
	c.leave()
	return c.Conn.Close()
}

// ---------- the owner's commands, which work on the files ----------

var errNotStarted = errors.New("there is no relay in this directory yet; start it once with: gapura relay")

// Tokens lists who may use the relay in dir.
func Tokens(dir string) ([]Token, error) {
	var list []Token
	err := readJSON(filepath.Join(dir, "tokens.json"), &list)
	if errors.Is(err, fs.ErrNotExist) {
		err = errNotStarted
	}
	return list, err
}

// AddToken lets another home use the relay and returns the code for it. It is
// the only time that anybody sees it.
func AddToken(dir, name string) (Code, error) {
	list, err := Tokens(dir)
	if err != nil {
		return Code{}, err
	}
	if i := slices.IndexFunc(list, func(t Token) bool {
		return strings.EqualFold(t.Name, name) || Label(name) != "" && Label(t.Name) == Label(name)
	}); i >= 0 {
		return Code{}, fmt.Errorf("there is a token named %q already", list[i].Name)
	}
	if len(list) >= maxTokens {
		return Code{}, fmt.Errorf("there are %d tokens already", len(list))
	}
	var at place
	if err := readJSON(filepath.Join(dir, "relay.json"), &at); err != nil {
		return Code{}, errNotStarted
	}
	cert, err := identity(filepath.Join(dir, "key.pem"))
	if err != nil {
		return Code{}, err
	}
	token, hash := NewToken()
	id := hash[:12] // names a link in logs and in ports.json; says nothing about the token
	if err := overwriteJSON(filepath.Join(dir, "tokens.json"), append(list, Token{ID: id, Name: name, Hash: hash, Created: time.Now().UTC().Truncate(time.Second)})); err != nil {
		return Code{}, err
	}
	return Code{Host: at.Host, Port: at.Port, Token: token, Pin: tunnel.KeyPin(cert.Leaf)}, nil
}

// RevokeToken ends the use of a token, by name or id. A running relay notices
// within seconds.
func RevokeToken(dir, name string) error {
	list, err := Tokens(dir)
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(slices.Clone(list), func(t Token) bool { return strings.EqualFold(t.Name, name) || t.ID == name })
	if len(kept) == len(list) {
		return fmt.Errorf("there is no token named %q", name)
	}
	return overwriteJSON(filepath.Join(dir, "tokens.json"), kept)
}

// ---------- files ----------

// identity reads the key of the relay, or makes one. The certificate around it
// is only there because TLS wants one.
func identity(path string) (tls.Certificate, error) {
	none := tls.Certificate{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return none, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return none, err
		}
		b = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		if err := replace(path, b); err != nil {
			return none, err
		}
	} else if err != nil {
		return none, err
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return none, fmt.Errorf("%s holds no key", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return none, fmt.Errorf("%s: %w", path, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return none, fmt.Errorf("%s holds another kind of key", path)
	}
	like := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "gapura relay"},
		NotBefore: time.Unix(0, 0), NotAfter: time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)}
	der, err := x509.CreateCertificate(rand.Reader, like, like, &key.PublicKey, key)
	if err != nil {
		return none, err
	}
	leaf, err := x509.ParseCertificate(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, err
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// replaceJSON writes a file in one step.
func replaceJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return replace(path, append(b, '\n'))
}

func replace(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone when all went well
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// overwriteJSON keeps the file and with it its owner: the relay may run as
// another user than the person at the keyboard. A relay that reads it halfway
// finds no valid JSON and looks again.
func overwriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Sync(), f.Close())
}

// Describe names where homes call, for the log.
func Describe(host string, a net.Addr) string {
	if t, ok := a.(*net.TCPAddr); ok {
		return net.JoinHostPort(host, strconv.Itoa(t.Port))
	}
	return a.String()
}

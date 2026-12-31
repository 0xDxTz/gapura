package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/gapura/internal/api"
	"github.com/0xDxTz/gapura/internal/template"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func seed(t *testing.T, s *Store, q api.Quota) (owner User, node Node) {
	t.Helper()
	ctx := context.Background()
	admin := User{ID: NewID(), Username: "root", Email: "root@x", Role: "admin", CreatedAt: time.Now()}
	owner = User{ID: NewID(), Username: "ayu", Email: "ayu@x", Role: "user", Quota: q, CreatedAt: time.Now()}
	node = Node{Node: api.Node{ID: NewID(), Name: "n", PublicHost: "h", PortStart: 30000, PortEnd: 30019, CreatedAt: time.Now()}}
	if err := errors.Join(s.CreateUser(ctx, admin, true), s.CreateUser(ctx, owner, false), s.CreateNode(ctx, node)); err != nil {
		t.Fatal(err)
	}
	return owner, node
}

func newServer(owner User, memory int) Server {
	return Server{ID: NewID(), Name: "s", OwnerID: owner.ID, TemplateID: "t", TemplateJSON: []byte("{}"),
		Variables: map[string]string{}, Limits: template.Limits{MemoryMB: memory}, CreatedAt: time.Now()}
}

// Parallel requests must not get past a check together.
func TestCreateServerRaces(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		quota    api.Quota
		capacity int
		want     int
	}{
		{"server count", api.Quota{Servers: 5}, 0, 5},
		{"memory quota", api.Quota{Servers: 100, MemoryMB: 700}, 0, 7},
		{"node memory", api.Quota{Servers: 100}, 350, 3},
		{"ports", api.Quota{Servers: 100}, 0, 10}, // 20 ports, two each
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := open(t)
			owner, node := seed(t, s, tc.quota)
			var wg sync.WaitGroup
			for range 25 {
				wg.Go(func() {
					_, err := s.CreateServer(ctx, newServer(owner, 100),
						[]PortWish{{Name: "game", Protocol: "both", Default: 30005}, {Name: "query", Protocol: "udp"}},
						Place{Candidates: []Candidate{{NodeID: node.ID, MemoryMB: tc.capacity}}})
					var q *QuotaError
					var p *PortError
					if err != nil && !errors.As(err, &q) && !errors.As(err, &p) && !errors.Is(err, ErrNoRoom) {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			list, err := s.ListServers(ctx, owner.ID, false)
			if err != nil || len(list) != tc.want {
				t.Fatalf("%d servers were created, want %d (%v)", len(list), tc.want, err)
			}
			ports := map[int]bool{}
			for _, srv := range list {
				if len(srv.Ports) != 2 || srv.Ports[0].Name != "game" {
					t.Fatalf("ports %v", srv.Ports)
				}
				for _, p := range srv.Ports {
					if ports[p.Port] || p.Port < 30000 || p.Port > 30019 {
						t.Fatalf("port %d is out of range or given twice", p.Port)
					}
					ports[p.Port] = true
				}
			}
			if !ports[30005] {
				t.Error("nobody got the template's default port")
			}
		})
	}
}

func TestPortsAndPlacement(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	owner, small := seed(t, s, api.Quota{Servers: 10})
	big := Node{Node: api.Node{ID: NewID(), Name: "big", PublicHost: "h", PortStart: 1000, PortEnd: 1001, CreatedAt: time.Now()}}
	if err := s.CreateNode(ctx, big); err != nil {
		t.Fatal(err)
	}
	both := []Candidate{{small.ID, 1000, 0}, {big.ID, 4000, 0}}
	create := func(want int, p Place) (Server, error) {
		return s.CreateServer(ctx, newServer(owner, 500), []PortWish{{Name: "game", Protocol: "tcp", Want: want}}, p)
	}
	a, err := create(0, Place{Candidates: both})
	if err != nil || a.NodeID != big.ID {
		t.Fatalf("not placed on the node with most free memory: %v %v", a.NodeName, err)
	}
	var pe *PortError
	if _, err := create(a.Ports[0].Port, Place{Candidates: both[1:]}); !errors.As(err, &pe) {
		t.Fatalf("taken port: %v", err)
	}
	if _, err := create(9999, Place{Candidates: both[1:]}); !errors.As(err, &pe) {
		t.Fatalf("user outside the range: %v", err)
	}
	b, err := create(9999, Place{Admin: true, Candidates: both[1:]})
	if err != nil || b.Ports[0].Port != 9999 {
		t.Fatalf("admin outside the range: %v", err)
	}
	// A user keeps the port the admin chose when changing something else.
	if _, err := s.UpdateServer(ctx, b.ID, map[string]int{"game": 9999}, Place{}, func(*Server) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateServer(ctx, b.ID, map[string]int{"game": a.Ports[0].Port}, Place{Admin: true}, func(*Server) error { return nil }); !errors.As(err, &pe) {
		t.Fatalf("update to a taken port: %v", err)
	}
	if _, err := s.UpdateServer(ctx, b.ID, nil, Place{Candidates: both[1:]}, func(s *Server) error { s.Limits.MemoryMB = 9000; return nil }); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("grow beyond the node: %v", err)
	}
}

func TestQuotaOnUpdate(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	owner, node := seed(t, s, api.Quota{Servers: 2, MemoryMB: 1000, DiskMB: 500})
	at := Place{Candidates: []Candidate{{NodeID: node.ID}}}
	srv := newServer(owner, 600)
	var q *QuotaError
	if _, err := s.CreateServer(ctx, srv, nil, at); !errors.As(err, &q) || q.Resource != "disk_mb" {
		t.Fatalf("unlimited disk under a disk quota: %v", err)
	}
	srv.Limits.DiskMB = 100
	if _, err := s.CreateServer(ctx, srv, nil, at); err != nil {
		t.Fatal(err)
	}
	set := func(mb int) error {
		_, err := s.UpdateServer(ctx, srv.ID, nil, at, func(s *Server) error { s.Limits.MemoryMB = mb; return nil })
		return err
	}
	if err := set(1000); err != nil {
		t.Fatal(err)
	}
	if err := set(1001); !errors.As(err, &q) {
		t.Fatalf("over quota: %v", err)
	}
	if _, err := s.UpdateUser(ctx, owner.ID, func(u *User) error { u.Quota.MemoryMB = 200; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := set(900); err != nil {
		t.Fatalf("lowering must work while over quota: %v", err)
	}
	// Handing a server to someone counts against their quota.
	other := User{ID: NewID(), Username: "budi", Email: "b@x", Role: "user", Quota: api.Quota{MemoryMB: 500}, CreatedAt: time.Now()}
	if err := s.CreateUser(ctx, other, false); err != nil {
		t.Fatal(err)
	}
	give := func() error {
		_, err := s.UpdateServer(ctx, srv.ID, nil, Place{Admin: true}, func(s *Server) error { s.OwnerID = other.ID; return nil })
		return err
	}
	if err := give(); !errors.As(err, &q) || q.Resource != "memory_mb" {
		t.Fatalf("transfer: %v", err)
	}
	if err := set(500); err != nil {
		t.Fatal(err)
	}
	if err := give(); err != nil {
		t.Fatal(err)
	}
}

func TestLastAdminStays(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	seed(t, s, api.Quota{})
	root, err := s.FindUser(ctx, "ROOT@x")
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*User) error{
		"demote":  func(u *User) error { u.Role = "user"; return nil },
		"suspend": func(u *User) error { u.Suspended = true; return nil },
	} {
		if _, err := s.UpdateUser(ctx, root.ID, change); !errors.Is(err, ErrLastAdmin) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := s.DeleteUser(ctx, root.ID); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("delete: %v", err)
	}
	var taken *TakenError
	if err := s.CreateUser(ctx, User{ID: "x", Username: "Root", Email: "new@x", Role: "user"}, false); !errors.As(err, &taken) || taken.Field != "username" {
		t.Errorf("duplicate name: %v", err)
	}
}

// Some games compute their query port themselves, so it must really be the
// primary one plus the offset.
func TestOffsetPorts(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	owner, node := seed(t, s, api.Quota{Servers: 50}) // 30000 to 30019
	at := Place{Candidates: []Candidate{{NodeID: node.ID}}}
	create := func(wishes ...PortWish) (Server, error) {
		srv := newServer(owner, 10)
		srv.TemplateJSON = []byte(`{"ports":[{"name":"game"},{"name":"query","offset":1},{"name":"rcon"}]}`)
		return s.CreateServer(ctx, srv, wishes, at)
	}
	valheim := func(game, query int) []PortWish {
		return []PortWish{{Name: "game", Default: 30003, Want: game}, {Name: "query", Offset: 1, Want: query}, {Name: "rcon", Default: 30004}}
	}
	expect := func(srv Server, err error, want ...int) {
		t.Helper()
		var got []int
		for _, p := range srv.Ports {
			got = append(got, p.Port)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("got %v, %v; want %v", got, err, want)
		}
	}
	refused := func(err error, name, text string) {
		t.Helper()
		var pe *PortError
		if !errors.As(err, &pe) || pe.Name != name || !strings.Contains(pe.Message, text) {
			t.Fatalf("got %v; want %q about %q", err, name, text)
		}
	}
	// The default is free but its neighbour is not: neither may be used.
	blocker, err := create(PortWish{Name: "game", Want: 30004})
	expect(blocker, err, 30004)
	a, err := create(valheim(0, 0)...)
	expect(a, err, 30000, 30001, 30002)
	// Only single gaps are left before 30005.
	b, err := create(valheim(0, 0)...)
	expect(b, err, 30005, 30006, 30003)

	_, err = create(valheim(30003, 0)...) // 30003 is taken itself
	refused(err, "game", "30003 is already in use")
	_, err = create(valheim(30007, 30009)...)
	refused(err, "query", "30008")
	_, err = create(valheim(30019, 0)...)
	refused(err, "query", "30020, which this game always uses next to 30019")
	c, err := create(valheim(30010, 30011)...) // saying the obvious is fine
	expect(c, err, 30010, 30011, 30007)

	move := func(ports map[string]int) (Server, error) {
		return s.UpdateServer(ctx, a.ID, ports, at, func(*Server) error { return nil })
	}
	moved, err := move(map[string]int{"game": 30012})
	expect(moved, err, 30012, 30013, 30002)
	moved, err = move(map[string]int{"game": 30011 + 2}) // onto its own old neighbour
	expect(moved, err, 30013, 30014, 30002)
	_, err = move(map[string]int{"game": 30009}) // 30010 belongs to another server
	refused(err, "query", "30010")
	_, err = move(map[string]int{"query": 30016})
	refused(err, "query", "Change the game port instead")
	moved, err = move(map[string]int{"rcon": 30017})
	expect(moved, err, 30013, 30014, 30017)
}

// Who sets a node up without a word about ports expects each game where its players look for it.
func TestUsualPorts(t *testing.T) {
	ctx := context.Background()
	bedrock := PortWish{Name: "game", Default: 19132}
	java := PortWish{Name: "game", Default: 25565}
	valheim := []PortWish{{Name: "game", Default: 2456}, {Name: "query", Default: 9999, Offset: 1}}
	for _, tc := range []struct {
		name       string
		start, end int
		local      bool
		servers    [][]PortWish
		want       [][]int
	}{
		{"nobody chose a range", DefaultPortStart, DefaultPortEnd, false,
			[][]PortWish{{bedrock}, {bedrock}, {java}, {java}, valheim, valheim},
			[][]int{{19132}, {25566}, {25565}, {25567}, {2456, 2457}, {25568, 25569}}},
		{"an admin chose one", 30000, 30009, false,
			[][]PortWish{{bedrock}, {java}, valheim}, [][]int{{30000}, {30001}, {30002, 30003}}},
		{"never a port of root", DefaultPortStart, DefaultPortEnd, false,
			[][]PortWish{{{Name: "web", Default: 80}}}, [][]int{{25566}}},
		{"the relay next door", DefaultPortStart, DefaultPortEnd, true,
			[][]PortWish{{{Name: "game", Default: 31000}}, {{Name: "game", Default: 31003}}}, [][]int{{25566}, {31003}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := open(t)
			owner, _ := seed(t, s, api.Quota{Servers: 50})
			node := Node{Node: api.Node{ID: NewID(), Name: "fresh", PublicHost: "h", Local: tc.local, PortStart: tc.start, PortEnd: tc.end, CreatedAt: time.Now()}}
			if err := errors.Join(s.CreateNode(ctx, node), s.SetSetting(ctx, RelaySetting, api.Relay{Enabled: true, PortStart: 31000, PortEnd: 31002})); err != nil {
				t.Fatal(err)
			}
			for i, wishes := range tc.servers {
				srv, err := s.CreateServer(ctx, newServer(owner, 10), wishes, Place{Candidates: []Candidate{{NodeID: node.ID}}})
				var got []int
				for _, p := range srv.Ports {
					got = append(got, p.Port)
				}
				if err != nil || !slices.Equal(got, tc.want[i]) {
					t.Errorf("server %d got %v, %v; want %v", i, got, err, tc.want[i])
				}
			}
		})
	}
}

// The range is still the limit for ports that people without admin rights ask for.
func TestUsualPortsAreNoLicence(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	owner, _ := seed(t, s, api.Quota{Servers: 50})
	node := Node{Node: api.Node{ID: NewID(), Name: "fresh", PublicHost: "h", PortStart: DefaultPortStart, PortEnd: DefaultPortEnd, CreatedAt: time.Now()}}
	if err := s.CreateNode(ctx, node); err != nil {
		t.Fatal(err)
	}
	for want, ok := range map[int]bool{19132: true, 19133: false, 26000: true} {
		_, err := s.CreateServer(ctx, newServer(owner, 10), []PortWish{{Name: "game", Default: 19132, Want: want}}, Place{Candidates: []Candidate{{NodeID: node.ID}}})
		if (err == nil) != ok {
			t.Errorf("%d: %v", want, err)
		}
	}
}

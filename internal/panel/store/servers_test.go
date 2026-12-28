package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/template"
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

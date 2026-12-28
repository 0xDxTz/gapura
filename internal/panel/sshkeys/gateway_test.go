package sshkeys

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/0xDxTz/game-panel/internal/api"
	"github.com/0xDxTz/game-panel/internal/panel/core"
	"github.com/0xDxTz/game-panel/internal/panel/sftpgw"
)

type servers struct{ core.Servers }

func (servers) Authorize(_ context.Context, _ core.Actor, id, _ string) (core.ServerRef, error) {
	return core.ServerRef{ID: id}, nil
}

type accounts struct{ core.Accounts }

// A key added on the account page opens the real gateway, for that account only.
func TestAddedKeySignsInToTheGateway(t *testing.T) {
	f := setup(t)
	k, private := ed(t)
	f.call("POST", "/api/account/ssh-keys", api.CreateSSHKeyRequest{PublicKey: line(k)}, 201, nil)
	gateway, err := sftpgw.New(accounts{}, f.Service, servers{}, f.rec, filepath.Join(t.TempDir(), "host"))
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- gateway.Serve(ctx, addr) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	dial := func(user string) error {
		c, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second})
		if err == nil {
			c.Close()
		}
		return err
	}
	for range 100 { // until it listens
		if c, err := net.Dial("tcp", addr); err == nil {
			c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := dial("root.srv1"); err != nil {
		t.Fatal(err)
	}
	if dial("bob.srv1") == nil {
		t.Fatal("the key opened another account")
	}
	var list []api.SSHKey
	f.call("GET", "/api/account/ssh-keys", nil, 200, &list)
	if len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("after signing in %+v", list)
	}
	f.call("DELETE", "/api/account/ssh-keys/"+list[0].ID, nil, 204, nil)
	if dial("root.srv1") == nil {
		t.Fatal("a removed key still signs in")
	}
}

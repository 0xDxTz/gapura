package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/0xDxTz/game-panel/internal/api"
)

// first is a panel as version 0001 left it, with something in every table.
const first = `
INSERT INTO users VALUES
	('u1','root','root@example.com','$argon2id$a','admin',0,'sealed',1,77,0,0,0,0,1000,2000),
	('u2','Ayu','ayu@example.com','$argon2id$b','user',1,'',0,0,3,4096,200,10240,1001,NULL);
INSERT INTO recovery_codes VALUES ('u1','c1'),('u1','c2');
INSERT INTO sessions VALUES ('s1','t1','u1','192.0.2.1','Firefox',1,2,99999999999999);
INSERT INTO api_keys VALUES ('k1','u2','ci','gpk_abc','h1',5,NULL,NULL),('k2','u1','old','gpk_def','h2',5,6,7);
INSERT INTO nodes VALUES
	('n1','Local',1,'nt1','play.example.com',25565,28564,0,0,'{"version":"0.1.0","warnings":[]}',50,1),
	('n2','vps',0,'nt2','198.51.100.7',30000,30010,8192,0,NULL,NULL,2);
INSERT INTO templates VALUES ('mine','id: mine',3,4);
INSERT INTO servers VALUES
	('srv1','Survival','Our "world"','srv1','u2','n1','paper','{"id":"paper"}','','{"VERSION":"1.21"}',2048,100,5120,1,1,0,'',10),
	('srv2','Rust','','abcdefgh','u1','n2','rust','{"id":"rust"}','./run','{}',4096,0,0,0,0,1,'The disk is full.',11);
INSERT INTO deletions VALUES ('gone1','n2',20),('gone2','n2',21);
INSERT INTO server_ports VALUES ('srv1','n1','game','tcp',25565,0),('srv2','n2','game','udp',30000,0),('srv2','n2','rcon','tcp',30001,1);
INSERT INTO members VALUES ('srv1','u1','["power","files.read"]',30),('srv2','u2','[]',31);
INSERT INTO backups VALUES
	('b1','srv1','Before update','ready','',123,'abc',1,'Ayu',NULL,0,40,41),
	('b2','srv1','Nightly','failed','disk full',0,'',0,'schedule: Nightly','c1',7,42,43),
	('b3','srv2','Now','running','',0,'',0,'root',NULL,0,44,NULL);
INSERT INTO schedules VALUES ('c1','srv1','Nightly','0 4 * * *','Asia/Jakarta',1,0,'[{"action":"backup","payload":"7","delay_seconds":0}]',45,'ok');
INSERT INTO activity (event, actor_id, actor_name, server_id, server_name, ip, data, at) VALUES
	('server.create','u2','Ayu','srv1','Survival','192.0.2.1','{"node_id":"n1"}',10), ('auth.login','u1','root','','','::1','{}',12);
INSERT INTO webhooks VALUES
	('w1','Chat','https://discord.com/api/webhooks/1/x','discord','["server.*"]',1,'sealed1','200 OK',60,50),
	('w2','Own','https://example.com/hook','json','["*","auth.login"]',0,'sealed2','',NULL,51);`

// dump returns every row of a table as text, limited to the given columns.
func dump(t *testing.T, db *sql.DB, table string, columns []string) []string {
	t.Helper()
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = "quote(" + c + ")"
	}
	rows, err := all(t.Context(), db, scanString, "SELECT "+strings.Join(quoted, " || '|' || ")+" FROM "+table)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(rows)
	return rows
}

func old(t *testing.T, path, content string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	schema, err := migrations.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{string(schema), "PRAGMA user_version = 1", content} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// Real panels have a database of version 0001. Not one value may get lost.
func TestMigrationKeepsEverything(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "gapura.db")
	db := old(t, path, first)
	tables, err := all(ctx, db, scanString, "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatal(err)
	}
	columns, before := map[string][]string{}, map[string][]string{}
	for _, table := range tables {
		if columns[table], err = all(ctx, db, scanString, "SELECT name FROM pragma_table_info(?)", table); err != nil {
			t.Fatal(err)
		}
		if before[table] = dump(t, db, table, columns[table]); len(before[table]) == 0 {
			t.Errorf("the test has nothing in %s", table)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, table := range tables {
		if after := dump(t, s.R, table, columns[table]); !slices.Equal(after, before[table]) {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, strings.Join(after, "\n"), strings.Join(before[table], "\n"))
		}
	}
	for _, check := range []string{"PRAGMA integrity_check", "PRAGMA foreign_key_check"} {
		var problem string
		if err := s.W.QueryRow(check).Scan(&problem); err != sql.ErrNoRows && problem != "ok" {
			t.Errorf("%s: %s %v", check, problem, err)
		}
	}

	// The code of today reads what was written then, with sensible new values.
	u, err := s.GetUser(ctx, "u2")
	if err != nil || u.Quota != (api.Quota{Servers: 3, MemoryMB: 4096, CPUPercent: 200, DiskMB: 10240}) || !u.Suspended {
		t.Errorf("%+v %v", u, err)
	}
	srv, err := s.GetServer(ctx, "srv1", "u1")
	if err != nil || srv.StatusSlug != "" || srv.SleepMinutes != 0 || srv.Moving() || len(srv.Ports) != 1 || len(srv.MemberPermissions) != 2 {
		t.Errorf("%+v %v", srv, err)
	}
	if list, err := s.ListBackups(ctx, "srv1"); err != nil || len(list) != 2 || list[1].Location != "node" || list[1].ObjectKey != "" || !list[1].Locked {
		t.Errorf("%+v %v", list, err)
	}
	if list, err := s.ListWebhooks(ctx); err != nil || len(list) != 2 || list[0].ChatID != "" || list[0].SealedSecret != "sealed1" || list[0].LastSentAt == nil {
		t.Errorf("%+v %v", list, err)
	}
	if list, err := s.PendingDeletions(ctx, "n2"); err != nil || !slices.Equal(list, []string{"gone1", "gone2"}) {
		t.Errorf("%v %v", list, err)
	}
}

// What the new schema promises, on a database that was migrated to it.
func TestConstraintsAfterMigration(t *testing.T) {
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "gapura.db")
	if err := old(t, path, first).Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	exec := func(q string) error { _, err := s.W.Exec(q); return err }
	for _, q := range []string{
		"UPDATE servers SET status_slug = 'ours' WHERE id = 'srv1'",
		"INSERT INTO webhooks (id, name, url, format, chat_id, events, enabled, secret, created_at) VALUES ('w3','T','','telegram','-1','[]',1,'x',1)",
		"INSERT INTO deletions VALUES ('gone1','n1',22)", // files on two nodes
		"INSERT INTO database_hosts (id, name, host, port, username, password, created_at) VALUES ('h1','db','h',3306,'u','p',1)",
		"INSERT INTO databases VALUES ('d1','srv1','h1','s_srv1_a','s_srv1_a','p',1)",
		"INSERT INTO transfers (server_id, to_node_id, state, started_at) VALUES ('srv1','n2','packing',1)",
		"INSERT INTO ssh_keys (id, user_id, name, public_key, fingerprint, created_at) VALUES ('sk','u2','k','ssh-ed25519 A','SHA256:a',1)",
		"INSERT INTO password_links VALUES ('l1','u2',99)",
		"INSERT INTO addons (id, server_id, source, project_id, slug, name, icon_url, url, version_id, version, channel, published_at, file, size_bytes, installed_at) VALUES ('a1','srv1','modrinth','p','p','P','','','v','1','release',1,'plugins/p.jar',1,1)",
	} {
		if err := exec(q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
	for _, q := range []string{
		"UPDATE servers SET status_slug = 'ours' WHERE id = 'srv2'",
		"INSERT INTO webhooks (id, name, url, format, events, enabled, secret, created_at) VALUES ('w4','T','','carrier pigeon','[]',1,'x',1)",
		"INSERT INTO databases VALUES ('d2','srv2','h1','s_srv1_a','x','p',1)",
		"INSERT INTO databases VALUES ('d3','nobody','h1','other','x','p',1)",
		"INSERT INTO transfers (server_id, to_node_id, state, started_at) VALUES ('srv1','n1','packing',1)",
		"INSERT INTO ssh_keys (id, user_id, name, public_key, fingerprint, created_at) VALUES ('sk2','u2','k','ssh-ed25519 A','SHA256:a',1)",
		"DELETE FROM database_hosts",
	} {
		if exec(q) == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	// With the server goes everything of it, except the database: that one waits to be dropped.
	if err := s.DeleteServer(ctx, "srv1", false); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"addons": 0, "transfers": 0, "databases WHERE server_id IS NULL": 1, "databases": 1} {
		if n, err := one(ctx, s.R, scanInt, "SELECT count(*) FROM "+table); err != nil || n != want {
			t.Errorf("%s: %d, want %d (%v)", table, n, want, err)
		}
	}
	if err := s.DeleteUser(ctx, "u2"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"ssh_keys", "password_links"} {
		if n, err := one(ctx, s.R, scanInt, "SELECT count(*) FROM "+table); err != nil || n != 0 {
			t.Errorf("%s: %d left (%v)", table, n, err)
		}
	}
}

// A migration that fails must leave the old database as it was, ready for the
// old version.
func TestFailedMigrationChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gapura.db")
	// Its name is taken, so 0002 stops halfway.
	db := old(t, path, first+"CREATE TABLE imports (x);")
	defer db.Close()
	if s, err := Open(context.Background(), path); err == nil {
		s.Close()
		t.Fatal("the migration did not fail")
	}
	var version, webhooks, tables int
	if err := db.QueryRow("SELECT (SELECT user_version FROM pragma_user_version), (SELECT count(*) FROM webhooks), "+
		"(SELECT count(*) FROM sqlite_master WHERE name IN ('settings','addons','transfers'))").Scan(&version, &webhooks, &tables); err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(version, webhooks, tables), "1 2 0"; got != want {
		t.Errorf("version, webhooks and new tables: %s, want %s", got, want)
	}
}

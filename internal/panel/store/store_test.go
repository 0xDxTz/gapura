package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenMigratesAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "with space?.db")
	for range 2 {
		s, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		var n, fk int
		if err := s.R.QueryRow("SELECT count(*) FROM servers").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if err := s.W.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
			t.Fatalf("foreign_keys = %d, %v", fk, err)
		}
		if _, err := s.R.Exec("DELETE FROM servers"); err == nil {
			t.Fatal("read pool accepted a write")
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

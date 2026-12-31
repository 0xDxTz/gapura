package store

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOpenMigratesAndReopens(t *testing.T) {
	name := "with space?.db"
	if runtime.GOOS == "windows" { // does not allow the question mark
		name = "with space#.db"
	}
	path := filepath.Join(t.TempDir(), name)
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

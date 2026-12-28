package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// TakenError means that a value which must be unique is already in use.
type TakenError struct{ Field string }

func (e *TakenError) Error() string { return e.Field + " is already in use" }

// taken turns "UNIQUE constraint failed: users.email" into a TakenError.
func taken(err error) error {
	if err == nil {
		return nil
	}
	if _, cols, ok := strings.Cut(err.Error(), "UNIQUE constraint failed: "); ok {
		col, _, _ := strings.Cut(cols, " ")
		col = strings.TrimSuffix(col, ",")
		return &TakenError{Field: col[strings.LastIndexByte(col, '.')+1:]}
	}
	return err
}

// querier is a pool or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type scanner interface{ Scan(...any) error }

// all collects every row; it returns an empty slice, not nil, because lists
// are sent as JSON arrays.
func all[T any](ctx context.Context, q querier, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func one[T any](ctx context.Context, q querier, scan func(scanner) (T, error), query string, args ...any) (T, error) {
	v, err := scan(q.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return v, err
}

// Backup writes a consistent copy of the database to a new file, also while
// the panel is running.
func (s *Store) Backup(ctx context.Context, path string) error {
	if _, err := s.W.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("copy database: %w", err)
	}
	return nil
}

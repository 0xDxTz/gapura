package databases

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

const (
	dialTimeout = 5 * time.Second
	callTimeout = 15 * time.Second

	errDatabaseExists = 1007
	errAccessDenied   = 1045
	errUserStatement  = 1396 // "Operation CREATE USER failed": it exists
)

// errNotAllowed: no right to a database, a table, an administrative statement,
// or to pass on rights.
var errNotAllowed = []uint16{1044, 1142, 1227, 1410}

// target is a database host with its password in the clear.
type target struct {
	Host, Username, Password string
	Port                     int
}

// sqlError is what may be said about a failed statement. The statement itself
// is left out: it can hold a password, and servers quote parts of it.
type sqlError struct {
	doing string
	code  uint16
	err   error // nil when the text of the server's answer could quote a secret
}

func (e *sqlError) Error() string {
	if e.err != nil {
		return e.doing + ": " + e.err.Error()
	}
	return fmt.Sprintf("%s: error %d", e.doing, e.code)
}

func code(err error) uint16 {
	var m *mysql.MySQLError
	var s *sqlError
	switch {
	case errors.As(err, &s):
		return s.code
	case errors.As(err, &m):
		return m.Number
	}
	return 0
}

// with opens one connection, runs fn and closes it. Changes are rare, so an
// idle connection per host would only be something else that can break.
func (t target) with(ctx context.Context, fn func(context.Context, *sql.Conn) error) error {
	c := mysql.NewConfig()
	c.User, c.Passwd = t.Username, t.Password
	c.Net, c.Addr = "tcp", net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	c.Timeout, c.ReadTimeout, c.WriteTimeout = dialTimeout, callTimeout, callTimeout
	c.TLSConfig = "preferred" // encrypted when the host can do it
	c.Logger = &mysql.NopLogger{}
	connector, err := mysql.NewConnector(c)
	if err != nil {
		return err
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return &sqlError{"sign in", code(err), err}
	}
	defer conn.Close()
	return fn(ctx, conn)
}

// Names go into statements that take no parameters. They are made by the panel
// from these characters only; quoting them on top costs nothing.
var (
	safeName     = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	safePassword = regexp.MustCompile(`^[A-Za-z0-9]{20,64}$`)
)

func ident(name string) string { return "`" + strings.ReplaceAll(name, "`", "``") + "`" }

func text(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `''`).Replace(s) + "'"
}

// account is 'name'@'%': games connect from any node.
func account(name string) string { return text(name) + "@'%'" }

func check(name, password string) error {
	if !safeName.MatchString(name) || (password != "" && !safePassword.MatchString(password)) {
		return errors.New("refusing an unexpected name or password")
	}
	return nil
}

func newPassword() string { return rand.Text() + rand.Text()[:6] } // 160 bits

func exec(ctx context.Context, c *sql.Conn, doing, statement string, secret bool) error {
	if _, err := c.ExecContext(ctx, statement); err != nil {
		e := &sqlError{doing: doing, code: code(err)}
		if !secret || e.code == 0 { // without a code it never came from the server
			e.err = err
		}
		return e
	}
	return nil
}

// create makes a database and a user of the same name who can do everything in
// it and nothing elsewhere. What it made before a failure is removed again;
// errDatabaseExists means that nothing was touched.
func (t target) create(ctx context.Context, name, password string) error {
	if err := check(name, password); err != nil {
		return err
	}
	return t.with(ctx, func(ctx context.Context, c *sql.Conn) error {
		if err := exec(ctx, c, "create database", "CREATE DATABASE "+ident(name)+" CHARACTER SET utf8mb4", false); err != nil {
			return err
		}
		err := exec(ctx, c, "create user", "CREATE USER "+account(name)+" IDENTIFIED BY "+text(password), true)
		if err == nil {
			if err = grant(ctx, c, name); err != nil {
				exec(ctx, c, "drop user", "DROP USER "+account(name), false) //nolint:errcheck // the first error matters
			}
		}
		if err != nil {
			exec(ctx, c, "drop database", "DROP DATABASE "+ident(name), false) //nolint:errcheck // the first error matters
		}
		return err
	})
}

func grant(ctx context.Context, c *sql.Conn, name string) error {
	// In a grant "_" stands for any character, so s_ab_x would also open
	// s_abcx. MySQL takes names literally only with partial_revokes on.
	pattern := strings.ReplaceAll(name, "_", `\_`)
	var literal sql.NullBool
	if c.QueryRowContext(ctx, "SELECT @@partial_revokes").Scan(&literal) == nil && literal.Bool {
		pattern = name
	}
	return exec(ctx, c, "grant", "GRANT ALL PRIVILEGES ON "+ident(pattern)+".* TO "+account(name), false)
}

// drop removes the database and its user, open connections included; what is
// not there any more is fine.
func (t target) drop(ctx context.Context, name string) error {
	if err := check(name, ""); err != nil {
		return err
	}
	return t.with(ctx, func(ctx context.Context, c *sql.Conn) error {
		if err := exec(ctx, c, "drop user", "DROP USER IF EXISTS "+account(name), false); err != nil {
			return err
		}
		kick(ctx, c, name)
		return exec(ctx, c, "drop database", "DROP DATABASE IF EXISTS "+ident(name), false)
	})
}

func (t target) setPassword(ctx context.Context, name, password string) error {
	if err := check(name, password); err != nil {
		return err
	}
	return t.with(ctx, func(ctx context.Context, c *sql.Conn) error {
		return exec(ctx, c, "change password", "ALTER USER "+account(name)+" IDENTIFIED BY "+text(password), true)
	})
}

// kick ends open connections of a user that was dropped; they would go on
// otherwise, and could hold up dropping the database. Best effort: it needs a
// privilege that the panel's account may lack.
func kick(ctx context.Context, c *sql.Conn, name string) {
	rows, err := c.QueryContext(ctx, "SELECT id FROM information_schema.processlist WHERE user = "+text(name))
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		c.ExecContext(ctx, "KILL "+strconv.FormatInt(id, 10)) //nolint:errcheck // see above
	}
}

// try finds out whether the account can do its job by doing it once.
func (t target) try(ctx context.Context, name string) error {
	if err := t.create(ctx, name, newPassword()); err != nil {
		return err
	}
	return t.drop(ctx, name)
}

package store

import (
	"database/sql"
	"fmt"
)

var (
	ErrUserExists      = fmt.Errorf("user already exists")
	ErrInvalidLogin    = fmt.Errorf("invalid email or password")
	ErrSessionNotFound = fmt.Errorf("session not found")
)

type Role string

const (
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
	RoleViewer   Role = "viewer"
)

// Level orders roles for "at least this role" checks: higher can do
// everything a lower role can.
func (r Role) Level() int {
	switch r {
	case RoleAdmin:
		return 2
	case RoleOperator:
		return 1
	default:
		return 0
	}
}

type User struct {
	ID    int64
	Email string
	Role  Role
}

func (s *Store) CountUsers() (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(email, passwordHash string, role Role) (User, error) {
	res, err := s.DB.Exec(`INSERT INTO users (email, password_hash, role) VALUES (?, ?, ?)`, email, passwordHash, role)
	if err != nil {
		return User{}, err
	}
	id, _ := res.LastInsertId()
	return User{ID: id, Email: email, Role: role}, nil
}

type UserSummary struct {
	ID        int64  `json:"id"`
	Email     string `json:"email"`
	Role      Role   `json:"role"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) ListUsers() ([]UserSummary, error) {
	rows, err := s.DB.Query(`SELECT id, email, role, created_at FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []UserSummary{}
	for rows.Next() {
		var u UserSummary
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, nil
}

func (s *Store) GetUserByEmail(email string) (id int64, passwordHash string, err error) {
	row := s.DB.QueryRow(`SELECT id, password_hash FROM users WHERE email = ?`, email)
	if err := row.Scan(&id, &passwordHash); err != nil {
		if err == sql.ErrNoRows {
			return 0, "", ErrInvalidLogin
		}
		return 0, "", err
	}
	return id, passwordHash, nil
}

func (s *Store) CreateSession(token string, userID int64) error {
	_, err := s.DB.Exec(`INSERT INTO sessions (token, user_id) VALUES (?, ?)`, token, userID)
	return err
}

func (s *Store) GetSessionUser(token string) (User, error) {
	row := s.DB.QueryRow(`
		SELECT users.id, users.email, users.role FROM sessions
		JOIN users ON users.id = sessions.user_id
		WHERE sessions.token = ?`, token)
	var u User
	if err := row.Scan(&u.ID, &u.Email, &u.Role); err != nil {
		if err == sql.ErrNoRows {
			return User{}, ErrSessionNotFound
		}
		return User{}, err
	}
	return u, nil
}

func (s *Store) DeleteSession(token string) error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	return err
}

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

type User struct {
	ID    int64
	Email string
}

func (s *Store) CountUsers() (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(email, passwordHash string) (User, error) {
	res, err := s.DB.Exec(`INSERT INTO users (email, password_hash) VALUES (?, ?)`, email, passwordHash)
	if err != nil {
		return User{}, err
	}
	id, _ := res.LastInsertId()
	return User{ID: id, Email: email}, nil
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
		SELECT users.id, users.email FROM sessions
		JOIN users ON users.id = sessions.user_id
		WHERE sessions.token = ?`, token)
	var u User
	if err := row.Scan(&u.ID, &u.Email); err != nil {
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

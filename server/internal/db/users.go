package db

import (
	"database/sql"
	"errors"
	"log"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID           int64
	Username     string
	PasswordHash string
	IsOwner      bool
}

var ErrInvalidCredentials = errors.New("invalid username or password")

func CreateUser(db *sql.DB, username, password string, isOwner bool) (*User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	res, err := db.Exec(
		`INSERT INTO users (username, password_hash, is_owner) VALUES (?, ?, ?)`,
		username, string(hash), isOwner,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &User{ID: id, Username: username, PasswordHash: string(hash), IsOwner: isOwner}, nil
}

func GetUserByUsername(db *sql.DB, username string) (*User, error) {
	row := db.QueryRow(`SELECT id, username, password_hash, is_owner FROM users WHERE username = ?`, username)
	var u User
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.IsOwner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	return &u, nil
}

func VerifyPassword(u *User, password string) error {
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return ErrInvalidCredentials
	}
	return nil
}

func IsOwner(db *sql.DB, userID int64) (bool, error) {
	var isOwner bool
	err := db.QueryRow(`SELECT is_owner FROM users WHERE id = ?`, userID).Scan(&isOwner)
	return isOwner, err
}

func BootstrapOwner(database *sql.DB) {
	_, err := GetUserByUsername(database, "owner")
	if err == ErrInvalidCredentials {
		if _, err := CreateUser(database, "owner", "changeme123", true); err != nil {
			log.Printf("failed to bootstrap owner: %v", err)
			return
		}
		log.Println("Bootstrapped owner account -> username: owner / password: changeme123 (CHANGE THIS)")
	}
}

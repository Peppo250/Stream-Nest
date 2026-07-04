package db

import (
	"database/sql"

	_ "github.com/mattn/go-sqlite3"
)

func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL,
		is_owner BOOLEAN NOT NULL DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS shared_folders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		path TEXT UNIQUE NOT NULL,
		display_name TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS permissions (
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		folder_id INTEGER NOT NULL REFERENCES shared_folders(id) ON DELETE CASCADE,
		PRIMARY KEY (user_id, folder_id)
	);
	`
	_, err := db.Exec(schema)
	return err
}

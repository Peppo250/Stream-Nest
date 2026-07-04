package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
)

// GetOrCreateJWTSecret returns the persisted signing secret for this
// server instance, generating and storing a new random one on first run.
func GetOrCreateJWTSecret(database *sql.DB) (string, error) {
	var secret string
	err := database.QueryRow(`SELECT value FROM server_config WHERE key = 'jwt_secret'`).Scan(&secret)
	if err == nil {
		return secret, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}

	// No secret yet — generate 32 random bytes and persist as base64.
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	secret = base64.StdEncoding.EncodeToString(raw)

	_, err = database.Exec(`INSERT INTO server_config (key, value) VALUES ('jwt_secret', ?)`, secret)
	if err != nil {
		return "", err
	}
	return secret, nil
}

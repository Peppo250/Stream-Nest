package db

import "database/sql"

type Device struct {
	ID        string `json:"id"`
	UserID    int64  `json:"userId"`
	Username  string `json:"username"`
	Label     string `json:"label"`
	Status    string `json:"status"`
	FirstSeen string `json:"firstSeen"`
	LastSeen  string `json:"lastSeen"`
}

// UpsertDevice registers a device on first sight (as 'pending') or updates
// last_seen if it already exists. Returns the device's current status so
// the caller can decide what claim to embed in the JWT.
func UpsertDevice(database *sql.DB, deviceID string, userID int64, label string) (status string, err error) {
	// The owner's very first device should auto-trust, otherwise the
	// bootstrap owner would need to approve their own device, which is
	// a confusing chicken-and-egg first-run experience.
	isOwner, _ := IsOwner(database, userID)

	var existing string
	err = database.QueryRow(`SELECT status FROM devices WHERE id = ?`, deviceID).Scan(&existing)
	if err == sql.ErrNoRows {
		initialStatus := "pending"
		if isOwner {
			initialStatus = "trusted"
		}
		_, err = database.Exec(
			`INSERT INTO devices (id, user_id, label, status) VALUES (?, ?, ?, ?)`,
			deviceID, userID, label, initialStatus,
		)
		return initialStatus, err
	}
	if err != nil {
		return "", err
	}

	_, err = database.Exec(`UPDATE devices SET last_seen = CURRENT_TIMESTAMP WHERE id = ?`, deviceID)
	return existing, err
}

func GetDeviceStatus(database *sql.DB, deviceID string) (string, error) {
	var status string
	err := database.QueryRow(`SELECT status FROM devices WHERE id = ?`, deviceID).Scan(&status)
	if err == sql.ErrNoRows {
		return "", nil // unknown device — caller should treat as not-yet-registered
	}
	return status, err
}

func ListDevices(database *sql.DB) ([]Device, error) {
	rows, err := database.Query(`
		SELECT d.id, d.user_id, u.username, d.label, d.status, d.first_seen, d.last_seen
		FROM devices d JOIN users u ON u.id = d.user_id
		ORDER BY d.last_seen DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.UserID, &d.Username, &d.Label, &d.Status, &d.FirstSeen, &d.LastSeen); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func SetDeviceStatus(database *sql.DB, deviceID, status string) error {
	_, err := database.Exec(`UPDATE devices SET status = ? WHERE id = ?`, status, deviceID)
	return err
}

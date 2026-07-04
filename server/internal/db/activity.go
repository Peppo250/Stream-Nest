package db

import "database/sql"

type ActivityEvent struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FilePath  string `json:"filePath"`
	Event     string `json:"event"`
	Timestamp string `json:"timestamp"`
}

var validEvents = map[string]bool{
	"started": true, "paused": true, "resumed": true, "finished": true,
}

func LogActivity(database *sql.DB, userID int64, filePath, event string) error {
	if !validEvents[event] {
		return sql.ErrNoRows // reuse as a cheap "invalid input" signal
	}
	_, err := database.Exec(
		`INSERT INTO activity_log (user_id, file_path, event) VALUES (?, ?, ?)`,
		userID, filePath, event,
	)
	return err
}

// GetActivityLog returns the full cross-user event history, joined with
// usernames for display. Intended for owner-only access.
func GetActivityLog(database *sql.DB, limit int) ([]ActivityEvent, error) {
	rows, err := database.Query(`
		SELECT a.id, u.username, a.file_path, a.event, a.timestamp
		FROM activity_log a
		JOIN users u ON u.id = a.user_id
		ORDER BY a.timestamp DESC, a.id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ActivityEvent
	for rows.Next() {
		var e ActivityEvent
		if err := rows.Scan(&e.ID, &e.Username, &e.FilePath, &e.Event, &e.Timestamp); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

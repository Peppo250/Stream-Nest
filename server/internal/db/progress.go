package db

import "database/sql"

type Progress struct {
	FilePath     string  `json:"filePath"`
	PositionSecs float64 `json:"positionSecs"`
	DurationSecs float64 `json:"durationSecs"`
}

func SaveProgress(database *sql.DB, userID int64, p Progress) error {
	_, err := database.Exec(`
		INSERT INTO playback_progress (user_id, file_path, position_secs, duration_secs, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(user_id, file_path)
		DO UPDATE SET position_secs = excluded.position_secs,
		              duration_secs = excluded.duration_secs,
		              updated_at = CURRENT_TIMESTAMP
	`, userID, p.FilePath, p.PositionSecs, p.DurationSecs)
	return err
}

func GetAllProgress(database *sql.DB, userID int64) ([]Progress, error) {
	rows, err := database.Query(`
		SELECT file_path, position_secs, duration_secs
		FROM playback_progress WHERE user_id = ?
		ORDER BY updated_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Progress
	for rows.Next() {
		var p Progress
		if err := rows.Scan(&p.FilePath, &p.PositionSecs, &p.DurationSecs); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func GetProgress(database *sql.DB, userID int64, filePath string) (*Progress, error) {
	var p Progress
	err := database.QueryRow(`
		SELECT file_path, position_secs, duration_secs
		FROM playback_progress WHERE user_id = ? AND file_path = ?
	`, userID, filePath).Scan(&p.FilePath, &p.PositionSecs, &p.DurationSecs)
	if err == sql.ErrNoRows {
		return nil, nil // no saved progress, not an error
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

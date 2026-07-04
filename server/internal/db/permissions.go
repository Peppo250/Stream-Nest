package db

import (
	"database/sql"
	"path/filepath"
)

// UserCanAccessFolder checks whether userID has permission for the shared
// folder matching folderPath. Owners always have access.
func UserCanAccessFolder(db *sql.DB, userID int64, folderPath string) (bool, error) {
	var isOwner bool
	if err := db.QueryRow(`SELECT is_owner FROM users WHERE id = ?`, userID).Scan(&isOwner); err != nil {
		return false, err
	}
	if isOwner {
		return true, nil
	}

	// Normalize paths to use forward slashes for matching.
	folderPath = filepath.ToSlash(folderPath)

	var count int
	err := db.QueryRow(`
		SELECT COUNT(*) FROM permissions p
		JOIN shared_folders f ON f.id = p.folder_id
		WHERE p.user_id = ? AND (
			? = f.path OR
			? LIKE f.path || '/%'
		)
	`, userID, folderPath, folderPath).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func AddSharedFolder(db *sql.DB, path, displayName string) (int64, error) {
	res, err := db.Exec(
		`INSERT OR IGNORE INTO shared_folders (path, display_name) VALUES (?, ?)`,
		path, displayName,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil || id == 0 {
		// already existed — fetch its id
		row := db.QueryRow(`SELECT id FROM shared_folders WHERE path = ?`, path)
		row.Scan(&id)
	}
	return id, nil
}

func GrantPermission(db *sql.DB, userID, folderID int64) error {
	_, err := db.Exec(
		`INSERT OR IGNORE INTO permissions (user_id, folder_id) VALUES (?, ?)`,
		userID, folderID,
	)
	return err
}

// AccessibleFolderPaths returns every shared_folders.path the user is
// allowed to see. Owners see everything (handled by caller).
func AccessibleFolderPaths(db *sql.DB, userID int64) ([]string, error) {
	rows, err := db.Query(`
		SELECT f.path FROM shared_folders f
		JOIN permissions p ON p.folder_id = f.id
		WHERE p.user_id = ?
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, nil
}

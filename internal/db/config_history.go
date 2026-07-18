package db

import (
	"database/sql"
	"fmt"
)

// ConfigChange records a single change to a configuration value.
type ConfigChange struct {
	ID        int64  `json:"id"`
	ChangedAt int64  `json:"changed_at"`
	ConfigKey string `json:"config_key"`
	OldValue  string `json:"old_value"`
	NewValue  string `json:"new_value"`
}

// InsertConfigChange records a configuration change in the config_history table.
func InsertConfigChange(db *sql.DB, key, oldValue, newValue string) error {
	query := `
		INSERT INTO config_history (changed_at, config_key, old_value, new_value)
		VALUES (unixepoch(), ?, ?, ?)`

	_, err := db.Exec(query, key, oldValue, newValue)
	if err != nil {
		return fmt.Errorf("insert config change for %s: %w", key, err)
	}
	return nil
}

// GetConfigHistory returns the most recent config changes, newest first.
func GetConfigHistory(db *sql.DB, limit int) ([]ConfigChange, error) {
	if limit <= 0 {
		limit = 50
	}

	query := `
		SELECT id, changed_at, config_key,
			COALESCE(old_value, ''), COALESCE(new_value, '')
		FROM config_history
		ORDER BY changed_at DESC
		LIMIT ?`

	rows, err := db.Query(query, limit)
	if err != nil {
		return nil, fmt.Errorf("query config history: %w", err)
	}
	defer rows.Close()

	var changes []ConfigChange
	for rows.Next() {
		var c ConfigChange
		if err := rows.Scan(
			&c.ID, &c.ChangedAt, &c.ConfigKey,
			&c.OldValue, &c.NewValue,
		); err != nil {
			return nil, fmt.Errorf("scan config change: %w", err)
		}
		changes = append(changes, c)
	}
	return changes, rows.Err()
}

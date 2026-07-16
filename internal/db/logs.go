package db

import (
	"database/sql"
	"fmt"
	"time"

	"hyperliquid-agent/internal/config"
)

const (
	// MaxLogEntries is the maximum number of log entries to retain.
	// When exceeded, the oldest entries are automatically deleted.
	MaxLogEntries = 10000
)

// InsertLog inserts a log entry into the database.
// If the total count exceeds MaxLogEntries, oldest entries are automatically pruned.
func InsertLog(db *sql.DB, level, message string, data ...interface{}) error {
	ts := time.Now().Unix()

	var dataStr string
	if len(data) > 0 {
		dataStr = fmt.Sprint(data...)
	}

	_, err := db.Exec(
		`INSERT INTO logs (timestamp, level, message, data) VALUES (?, ?, ?, ?)`,
		ts, level, message, dataStr,
	)
	if err != nil {
		return fmt.Errorf("insert log: %w", err)
	}

	// Prune old entries if over the limit
	pruneOldLogs(db)

	return nil
}

// InsertLogEntry inserts a structured LogEntry.
func InsertLogEntry(db *sql.DB, entry *config.LogEntry) error {
	return InsertLog(db, entry.Level, entry.Message, entry.Data)
}

// QueryLogs returns log entries, optionally filtered by level.
// Results are ordered newest first.
func QueryLogs(db *sql.DB, level string, limit int) ([]config.LogEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > MaxLogEntries {
		limit = MaxLogEntries
	}

	var query string
	var args []interface{}

	if level != "" {
		query = `SELECT timestamp, level, message, COALESCE(data, '')
			FROM logs WHERE level = ?
			ORDER BY id DESC LIMIT ?`
		args = []interface{}{level, limit}
	} else {
		query = `SELECT timestamp, level, message, COALESCE(data, '')
			FROM logs ORDER BY id DESC LIMIT ?`
		args = []interface{}{limit}
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query logs: %w", err)
	}
	defer rows.Close()

	var entries []config.LogEntry
	for rows.Next() {
		var e config.LogEntry
		var ts int64
		if err := rows.Scan(&ts, &e.Level, &e.Message, &e.Data); err != nil {
			return nil, fmt.Errorf("scan log entry: %w", err)
		}
		e.Timestamp = time.Unix(ts, 0).UTC().Format(time.RFC3339)
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// QueryRecentLogs returns the most recent N log entries regardless of level.
func QueryRecentLogs(db *sql.DB, limit int) ([]config.LogEntry, error) {
	return QueryLogs(db, "", limit)
}

// ClearLogs deletes all log entries from the database.
func ClearLogs(db *sql.DB) error {
	_, err := db.Exec(`DELETE FROM logs`)
	if err != nil {
		return fmt.Errorf("clear logs: %w", err)
	}
	return nil
}

// GetLogCount returns the total number of log entries.
func GetLogCount(db *sql.DB) (int, error) {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM logs`).Scan(&count)
	return count, err
}

// pruneOldLogs deletes the oldest log entries when the total exceeds MaxLogEntries.
func pruneOldLogs(db *sql.DB) {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM logs`).Scan(&count)
	if err != nil || count <= MaxLogEntries {
		return
	}

	excess := count - MaxLogEntries
	if excess > 0 {
		// Delete the oldest 'excess' entries
		_, _ = db.Exec(`
			DELETE FROM logs WHERE id IN (
				SELECT id FROM logs ORDER BY id ASC LIMIT ?
			)`, excess,
		)
	}
}

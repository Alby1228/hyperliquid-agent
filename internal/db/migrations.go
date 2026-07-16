package db

import (
	"database/sql"
	"fmt"
)

// RunMigrations initializes the SQLite database schema.
// All tables use IF NOT EXISTS so this is safe to call on every startup.
func RunMigrations(db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS config (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS trades (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			coin TEXT NOT NULL,
			direction TEXT NOT NULL,
			size REAL NOT NULL,
			price REAL NOT NULL,
			leverage INTEGER NOT NULL,
			pnl REAL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'open',
			ai_reason TEXT,
			opened_at INTEGER NOT NULL,
			closed_at INTEGER
		)`,

		`CREATE TABLE IF NOT EXISTS orders (
			id INTEGER PRIMARY KEY,
			coin TEXT NOT NULL,
			direction TEXT NOT NULL,
			type TEXT NOT NULL,
			size REAL NOT NULL,
			price REAL NOT NULL,
			status TEXT NOT NULL DEFAULT 'open',
			created_at INTEGER NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp INTEGER NOT NULL,
			level TEXT NOT NULL,
			message TEXT NOT NULL,
			data TEXT
		)`,

		`CREATE TABLE IF NOT EXISTS wallet_session (
			id INTEGER PRIMARY KEY DEFAULT 1,
			topic TEXT,
			address TEXT,
			chain_id TEXT,
			expiry INTEGER,
			is_connected INTEGER DEFAULT 0
		)`,

		`CREATE TABLE IF NOT EXISTS coin_listing_history (
			coin TEXT PRIMARY KEY,
			first_seen_at INTEGER NOT NULL
		)`,

		`CREATE INDEX IF NOT EXISTS idx_trades_status ON trades(status)`,
		`CREATE INDEX IF NOT EXISTS idx_trades_opened_at ON trades(opened_at)`,
		`CREATE INDEX IF NOT EXISTS idx_trades_coin ON trades(coin)`,
		`CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_level ON logs(level)`,
		`CREATE INDEX IF NOT EXISTS idx_logs_timestamp ON logs(timestamp)`,
	}

	for i, q := range queries {
		if _, err := db.Exec(q); err != nil {
			return fmt.Errorf("migration %d failed: %w", i+1, err)
		}
	}

	return nil
}

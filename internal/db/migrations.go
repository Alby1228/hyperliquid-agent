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

		// ---------- multi-agent decision ledger ----------

		`CREATE TABLE IF NOT EXISTS decision_cycles (
			cycle_id TEXT PRIMARY KEY,
			symbol TEXT NOT NULL,
			timestamp INTEGER NOT NULL,
			trigger TEXT NOT NULL,
			consensus_met INTEGER DEFAULT 0,
			consensus_direction TEXT,
			vetoed INTEGER DEFAULT 0,
			weighted_score REAL,
			chief_action TEXT,
			chief_size_fraction REAL,
			chief_rationale TEXT,
			order_result TEXT,
			created_at INTEGER NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS agent_votes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			cycle_id TEXT NOT NULL REFERENCES decision_cycles(cycle_id),
			agent TEXT NOT NULL,
			direction TEXT NOT NULL,
			confidence REAL NOT NULL,
			size_fraction REAL NOT NULL,
			veto INTEGER DEFAULT 0,
			veto_reason TEXT,
			rationale TEXT,
			virtual_pnl REAL,
			entry_price REAL,
			exit_price REAL,
			created_at INTEGER NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS weights_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			week_start TEXT NOT NULL,
			agent TEXT NOT NULL,
			sharpe_ratio REAL,
			weight REAL,
			non_flat_count INTEGER,
			mean_return REAL,
			std_return REAL,
			created_at INTEGER NOT NULL,
			UNIQUE(week_start, agent)
		)`,

		`CREATE TABLE IF NOT EXISTS config_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			changed_at INTEGER NOT NULL,
			config_key TEXT NOT NULL,
			old_value TEXT,
			new_value TEXT
		)`,

		`CREATE INDEX IF NOT EXISTS idx_decision_cycles_timestamp ON decision_cycles(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_decision_cycles_symbol ON decision_cycles(symbol)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_votes_cycle_id ON agent_votes(cycle_id)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_votes_agent ON agent_votes(agent)`,
		`CREATE INDEX IF NOT EXISTS idx_weights_history_week ON weights_history(week_start)`,
		`CREATE INDEX IF NOT EXISTS idx_weights_history_agent ON weights_history(agent)`,
	}

	for i, q := range queries {
		if _, err := db.Exec(q); err != nil {
			return fmt.Errorf("migration %d failed: %w", i+1, err)
		}
	}

	return nil
}

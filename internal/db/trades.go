package db

import (
	"database/sql"
	"fmt"

	"hyperliquid-agent/internal/config"
)

// InsertTrade inserts a new trade record and returns its ID.
func InsertTrade(db *sql.DB, trade *config.Trade) (int64, error) {
	query := `
		INSERT INTO trades (coin, direction, size, price, leverage, pnl, status, ai_reason, opened_at, closed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	result, err := db.Exec(query,
		trade.Coin,
		trade.Direction,
		trade.Size,
		trade.Price,
		trade.Leverage,
		trade.PnL,
		trade.Status,
		trade.AIReason,
		trade.OpenedAt,
		trade.ClosedAt,
	)
	if err != nil {
		return 0, fmt.Errorf("insert trade: %w", err)
	}
	return result.LastInsertId()
}

// UpdateTrade updates an existing trade's fields.
func UpdateTrade(db *sql.DB, trade *config.Trade) error {
	query := `
		UPDATE trades
		SET coin = ?, direction = ?, size = ?, price = ?, leverage = ?,
		    pnl = ?, status = ?, ai_reason = ?, closed_at = ?
		WHERE id = ?`

	_, err := db.Exec(query,
		trade.Coin,
		trade.Direction,
		trade.Size,
		trade.Price,
		trade.Leverage,
		trade.PnL,
		trade.Status,
		trade.AIReason,
		trade.ClosedAt,
		trade.ID,
	)
	if err != nil {
		return fmt.Errorf("update trade %d: %w", trade.ID, err)
	}
	return nil
}

// CloseTrade marks a trade as closed and records its PnL.
func CloseTrade(db *sql.DB, id int64, pnl float64, closedAt string) error {
	query := `UPDATE trades SET pnl = ?, status = 'closed', closed_at = ? WHERE id = ?`
	_, err := db.Exec(query, pnl, closedAt, id)
	if err != nil {
		return fmt.Errorf("close trade %d: %w", id, err)
	}
	return nil
}

// QueryTradesParams defines parameters for paginated trade queries.
type QueryTradesParams struct {
	Status string // "open", "closed", or "" for all
	Coin   string // filter by coin, or "" for all
	Limit  int    // max results (default 50)
	Offset int    // pagination offset
}

// QueryTrades returns trades matching the given filters with pagination.
func QueryTrades(db *sql.DB, params QueryTradesParams) ([]config.Trade, error) {
	if params.Limit <= 0 {
		params.Limit = 50
	}

	query := `SELECT id, coin, direction, size, price, leverage, pnl, status,
		COALESCE(ai_reason, ''), opened_at, COALESCE(closed_at, '')
		FROM trades WHERE 1=1`
	args := []interface{}{}

	if params.Status != "" {
		query += ` AND status = ?`
		args = append(args, params.Status)
	}
	if params.Coin != "" {
		query += ` AND coin = ?`
		args = append(args, params.Coin)
	}

	query += ` ORDER BY id DESC LIMIT ? OFFSET ?`
	args = append(args, params.Limit, params.Offset)

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query trades: %w", err)
	}
	defer rows.Close()

	var trades []config.Trade
	for rows.Next() {
		var t config.Trade
		if err := rows.Scan(
			&t.ID, &t.Coin, &t.Direction, &t.Size, &t.Price,
			&t.Leverage, &t.PnL, &t.Status, &t.AIReason,
			&t.OpenedAt, &t.ClosedAt,
		); err != nil {
			return nil, fmt.Errorf("scan trade: %w", err)
		}
		trades = append(trades, t)
	}
	return trades, rows.Err()
}

// GetOpenPositions returns all trades with status 'open' (current positions).
func GetOpenPositions(db *sql.DB) ([]config.Trade, error) {
	return QueryTrades(db, QueryTradesParams{
		Status: "open",
		Limit:  200,
	})
}

// GetTradeByID returns a single trade by its ID.
func GetTradeByID(db *sql.DB, id int64) (*config.Trade, error) {
	query := `SELECT id, coin, direction, size, price, leverage, pnl, status,
		COALESCE(ai_reason, ''), opened_at, COALESCE(closed_at, '')
		FROM trades WHERE id = ?`

	var t config.Trade
	err := db.QueryRow(query, id).Scan(
		&t.ID, &t.Coin, &t.Direction, &t.Size, &t.Price,
		&t.Leverage, &t.PnL, &t.Status, &t.AIReason,
		&t.OpenedAt, &t.ClosedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get trade %d: %w", id, err)
	}
	return &t, nil
}

// GetTodayTradeCount returns the number of trades opened today.
func GetTodayTradeCount(db *sql.DB) (int, error) {
	var count int
	err := db.QueryRow(`
		SELECT COUNT(*) FROM trades
		WHERE opened_at >= unixepoch('now', 'start of day')
	`).Scan(&count)
	return count, err
}

// GetTodayPnL returns the total PnL for trades opened or closed today.
func GetTodayPnL(db *sql.DB) (float64, error) {
	var pnl float64
	err := db.QueryRow(`
		SELECT COALESCE(SUM(pnl), 0) FROM trades
		WHERE opened_at >= unixepoch('now', 'start of day')
	`).Scan(&pnl)
	return pnl, err
}

// GetTotalPnL returns the sum of PnL across all closed trades.
func GetTotalPnL(db *sql.DB) (float64, error) {
	var pnl float64
	err := db.QueryRow(`SELECT COALESCE(SUM(pnl), 0) FROM trades`).Scan(&pnl)
	return pnl, err
}

// InsertOrder records a new order in the orders table.
func InsertOrder(db *sql.DB, order *config.Order) error {
	query := `
		INSERT OR REPLACE INTO orders (id, coin, direction, type, size, price, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := db.Exec(query,
		order.ID, order.Coin, order.Direction, order.Type,
		order.Size, order.Price, order.Status, order.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	return nil
}

// UpdateOrderStatus updates the status of an order.
func UpdateOrderStatus(db *sql.DB, orderID int64, status string) error {
	_, err := db.Exec(`UPDATE orders SET status = ? WHERE id = ?`, status, orderID)
	if err != nil {
		return fmt.Errorf("update order %d status: %w", orderID, err)
	}
	return nil
}

// GetOpenOrders returns all orders with status 'open'.
func GetOpenOrders(db *sql.DB) ([]config.Order, error) {
	rows, err := db.Query(`
		SELECT id, coin, direction, type, size, price, status, created_at
		FROM orders WHERE status = 'open' ORDER BY id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("query open orders: %w", err)
	}
	defer rows.Close()

	var orders []config.Order
	for rows.Next() {
		var o config.Order
		if err := rows.Scan(&o.ID, &o.Coin, &o.Direction, &o.Type,
			&o.Size, &o.Price, &o.Status, &o.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

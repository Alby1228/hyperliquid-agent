package db

import (
	"database/sql"
	"fmt"
)

// DecisionCycle represents one multi-agent decision cycle for a trading opportunity.
type DecisionCycle struct {
	CycleID            string  `json:"cycle_id"`
	Symbol             string  `json:"symbol"`
	Timestamp          int64   `json:"timestamp"`
	Trigger            string  `json:"trigger"`
	ConsensusMet       bool    `json:"consensus_met"`
	ConsensusDirection string  `json:"consensus_direction"`
	Vetoed             bool    `json:"vetoed"`
	WeightedScore      float64 `json:"weighted_score"`
	ChiefAction        string  `json:"chief_action"`
	ChiefSizeFraction  float64 `json:"chief_size_fraction"`
	ChiefRationale     string  `json:"chief_rationale"`
	OrderResult        string  `json:"order_result"`
	CreatedAt          int64   `json:"created_at"`
}

// AgentVoteRecord represents one specialist agent's vote within a decision cycle.
type AgentVoteRecord struct {
	ID           int64   `json:"id"`
	CycleID      string  `json:"cycle_id"`
	Agent        string  `json:"agent"`
	Direction    string  `json:"direction"`
	Confidence   float64 `json:"confidence"`
	SizeFraction float64 `json:"size_fraction"`
	Veto         bool    `json:"veto"`
	VetoReason   string  `json:"veto_reason"`
	Rationale    string  `json:"rationale"`
	VirtualPnl   float64 `json:"virtual_pnl"`
	EntryPrice   float64 `json:"entry_price"`
	ExitPrice    float64 `json:"exit_price"`
	CreatedAt    int64   `json:"created_at"`
}

// InsertDecisionCycle inserts a decision cycle record.
func InsertDecisionCycle(db *sql.DB, cycle *DecisionCycle) error {
	query := `
		INSERT INTO decision_cycles
			(cycle_id, symbol, timestamp, trigger, consensus_met, consensus_direction,
			 vetoed, weighted_score, chief_action, chief_size_fraction, chief_rationale,
			 order_result, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	consensusMet := boolToInt(cycle.ConsensusMet)
	vetoed := boolToInt(cycle.Vetoed)

	_, err := db.Exec(query,
		cycle.CycleID,
		cycle.Symbol,
		cycle.Timestamp,
		cycle.Trigger,
		consensusMet,
		cycle.ConsensusDirection,
		vetoed,
		cycle.WeightedScore,
		cycle.ChiefAction,
		cycle.ChiefSizeFraction,
		cycle.ChiefRationale,
		cycle.OrderResult,
		cycle.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert decision cycle %s: %w", cycle.CycleID, err)
	}
	return nil
}

// InsertAgentVote inserts one agent vote record.
// exit_price and virtual_pnl are intentionally left NULL at insert time —
// they are unknown until the next cycle backfills them via
// UpdatePreviousCycleExitPrices (the backfill matches on exit_price IS NULL).
func InsertAgentVote(db *sql.DB, vote *AgentVoteRecord) error {
	query := `
		INSERT INTO agent_votes
			(cycle_id, agent, direction, confidence, size_fraction, veto, veto_reason,
			 rationale, entry_price, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	veto := boolToInt(vote.Veto)

	result, err := db.Exec(query,
		vote.CycleID,
		vote.Agent,
		vote.Direction,
		vote.Confidence,
		vote.SizeFraction,
		veto,
		vote.VetoReason,
		vote.Rationale,
		vote.EntryPrice,
		vote.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert agent vote: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("get vote id: %w", err)
	}
	vote.ID = id
	return nil
}

// InsertAgentVotes batch-inserts multiple agent votes in a single transaction.
// Like InsertAgentVote, exit_price and virtual_pnl are left NULL for later backfill.
func InsertAgentVotes(db *sql.DB, votes []AgentVoteRecord) error {
	if len(votes) == 0 {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx for insert votes: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	query := `
		INSERT INTO agent_votes
			(cycle_id, agent, direction, confidence, size_fraction, veto, veto_reason,
			 rationale, entry_price, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	stmt, err := tx.Prepare(query)
	if err != nil {
		return fmt.Errorf("prepare insert votes: %w", err)
	}
	defer stmt.Close()

	for i := range votes {
		veto := boolToInt(votes[i].Veto)
		result, execErr := stmt.Exec(
			votes[i].CycleID,
			votes[i].Agent,
			votes[i].Direction,
			votes[i].Confidence,
			votes[i].SizeFraction,
			veto,
			votes[i].VetoReason,
			votes[i].Rationale,
			votes[i].EntryPrice,
			votes[i].CreatedAt,
		)
		if execErr != nil {
			err = fmt.Errorf("insert vote %d: %w", i, execErr)
			return err
		}
		id, execErr := result.LastInsertId()
		if execErr != nil {
			err = fmt.Errorf("get vote %d id: %w", i, execErr)
			return err
		}
		votes[i].ID = id
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit insert votes: %w", err)
	}
	return nil
}

// UpdateAgentVoteExitPrice backfills the exit price and virtual PnL for a single vote.
func UpdateAgentVoteExitPrice(db *sql.DB, voteID int64, exitPrice float64, virtualPnl float64) error {
	query := `UPDATE agent_votes SET exit_price = ?, virtual_pnl = ? WHERE id = ?`
	_, err := db.Exec(query, exitPrice, virtualPnl, voteID)
	if err != nil {
		return fmt.Errorf("update exit price for vote %d: %w", voteID, err)
	}
	return nil
}

// UpdatePreviousCycleExitPrices updates all agent_votes for the most recent cycle
// for a given symbol that still have a NULL exit_price.
func UpdatePreviousCycleExitPrices(db *sql.DB, symbol string, currentPrice float64) error {
	// Find the most recent cycle_id for this symbol.
	var cycleID string
	err := db.QueryRow(`
		SELECT cycle_id FROM decision_cycles
		WHERE symbol = ?
		ORDER BY timestamp DESC
		LIMIT 1
	`, symbol).Scan(&cycleID)
	if err == sql.ErrNoRows {
		return nil // No previous cycle for this symbol
	}
	if err != nil {
		return fmt.Errorf("find previous cycle for %s: %w", symbol, err)
	}

	// Update all votes in that cycle that have no exit_price.
	// Virtual PnL per plan §6: r = dir × (exit − entry) / entry, dir ∈ {+1, 0, −1}.
	// Deliberately NOT scaled by size_fraction — it measures the quality of the
	// agent's directional call itself, independent of its sizing suggestion.
	query := `
		UPDATE agent_votes
		SET exit_price = ?,
		    virtual_pnl = CASE
		        WHEN entry_price IS NOT NULL AND entry_price != 0 THEN
		            CASE
		                WHEN direction = 'long' THEN (? - entry_price) / entry_price
		                WHEN direction = 'short' THEN (entry_price - ?) / entry_price
		                ELSE 0
		            END
		        ELSE 0
		    END
		WHERE cycle_id = ? AND exit_price IS NULL
	`
	_, err = db.Exec(query, currentPrice, currentPrice, currentPrice, cycleID)
	if err != nil {
		return fmt.Errorf("update previous cycle exit prices: %w", err)
	}
	return nil
}

// GetDecisionCycle returns a single decision cycle by its cycle_id.
func GetDecisionCycle(db *sql.DB, cycleID string) (*DecisionCycle, error) {
	query := `
		SELECT cycle_id, symbol, timestamp, trigger, consensus_met,
			COALESCE(consensus_direction, ''), vetoed, COALESCE(weighted_score, 0),
			COALESCE(chief_action, ''), COALESCE(chief_size_fraction, 0),
			COALESCE(chief_rationale, ''), COALESCE(order_result, ''),
			created_at
		FROM decision_cycles
		WHERE cycle_id = ?`

	var c DecisionCycle
	var consensusMet, vetoed int
	err := db.QueryRow(query, cycleID).Scan(
		&c.CycleID, &c.Symbol, &c.Timestamp, &c.Trigger, &consensusMet,
		&c.ConsensusDirection, &vetoed, &c.WeightedScore,
		&c.ChiefAction, &c.ChiefSizeFraction,
		&c.ChiefRationale, &c.OrderResult,
		&c.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get decision cycle %s: %w", cycleID, err)
	}
	c.ConsensusMet = intToBool(consensusMet)
	c.Vetoed = intToBool(vetoed)
	return &c, nil
}

// QueryDecisionCycles returns paginated decision cycles, newest first.
func QueryDecisionCycles(db *sql.DB, limit, offset int) ([]DecisionCycle, error) {
	if limit <= 0 {
		limit = 50
	}

	query := `
		SELECT cycle_id, symbol, timestamp, trigger, consensus_met,
			COALESCE(consensus_direction, ''), vetoed, COALESCE(weighted_score, 0),
			COALESCE(chief_action, ''), COALESCE(chief_size_fraction, 0),
			COALESCE(chief_rationale, ''), COALESCE(order_result, ''),
			created_at
		FROM decision_cycles
		ORDER BY timestamp DESC
		LIMIT ? OFFSET ?`

	rows, err := db.Query(query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query decision cycles: %w", err)
	}
	defer rows.Close()

	var cycles []DecisionCycle
	for rows.Next() {
		var c DecisionCycle
		var consensusMet, vetoed int
		if err := rows.Scan(
			&c.CycleID, &c.Symbol, &c.Timestamp, &c.Trigger, &consensusMet,
			&c.ConsensusDirection, &vetoed, &c.WeightedScore,
			&c.ChiefAction, &c.ChiefSizeFraction,
			&c.ChiefRationale, &c.OrderResult,
			&c.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan decision cycle: %w", err)
		}
		c.ConsensusMet = intToBool(consensusMet)
		c.Vetoed = intToBool(vetoed)
		cycles = append(cycles, c)
	}
	return cycles, rows.Err()
}

// GetAgentVotesForCycle returns all agent votes for a given decision cycle.
func GetAgentVotesForCycle(db *sql.DB, cycleID string) ([]AgentVoteRecord, error) {
	query := `
		SELECT id, cycle_id, agent, direction, confidence, size_fraction,
			veto, COALESCE(veto_reason, ''), COALESCE(rationale, ''),
			COALESCE(virtual_pnl, 0), COALESCE(entry_price, 0),
			COALESCE(exit_price, 0), created_at
		FROM agent_votes
		WHERE cycle_id = ?
		ORDER BY id`

	rows, err := db.Query(query, cycleID)
	if err != nil {
		return nil, fmt.Errorf("query votes for cycle %s: %w", cycleID, err)
	}
	defer rows.Close()

	var votes []AgentVoteRecord
	for rows.Next() {
		var v AgentVoteRecord
		var veto int
		if err := rows.Scan(
			&v.ID, &v.CycleID, &v.Agent, &v.Direction, &v.Confidence,
			&v.SizeFraction, &veto, &v.VetoReason, &v.Rationale,
			&v.VirtualPnl, &v.EntryPrice, &v.ExitPrice, &v.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan agent vote: %w", err)
		}
		v.Veto = intToBool(veto)
		votes = append(votes, v)
	}
	return votes, rows.Err()
}

// GetVetoedCycles returns decision cycles where vetoed=1, newest first.
func GetVetoedCycles(db *sql.DB, limit int) ([]DecisionCycle, error) {
	if limit <= 0 {
		limit = 50
	}

	query := `
		SELECT cycle_id, symbol, timestamp, trigger, consensus_met,
			COALESCE(consensus_direction, ''), vetoed, COALESCE(weighted_score, 0),
			COALESCE(chief_action, ''), COALESCE(chief_size_fraction, 0),
			COALESCE(chief_rationale, ''), COALESCE(order_result, ''),
			created_at
		FROM decision_cycles
		WHERE vetoed = 1
		ORDER BY timestamp DESC
		LIMIT ?`

	rows, err := db.Query(query, limit)
	if err != nil {
		return nil, fmt.Errorf("query vetoed cycles: %w", err)
	}
	defer rows.Close()

	var cycles []DecisionCycle
	for rows.Next() {
		var c DecisionCycle
		var consensusMet, vetoed int
		if err := rows.Scan(
			&c.CycleID, &c.Symbol, &c.Timestamp, &c.Trigger, &consensusMet,
			&c.ConsensusDirection, &vetoed, &c.WeightedScore,
			&c.ChiefAction, &c.ChiefSizeFraction,
			&c.ChiefRationale, &c.OrderResult,
			&c.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan vetoed cycle: %w", err)
		}
		c.ConsensusMet = intToBool(consensusMet)
		c.Vetoed = intToBool(vetoed)
		cycles = append(cycles, c)
	}
	return cycles, rows.Err()
}

// GetRecentVotesByAgent returns the most recent votes for a given agent.
func GetRecentVotesByAgent(db *sql.DB, agent string, limit int) ([]AgentVoteRecord, error) {
	if limit <= 0 {
		limit = 50
	}

	query := `
		SELECT id, cycle_id, agent, direction, confidence, size_fraction,
			veto, COALESCE(veto_reason, ''), COALESCE(rationale, ''),
			COALESCE(virtual_pnl, 0), COALESCE(entry_price, 0),
			COALESCE(exit_price, 0), created_at
		FROM agent_votes
		WHERE agent = ?
		ORDER BY created_at DESC
		LIMIT ?`

	rows, err := db.Query(query, agent, limit)
	if err != nil {
		return nil, fmt.Errorf("query votes for agent %s: %w", agent, err)
	}
	defer rows.Close()

	var votes []AgentVoteRecord
	for rows.Next() {
		var v AgentVoteRecord
		var veto int
		if err := rows.Scan(
			&v.ID, &v.CycleID, &v.Agent, &v.Direction, &v.Confidence,
			&v.SizeFraction, &veto, &v.VetoReason, &v.Rationale,
			&v.VirtualPnl, &v.EntryPrice, &v.ExitPrice, &v.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan agent vote: %w", err)
		}
		v.Veto = intToBool(veto)
		votes = append(votes, v)
	}
	return votes, rows.Err()
}

// AgentVoteStats aggregates per-agent voting statistics for the dashboard.
type AgentVoteStats struct {
	Agent      string `json:"agent"`
	TotalVotes int    `json:"total_votes"`
	VetoCount  int    `json:"veto_count"`
}

// GetAgentVoteStats returns total vote and veto counts grouped by agent.
func GetAgentVoteStats(db *sql.DB) ([]AgentVoteStats, error) {
	rows, err := db.Query(`
		SELECT agent, COUNT(*), COALESCE(SUM(veto), 0)
		FROM agent_votes
		GROUP BY agent
		ORDER BY agent`)
	if err != nil {
		return nil, fmt.Errorf("query agent vote stats: %w", err)
	}
	defer rows.Close()

	var stats []AgentVoteStats
	for rows.Next() {
		var s AgentVoteStats
		if err := rows.Scan(&s.Agent, &s.TotalVotes, &s.VetoCount); err != nil {
			return nil, fmt.Errorf("scan agent vote stats: %w", err)
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}

// boolToInt converts a Go bool to a SQLite INTEGER (0 or 1).
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// intToBool converts a SQLite INTEGER to a Go bool.
func intToBool(i int) bool {
	return i != 0
}

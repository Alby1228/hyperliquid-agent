package db

import (
	"database/sql"
	"math"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// openTestDB returns an in-memory SQLite database with migrations applied.
// MaxOpenConns(1) is required: each pooled connection would otherwise get its
// own private :memory: database.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() })

	if err := RunMigrations(database); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	return database
}

func insertCycle(t *testing.T, database *sql.DB, cycleID, symbol string, ts int64) {
	t.Helper()
	err := InsertDecisionCycle(database, &DecisionCycle{
		CycleID:   cycleID,
		Symbol:    symbol,
		Timestamp: ts,
		Trigger:   "candle_close_1h",
		CreatedAt: ts,
	})
	if err != nil {
		t.Fatalf("insert cycle %s: %v", cycleID, err)
	}
}

// TestVoteInsertLeavesExitNull verifies that freshly inserted votes keep
// exit_price and virtual_pnl as NULL so the backfill can find them.
func TestVoteInsertLeavesExitNull(t *testing.T) {
	database := openTestDB(t)
	now := time.Now().Unix()
	insertCycle(t, database, "c1", "HYPE", now)

	vote := &AgentVoteRecord{
		CycleID: "c1", Agent: "tech", Direction: "long",
		Confidence: 0.7, SizeFraction: 0.5, EntryPrice: 100, CreatedAt: now,
	}
	if err := InsertAgentVote(database, vote); err != nil {
		t.Fatalf("insert vote: %v", err)
	}

	var exit, pnl sql.NullFloat64
	err := database.QueryRow(
		`SELECT exit_price, virtual_pnl FROM agent_votes WHERE id = ?`, vote.ID,
	).Scan(&exit, &pnl)
	if err != nil {
		t.Fatalf("query vote: %v", err)
	}
	if exit.Valid || pnl.Valid {
		t.Fatalf("expected NULL exit_price/virtual_pnl after insert, got exit=%v pnl=%v", exit, pnl)
	}
}

// TestBackfillPreviousCycle verifies the plan §6 formula r = dir × Δp/p
// (no size_fraction scaling) and that an already-backfilled cycle is not
// touched again.
func TestBackfillPreviousCycle(t *testing.T) {
	database := openTestDB(t)
	t1 := time.Now().Unix() - 3600
	insertCycle(t, database, "c1", "HYPE", t1)

	votes := []AgentVoteRecord{
		{CycleID: "c1", Agent: "tech", Direction: "long", Confidence: 0.7, SizeFraction: 0.5, EntryPrice: 100, CreatedAt: t1},
		{CycleID: "c1", Agent: "derivatives", Direction: "short", Confidence: 0.6, SizeFraction: 0.4, EntryPrice: 100, CreatedAt: t1},
		{CycleID: "c1", Agent: "sentiment", Direction: "flat", Confidence: 0.5, SizeFraction: 0, EntryPrice: 100, CreatedAt: t1},
	}
	if err := InsertAgentVotes(database, votes); err != nil {
		t.Fatalf("insert votes: %v", err)
	}

	// Next round starts: backfill previous (= most recent) cycle at price 110.
	if err := UpdatePreviousCycleExitPrices(database, "HYPE", 110); err != nil {
		t.Fatalf("backfill: %v", err)
	}

	got, err := GetAgentVotesForCycle(database, "c1")
	if err != nil {
		t.Fatalf("get votes: %v", err)
	}
	want := map[string]float64{"tech": 0.10, "derivatives": -0.10, "sentiment": 0}
	for _, v := range got {
		if v.ExitPrice != 110 {
			t.Errorf("%s: exit_price = %v, want 110", v.Agent, v.ExitPrice)
		}
		if math.Abs(v.VirtualPnl-want[v.Agent]) > 1e-9 {
			t.Errorf("%s: virtual_pnl = %v, want %v", v.Agent, v.VirtualPnl, want[v.Agent])
		}
	}

	// A later backfill at a different price must not rewrite c1 (exit already set).
	insertCycle(t, database, "c2", "HYPE", t1+3600)
	if err := UpdatePreviousCycleExitPrices(database, "HYPE", 120); err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	got, _ = GetAgentVotesForCycle(database, "c1")
	for _, v := range got {
		if v.ExitPrice != 110 {
			t.Errorf("%s: c1 exit_price changed to %v after second backfill", v.Agent, v.ExitPrice)
		}
	}
}

// TestCalculateWeeklySharpe verifies the plan §6 weight formula end to end:
// Sharpe = mean/std, sample gate (<10 non-flat → 0), all five agents present,
// W(i) = (max(S,0)+λ) / Σ(max(S,0)+λ).
func TestCalculateWeeklySharpe(t *testing.T) {
	database := openTestDB(t)

	const weekStart = "2026-07-13" // Monday UTC
	weekStartUnix := time.Date(2026, 7, 13, 0, 0, 0, 0, time.UTC).Unix()

	// Cold start: empty week → nil snapshots.
	snaps, err := CalculateWeeklySharpe(database, weekStart, 0.1)
	if err != nil {
		t.Fatalf("cold start: %v", err)
	}
	if snaps != nil {
		t.Fatalf("expected nil snapshots on empty week, got %d", len(snaps))
	}

	// Seed one cycle and backfilled votes with hand-picked pnls.
	insertCycle(t, database, "w1", "HYPE", weekStartUnix)
	addVote := func(agent, direction string, pnl float64, offset int64) {
		t.Helper()
		v := &AgentVoteRecord{
			CycleID: "w1", Agent: agent, Direction: direction,
			Confidence: 0.6, SizeFraction: 0.5, EntryPrice: 100,
			CreatedAt: weekStartUnix + offset,
		}
		if err := InsertAgentVote(database, v); err != nil {
			t.Fatalf("insert %s vote: %v", agent, err)
		}
		if err := UpdateAgentVoteExitPrice(database, v.ID, 100*(1+pnl), pnl); err != nil {
			t.Fatalf("backfill %s vote: %v", agent, err)
		}
	}

	// tech: 12 non-flat, pnls alternating +0.02/+0.01 → mean 0.015, std 0.005, Sharpe 3.
	for i := int64(0); i < 12; i++ {
		pnl := 0.02
		if i%2 == 1 {
			pnl = 0.01
		}
		addVote("tech", "long", pnl, i*3600)
	}
	// derivatives: 12 non-flat, mirrored negative → Sharpe −3 → clipped to 0 in weight.
	for i := int64(0); i < 12; i++ {
		pnl := -0.02
		if i%2 == 1 {
			pnl = -0.01
		}
		addVote("derivatives", "short", pnl, i*3600)
	}
	// sentiment: only 5 non-flat winners (Sharpe would be ≈4.3 ungated)
	// → below the 10-sample gate → Sharpe forced 0.
	for i := int64(0); i < 5; i++ {
		pnl := 0.05
		if i%2 == 1 {
			pnl = 0.03
		}
		addVote("sentiment", "long", pnl, i*3600)
	}
	// risk: all flat, pnl 0. onchain: no votes at all.
	for i := int64(0); i < 12; i++ {
		addVote("risk", "flat", 0, i*3600)
	}

	snaps, err = CalculateWeeklySharpe(database, weekStart, 0.1)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	if len(snaps) != 5 {
		t.Fatalf("expected snapshots for all 5 agents, got %d", len(snaps))
	}

	byAgent := make(map[string]WeightSnapshot)
	var weightTotal float64
	for _, s := range snaps {
		byAgent[s.Agent] = s
		weightTotal += s.Weight
	}

	// Sharpe values: tech 3, derivatives −3, everyone else 0.
	checks := []struct {
		agent  string
		sharpe float64
		weight float64
	}{
		{"tech", 3, 3.1 / 3.5},        // (3+0.1)/3.5
		{"derivatives", -3, 0.1 / 3.5}, // clipped to lambda floor
		{"sentiment", 0, 0.1 / 3.5},    // gated: 5 < 10 samples
		{"onchain", 0, 0.1 / 3.5},      // absent from week entirely
		{"risk", 0, 0.1 / 3.5},         // all flat
	}
	for _, c := range checks {
		s, ok := byAgent[c.agent]
		if !ok {
			t.Errorf("agent %s missing from snapshots", c.agent)
			continue
		}
		if math.Abs(s.SharpeRatio-c.sharpe) > 1e-9 {
			t.Errorf("%s: sharpe = %v, want %v", c.agent, s.SharpeRatio, c.sharpe)
		}
		if math.Abs(s.Weight-c.weight) > 1e-3 {
			t.Errorf("%s: weight = %v, want %.4f", c.agent, s.Weight, c.weight)
		}
	}
	if math.Abs(weightTotal-1) > 1e-2 {
		t.Errorf("weights sum to %v, want ≈1", weightTotal)
	}
	if byAgent["sentiment"].NonFlatCount != 5 {
		t.Errorf("sentiment non_flat_count = %d, want 5", byAgent["sentiment"].NonFlatCount)
	}

	// Snapshots must be persisted and retrievable.
	stored, err := GetWeightsByWeek(database, weekStart)
	if err != nil {
		t.Fatalf("get stored weights: %v", err)
	}
	if len(stored) != 5 {
		t.Errorf("weights_history rows = %d, want 5", len(stored))
	}
}

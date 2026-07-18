package db

import (
	"database/sql"
	"fmt"
	"math"
	"time"
)

// WeightSnapshot stores an agent's performance-derived weight for a given week.
type WeightSnapshot struct {
	ID           int64   `json:"id"`
	WeekStart    string  `json:"week_start"`
	Agent        string  `json:"agent"`
	SharpeRatio  float64 `json:"sharpe_ratio"`
	Weight       float64 `json:"weight"`
	NonFlatCount int     `json:"non_flat_count"`
	MeanReturn   float64 `json:"mean_return"`
	StdReturn    float64 `json:"std_return"`
	CreatedAt    int64   `json:"created_at"`
}

// InsertWeightSnapshot inserts or replaces a weekly weight snapshot.
func InsertWeightSnapshot(db *sql.DB, ws *WeightSnapshot) error {
	query := `
		INSERT OR REPLACE INTO weights_history
			(week_start, agent, sharpe_ratio, weight, non_flat_count,
			 mean_return, std_return, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := db.Exec(query,
		ws.WeekStart,
		ws.Agent,
		ws.SharpeRatio,
		ws.Weight,
		ws.NonFlatCount,
		ws.MeanReturn,
		ws.StdReturn,
		ws.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert weight snapshot for %s/%s: %w", ws.WeekStart, ws.Agent, err)
	}
	return nil
}

// GetLatestWeights returns the weight snapshots for the most recent week.
func GetLatestWeights(db *sql.DB) ([]WeightSnapshot, error) {
	query := `
		SELECT id, week_start, agent,
			COALESCE(sharpe_ratio, 0), COALESCE(weight, 0),
			COALESCE(non_flat_count, 0), COALESCE(mean_return, 0),
			COALESCE(std_return, 0), created_at
		FROM weights_history
		WHERE week_start = (
			SELECT MAX(week_start) FROM weights_history
		)
		ORDER BY agent`

	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("query latest weights: %w", err)
	}
	defer rows.Close()

	var snapshots []WeightSnapshot
	for rows.Next() {
		var ws WeightSnapshot
		if err := rows.Scan(
			&ws.ID, &ws.WeekStart, &ws.Agent,
			&ws.SharpeRatio, &ws.Weight,
			&ws.NonFlatCount, &ws.MeanReturn,
			&ws.StdReturn, &ws.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan weight snapshot: %w", err)
		}
		snapshots = append(snapshots, ws)
	}
	return snapshots, rows.Err()
}

// GetWeightsByWeek returns all weight snapshots for a specific week.
func GetWeightsByWeek(db *sql.DB, weekStart string) ([]WeightSnapshot, error) {
	query := `
		SELECT id, week_start, agent,
			COALESCE(sharpe_ratio, 0), COALESCE(weight, 0),
			COALESCE(non_flat_count, 0), COALESCE(mean_return, 0),
			COALESCE(std_return, 0), created_at
		FROM weights_history
		WHERE week_start = ?
		ORDER BY agent`

	rows, err := db.Query(query, weekStart)
	if err != nil {
		return nil, fmt.Errorf("query weights for week %s: %w", weekStart, err)
	}
	defer rows.Close()

	var snapshots []WeightSnapshot
	for rows.Next() {
		var ws WeightSnapshot
		if err := rows.Scan(
			&ws.ID, &ws.WeekStart, &ws.Agent,
			&ws.SharpeRatio, &ws.Weight,
			&ws.NonFlatCount, &ws.MeanReturn,
			&ws.StdReturn, &ws.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan weight snapshot: %w", err)
		}
		snapshots = append(snapshots, ws)
	}
	return snapshots, rows.Err()
}

// GetAllWeightsHistory returns all weight snapshots ordered by week and agent.
func GetAllWeightsHistory(db *sql.DB) ([]WeightSnapshot, error) {
	query := `
		SELECT id, week_start, agent,
			COALESCE(sharpe_ratio, 0), COALESCE(weight, 0),
			COALESCE(non_flat_count, 0), COALESCE(mean_return, 0),
			COALESCE(std_return, 0), created_at
		FROM weights_history
		ORDER BY week_start DESC, agent`

	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("query all weights history: %w", err)
	}
	defer rows.Close()

	var snapshots []WeightSnapshot
	for rows.Next() {
		var ws WeightSnapshot
		if err := rows.Scan(
			&ws.ID, &ws.WeekStart, &ws.Agent,
			&ws.SharpeRatio, &ws.Weight,
			&ws.NonFlatCount, &ws.MeanReturn,
			&ws.StdReturn, &ws.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan weight snapshot: %w", err)
		}
		snapshots = append(snapshots, ws)
	}
	return snapshots, rows.Err()
}

// VotingAgents is the canonical set of voting agents. Every weekly snapshot
// covers all five, even if an agent produced no backfilled votes that week
// (it then gets Sharpe 0 and only the lambda floor weight).
var VotingAgents = []string{"tech", "derivatives", "sentiment", "onchain", "risk"}

// minNonFlatSamples is the plan §6 sample gate: an agent with fewer than this
// many non-flat votes in the week has its Sharpe forced to 0 (lambda floor only),
// preventing "always watching" agents from farming an inflated Sharpe.
const minNonFlatSamples = 10

// CalculateWeeklySharpe computes each agent's weekly Sharpe ratio from
// agent_votes and derives normalized weights per plan §6:
//
//	Sharpe(i) = mean(r_week) / std(r_week)        // period-level, NOT annualized
//	W(i)      = (max(Sharpe(i),0) + λ) / Σ_j (max(Sharpe(j),0) + λ)
//
// The return series includes flat votes as r=0 (dir ∈ {+1,0,−1}). Only votes
// whose virtual_pnl has been backfilled are counted. weekStart is the Monday
// UTC date in "2006-01-02" format. Returns nil if the week has no data at all
// (cold start — callers fall back to equal weights). Snapshots are persisted
// to weights_history before returning.
func CalculateWeeklySharpe(db *sql.DB, weekStart string, lambda float64) ([]WeightSnapshot, error) {
	weekStartTime, err := time.Parse("2006-01-02", weekStart)
	if err != nil {
		return nil, fmt.Errorf("parse week start %s: %w", weekStart, err)
	}
	weekStartUnix := weekStartTime.Unix()
	weekEndUnix := weekStartTime.Add(7 * 24 * time.Hour).Unix()

	rows, err := db.Query(`
		SELECT agent, direction, virtual_pnl
		FROM agent_votes
		WHERE created_at >= ? AND created_at < ?
			AND virtual_pnl IS NOT NULL
	`, weekStartUnix, weekEndUnix)
	if err != nil {
		return nil, fmt.Errorf("query agent votes for week %s: %w", weekStart, err)
	}
	defer rows.Close()

	series := make(map[string][]float64)
	nonFlat := make(map[string]int)
	total := 0
	for rows.Next() {
		var agent, direction string
		var pnl float64
		if err := rows.Scan(&agent, &direction, &pnl); err != nil {
			return nil, fmt.Errorf("scan agent vote: %w", err)
		}
		series[agent] = append(series[agent], pnl)
		if direction != "flat" {
			nonFlat[agent]++
		}
		total++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agent votes rows: %w", err)
	}

	// Cold start: no backfilled votes this week — no snapshot, callers use equal weights.
	if total == 0 {
		return nil, nil
	}

	now := time.Now().Unix()
	snapshots := make([]WeightSnapshot, 0, len(VotingAgents))
	var weightSum float64

	for _, agent := range VotingAgents {
		pnls := series[agent]
		mean := meanOf(pnls)
		std := stdDev(pnls, mean)

		var sharpe float64
		if std > 0 {
			sharpe = mean / std
		}
		// Sample gate: too few non-flat calls → Sharpe forced to 0, lambda floor only.
		if nonFlat[agent] < minNonFlatSamples {
			sharpe = 0
		}

		snapshots = append(snapshots, WeightSnapshot{
			WeekStart:    weekStart,
			Agent:        agent,
			SharpeRatio:  sharpe,
			Weight:       0, // filled in below after normalization
			NonFlatCount: nonFlat[agent],
			MeanReturn:   mean,
			StdReturn:    std,
			CreatedAt:    now,
		})
		weightSum += math.Max(sharpe, 0) + lambda
	}

	for i := range snapshots {
		if weightSum > 0 {
			w := (math.Max(snapshots[i].SharpeRatio, 0) + lambda) / weightSum
			snapshots[i].Weight = math.Round(w*10000) / 10000
		} else {
			// Degenerate case (e.g. lambda=0 and no positive Sharpe): equal weights.
			snapshots[i].Weight = math.Round(10000.0/float64(len(snapshots))) / 10000
		}
	}

	for i := range snapshots {
		if err := InsertWeightSnapshot(db, &snapshots[i]); err != nil {
			return nil, fmt.Errorf("save weight snapshot for %s: %w", snapshots[i].Agent, err)
		}
	}

	return snapshots, nil
}

// meanOf computes the arithmetic mean of values (0 for an empty slice).
func meanOf(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// stdDev computes the population standard deviation of values given the mean.
func stdDev(values []float64, mean float64) float64 {
	if len(values) < 2 {
		return 0
	}
	var sumSq float64
	for _, v := range values {
		diff := v - mean
		sumSq += diff * diff
	}
	return math.Sqrt(sumSq / float64(len(values)))
}

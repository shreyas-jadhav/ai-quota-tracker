package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
	_ "modernc.org/sqlite"
)

// Store manages SQLite persistence for priorities, quota history, alerts, and daemon tokens.
type Store struct {
	db *sql.DB
}

// DefaultDataDir returns ~/.config/aiq (or XDG_CONFIG_HOME/aiq).
func DefaultDataDir() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		dir := filepath.Join(xdg, "aiq")
		return dir, os.MkdirAll(dir, 0o700)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".config", "aiq")
	return dir, os.MkdirAll(dir, 0o700)
}

// Open opens or initializes the SQLite database at dbPath.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS priority_rules (
		key TEXT PRIMARY KEY,
		display_name TEXT NOT NULL,
		rank INTEGER NOT NULL,
		patterns_json TEXT NOT NULL,
		benchmark_note TEXT NOT NULL DEFAULT '',
		built_in INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS quota_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		recorded_at INTEGER NOT NULL,
		agent_id TEXT NOT NULL,
		family_key TEXT NOT NULL,
		status TEXT NOT NULL,
		remaining_pct REAL
	);
	CREATE INDEX IF NOT EXISTS idx_quota_history_time ON quota_history(recorded_at);
	CREATE TABLE IF NOT EXISTS alerts (
		id TEXT PRIMARY KEY,
		created_at INTEGER NOT NULL,
		payload_json TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	// Safe column addition for older DBs created before benchmark_note existed.
	_, _ = s.db.Exec(`ALTER TABLE priority_rules ADD COLUMN benchmark_note TEXT NOT NULL DEFAULT ''`)

	var seedVer string
	_ = s.db.QueryRow(`SELECT value FROM settings WHERE key = 'priority_seed_version'`).Scan(&seedVer)

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM priority_rules`).Scan(&count); err != nil {
		return err
	}
	if count == 0 || seedVer != core.PrioritySeedVersion {
		if err := s.ResetBenchmarkPriorities(); err != nil {
			return err
		}
	}
	return nil
}

// ResetBenchmarkPriorities restores the priority list to current coding benchmark defaults.
func (s *Store) ResetBenchmarkPriorities() error {
	if err := s.SavePriorityRules(core.DefaultPriorityRules()); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO settings(key, value) VALUES ('priority_seed_version', ?)`, core.PrioritySeedVersion)
	return err
}

// GetPriorityRules returns all saved priority rules ordered by rank.
func (s *Store) GetPriorityRules() ([]core.PriorityRule, error) {
	rows, err := s.db.Query(`SELECT key, display_name, rank, patterns_json, benchmark_note, built_in FROM priority_rules`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []core.PriorityRule
	for rows.Next() {
		var r core.PriorityRule
		var patJSON string
		var builtIn int
		if err := rows.Scan(&r.Key, &r.DisplayName, &r.Rank, &patJSON, &r.BenchmarkNote, &builtIn); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(patJSON), &r.Patterns)
		r.BuiltIn = builtIn != 0
		rules = append(rules, r)
	}
	sortRules(rules)
	return rules, rows.Err()
}

// SavePriorityRules normalizes ranks 1..K (with 0 kept unprioritized) and saves all rules atomically.
func (s *Store) SavePriorityRules(rules []core.PriorityRule) error {
	normalizeRanks(rules)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM priority_rules`); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO priority_rules(key, display_name, rank, patterns_json, benchmark_note, built_in) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, r := range rules {
		b, _ := json.Marshal(r.Patterns)
		bi := 0
		if r.BuiltIn {
			bi = 1
		}
		if _, err := stmt.Exec(r.Key, r.DisplayName, r.Rank, string(b), r.BenchmarkNote, bi); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MovePriority shifts a model family's priority up (delta = -1, towards P1) or down (delta = +1).
func (s *Store) MovePriority(key, displayName string, delta int) ([]core.PriorityRule, error) {
	rules, err := s.GetPriorityRules()
	if err != nil {
		return nil, err
	}

	idx := -1
	maxRank := 0
	for i := range rules {
		if rules[i].Rank > maxRank {
			maxRank = rules[i].Rank
		}
		if rules[i].Key == key {
			idx = i
		}
	}

	if idx == -1 {
		rules = append(rules, core.PriorityRule{
			Key:         key,
			DisplayName: displayName,
			Rank:        0,
		})
		idx = len(rules) - 1
	}

	curRank := rules[idx].Rank
	if delta < 0 {
		if curRank == 0 {
			rules[idx].Rank = maxRank + 1
		} else if curRank > 1 {
			target := curRank - 1
			for i := range rules {
				if i != idx && rules[i].Rank == target {
					rules[i].Rank = curRank
				}
			}
			rules[idx].Rank = target
		}
	} else if delta > 0 {
		if curRank > 0 && curRank < maxRank {
			target := curRank + 1
			for i := range rules {
				if i != idx && rules[i].Rank == target {
					rules[i].Rank = curRank
				}
			}
			rules[idx].Rank = target
		} else if curRank == maxRank && maxRank > 0 {
			rules[idx].Rank = 0
		}
	}

	if err := s.SavePriorityRules(rules); err != nil {
		return nil, err
	}
	return s.GetPriorityRules()
}

// SetPriorityRank places a model family directly at targetRank (1..N, or 0 to unprioritize),
// shifting other ranked items cleanly around it.
func (s *Store) SetPriorityRank(key, displayName string, targetRank int) ([]core.PriorityRule, error) {
	if targetRank < 0 {
		targetRank = 0
	}
	rules, err := s.GetPriorityRules()
	if err != nil {
		return nil, err
	}

	var target core.PriorityRule
	found := false
	var ranked []core.PriorityRule
	var unranked []core.PriorityRule

	for _, r := range rules {
		if r.Key == key {
			target = r
			found = true
			continue
		}
		if r.Rank > 0 {
			ranked = append(ranked, r)
		} else {
			unranked = append(unranked, r)
		}
	}
	if !found {
		target = core.PriorityRule{
			Key:         key,
			DisplayName: displayName,
		}
	}

	if targetRank == 0 {
		target.Rank = 0
		unranked = append(unranked, target)
	} else {
		insertIdx := targetRank - 1
		if insertIdx > len(ranked) {
			insertIdx = len(ranked)
		}
		ranked = append(ranked[:insertIdx], append([]core.PriorityRule{target}, ranked[insertIdx:]...)...)
	}

	for i := range ranked {
		ranked[i].Rank = i + 1
	}
	all := append(ranked, unranked...)
	if err := s.SavePriorityRules(all); err != nil {
		return nil, err
	}
	return s.GetPriorityRules()
}

// RecordSnapshot persists per-family quota measurements and prunes records older than 7 days.
func (s *Store) RecordSnapshot(snap core.DashboardSnapshot) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`INSERT INTO quota_history(recorded_at, agent_id, family_key, status, remaining_pct) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	ts := snap.GeneratedAt.Unix()
	for _, g := range snap.PriorityModels {
		for _, p := range g.Providers {
			var pct any
			if p.RemainingPct != nil {
				pct = *p.RemainingPct
			}
			if _, err := stmt.Exec(ts, p.AgentID, g.Key, string(p.Status), pct); err != nil {
				return err
			}
		}
	}

	cutoff := time.Now().Add(-7 * 24 * time.Hour).Unix()
	_, _ = tx.Exec(`DELETE FROM quota_history WHERE recorded_at < ?`, cutoff)
	return tx.Commit()
}

// ComputeBurnRates calculates %/hr consumption over the last 2 hours for each (agentID:familyKey).
func (s *Store) ComputeBurnRates() (map[string]float64, error) {
	since := time.Now().Add(-2 * time.Hour).Unix()
	rows, err := s.db.Query(`
		SELECT agent_id, family_key, recorded_at, remaining_pct
		FROM quota_history
		WHERE recorded_at >= ? AND remaining_pct IS NOT NULL
		ORDER BY recorded_at ASC
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type sample struct {
		ts  int64
		pct float64
	}
	series := make(map[string][]sample)
	for rows.Next() {
		var agentID, familyKey string
		var ts int64
		var pct float64
		if err := rows.Scan(&agentID, &familyKey, &ts, &pct); err != nil {
			continue
		}
		k := agentID + ":" + familyKey
		series[k] = append(series[k], sample{ts: ts, pct: pct})
	}

	out := make(map[string]float64)
	for k, pts := range series {
		if len(pts) < 2 {
			continue
		}
		first, last := pts[0], pts[len(pts)-1]
		dtHours := float64(last.ts-first.ts) / 3600.0
		if dtHours < 0.05 {
			continue
		}
		drop := first.pct - last.pct
		if drop > 0 {
			out[k] = drop / dtHours
		}
	}
	return out, nil
}

// GetHistory returns historical measurements over the requested window.
func (s *Store) GetHistory(agentID string, hours int) ([]core.HistoryPoint, error) {
	if hours <= 0 {
		hours = 24
	}
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	query := `SELECT recorded_at, agent_id, family_key, status, remaining_pct FROM quota_history WHERE recorded_at >= ?`
	args := []any{since}
	if agentID != "" {
		query += ` AND agent_id = ?`
		args = append(args, agentID)
	}
	query += ` ORDER BY recorded_at ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pts []core.HistoryPoint
	for rows.Next() {
		var ts int64
		var hp core.HistoryPoint
		var status string
		var pct sql.NullFloat64
		if err := rows.Scan(&ts, &hp.AgentID, &hp.FamilyKey, &status, &pct); err != nil {
			return nil, err
		}
		hp.Timestamp = time.Unix(ts, 0)
		hp.Status = core.Status(status)
		if pct.Valid {
			v := pct.Float64
			hp.RemainingPct = &v
		}
		pts = append(pts, hp)
	}
	return pts, rows.Err()
}

// SaveAlerts inserts new alert events and keeps the 50 most recent.
func (s *Store) SaveAlerts(alerts []core.AlertEvent) error {
	if len(alerts) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, a := range alerts {
		b, _ := json.Marshal(a)
		if _, err := tx.Exec(`INSERT OR REPLACE INTO alerts(id, created_at, payload_json) VALUES (?, ?, ?)`,
			a.ID, a.Timestamp.Unix(), string(b)); err != nil {
			return err
		}
	}
	_, _ = tx.Exec(`DELETE FROM alerts WHERE id NOT IN (SELECT id FROM alerts ORDER BY created_at DESC LIMIT 50)`)
	return tx.Commit()
}

// GetRecentAlerts loads up to limit most recent alert events.
func (s *Store) GetRecentAlerts(limit int) ([]core.AlertEvent, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`SELECT payload_json FROM alerts ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []core.AlertEvent
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var a core.AlertEvent
		if json.Unmarshal([]byte(raw), &a) == nil {
			out = append(out, a)
		}
	}
	return out, rows.Err()
}

// GetOrCreateRemoteToken returns a persistent 256-bit bearer token for --remote / QR pairing.
func (s *Store) GetOrCreateRemoteToken() (string, error) {
	var tok string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'remote_token'`).Scan(&tok)
	if err == nil && tok != "" {
		return tok, nil
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok = hex.EncodeToString(buf)
	_, err = s.db.Exec(`INSERT OR REPLACE INTO settings(key, value) VALUES ('remote_token', ?)`, tok)
	return tok, err
}

func sortRules(rules []core.PriorityRule) {
	sort.SliceStable(rules, func(i, j int) bool {
		ri, rj := rules[i].Rank, rules[j].Rank
		if ri > 0 && rj > 0 && ri != rj {
			return ri < rj
		}
		if ri > 0 && rj == 0 {
			return true
		}
		if ri == 0 && rj > 0 {
			return false
		}
		return rules[i].DisplayName < rules[j].DisplayName
	})
}

func normalizeRanks(rules []core.PriorityRule) {
	sortRules(rules)
	next := 1
	for i := range rules {
		if rules[i].Rank > 0 {
			rules[i].Rank = next
			next++
		}
	}
}

// GetSetting returns a stored setting value ("" if unset).
func (s *Store) GetSetting(key string) string {
	var v string
	_ = s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v
}

// SetSetting stores a setting value.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO settings(key, value) VALUES (?, ?)`, key, value)
	return err
}

// SaveLastSnapshot persists the latest dashboard so quota-restored alerts survive daemon restarts.
func (s *Store) SaveLastSnapshot(snap core.DashboardSnapshot) error {
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	return s.SetSetting("last_snapshot", string(b))
}

// LoadLastSnapshot returns the snapshot persisted by the previous daemon run, if any.
func (s *Store) LoadLastSnapshot() *core.DashboardSnapshot {
	raw := s.GetSetting("last_snapshot")
	if raw == "" {
		return nil
	}
	var snap core.DashboardSnapshot
	if json.Unmarshal([]byte(raw), &snap) != nil {
		return nil
	}
	return &snap
}

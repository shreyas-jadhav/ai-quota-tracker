package store

import (
	"path/filepath"
	"testing"
)

func TestStoreBenchmarkSeedAndExactRankSet(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer st.Close()

	rules, err := st.GetPriorityRules()
	if err != nil || len(rules) < 6 {
		t.Fatalf("expected seeded benchmark rules, got %d (%v)", len(rules), err)
	}
	if rules[0].Key != "claude-opus" || rules[0].BenchmarkNote == "" {
		t.Fatalf("expected P1 claude-opus with benchmark note, got %+v", rules[0])
	}

	// Jump deepseek-coding directly to P1
	updated, err := st.SetPriorityRank("deepseek-coding", "DeepSeek V4 Coding", 1)
	if err != nil {
		t.Fatalf("SetPriorityRank failed: %v", err)
	}
	if updated[0].Key != "deepseek-coding" || updated[0].Rank != 1 {
		t.Fatalf("expected deepseek-coding at P1, got %+v", updated[0])
	}

	// Reset to benchmark defaults
	if err := st.ResetBenchmarkPriorities(); err != nil {
		t.Fatalf("ResetBenchmarkPriorities failed: %v", err)
	}
	resetRules, _ := st.GetPriorityRules()
	if resetRules[0].Key != "claude-opus" {
		t.Fatalf("expected claude-opus restored to P1 after benchmark reset, got %+v", resetRules[0])
	}
}

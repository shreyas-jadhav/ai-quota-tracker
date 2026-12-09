package core

import (
	"strings"
	"testing"
	"time"
)

func TestBenchmarkPriorityTipsAndEarlyReset(t *testing.T) {
	pct87 := 87.0
	pct0 := 0.0
	future := time.Now().Add(36 * time.Hour)

	agents := []AgentSnapshot{
		{
			AgentID:   "antigravity",
			AgentName: "Antigravity",
			Binary:    "agy",
			Installed: true,
			Status:    StatusAvailable,
			Models: []ModelQuota{
				{
					AgentID:      "antigravity",
					AgentName:    "Antigravity",
					Binary:       "agy",
					ModelID:      "gemini-4-neon-high",
					DisplayName:  "Gemini 4 Neon (High)",
					Status:       StatusAvailable,
					RemainingPct: &pct87,
				},
				{
					AgentID:      "antigravity",
					AgentName:    "Antigravity",
					Binary:       "agy",
					ModelID:      "claude-opus-5-5-high",
					DisplayName:  "Claude Opus 5.5 (High)",
					Status:       StatusExhausted,
					RemainingPct: &pct0,
					Windows:      []QuotaWindow{{Label: "Weekly", RemainingPct: &pct0, ResetsAt: &future}},
				},
			},
		},
		{
			AgentID:      "codex",
			AgentName:    "Codex CLI",
			Binary:       "codex",
			Installed:    true,
			Status:       StatusNotLoggedIn,
			LoginCommand: []string{"codex", "login"},
		},
	}

	bins := map[string]bool{"agy": true, "codex": true}
	prev := BuildDashboardSnapshot(agents, DefaultPriorityRules(), nil, nil, bins, 300)

	// P1 (Claude Opus) is EXHAUSTED and P2 (GPT/Codex) is NOT_LOGGED_IN, so Recommended falls through to P3 Gemini Neon!
	if prev.Recommended == nil || prev.Recommended.FamilyKey != "gemini-neon" {
		t.Fatalf("expected P3 Gemini Neon recommended when P1/P2 unavailable, got %+v", prev.Recommended)
	}

	// Verify Tips include LOGIN NEEDED for codex AND FREE · NO LOGIN for opencode/kilo
	foundLogin := false
	foundFreeNoLogin := false
	for _, tip := range prev.Tips {
		if tip.Action == TipActionLogin && tip.ToolID == "codex" {
			foundLogin = true
		}
		if tip.Action == TipActionFreeNoLogin && tip.NoLoginFree && strings.Contains(tip.Command, "install") {
			foundFreeNoLogin = true
		}
	}
	if !foundLogin || !foundFreeNoLogin {
		t.Fatalf("expected both login and free-no-login tips, got %+v", prev.Tips)
	}

	// Simulate surprise early reset of P1 Claude Opus
	pct100 := 100.0
	agents[0].Models[1].Status = StatusAvailable
	agents[0].Models[1].RemainingPct = &pct100
	curr := BuildDashboardSnapshot(agents, DefaultPriorityRules(), nil, nil, bins, 300)

	if curr.Recommended == nil || curr.Recommended.FamilyKey != "claude-opus" {
		t.Fatalf("expected P1 Claude Opus recommended once restored, got %+v", curr.Recommended)
	}

	alerts := DetectResetAlerts(&prev, &curr)
	if len(alerts) != 1 || !alerts[0].EarlyReset || alerts[0].FamilyKey != "claude-opus" {
		t.Fatalf("expected early-reset alert for claude-opus, got %+v", alerts)
	}
}

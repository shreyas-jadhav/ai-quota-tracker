package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

func TestTUIViewPriorityEditorAndTipsTab(t *testing.T) {
	pct := 100.0
	snap := core.DashboardSnapshot{
		GeneratedAt:         time.Now(),
		PollIntervalSec:     300,
		RecommendedPriority: 1,
		Recommended: &core.ModelQuota{
			AgentID:      "antigravity",
			AgentName:    "Antigravity",
			FamilyName:   "Claude Opus / Fable",
			DisplayName:  "Claude Opus 5.5 (High)",
			Status:       core.StatusAvailable,
			RemainingPct: &pct,
		},
		PriorityModels: []core.PriorityModelGroup{
			{
				Key:           "claude-opus",
				DisplayName:   "Claude Opus / Fable",
				BenchmarkNote: "#1 SWE-bench Pro",
				Priority:      1,
				Status:        core.StatusAvailable,
				Providers: []core.ModelQuota{
					{
						AgentID:       "antigravity",
						AgentName:     "Antigravity",
						ModelID:       "claude-opus-5-5-high",
						DisplayName:   "Claude Opus 5.5 (High)",
						Status:        core.StatusAvailable,
						RemainingPct:  &pct,
						LaunchCommand: []string{"agy", "--model", "claude-opus-5-5-high"},
					},
				},
			},
		},
		Tips: []core.Tip{
			{
				ID:            "install-kilo",
				Action:        core.TipActionFreeNoLogin,
				ToolID:        "kilo",
				ToolName:      "Kilo Code CLI",
				Badge:         "FREE · NO LOGIN",
				Headline:      "Download Kilo Code CLI for FREE usage (no login)",
				Detail:        "Auto-Free gateway",
				Command:       "npm install -g @kilocode/cli",
				UnlocksModels: []string{"DeepSeek V4", "Qwen Coder"},
				NoLoginFree:   true,
			},
		},
	}

	m := Model{width: 120, height: 34}
	m.applySnapshot(snap)

	out1 := m.View()
	for _, want := range []string{"[e] Edit Priority", "TIPS - GET MORE FREE", "FREE · NO LOGIN", "npm install -g @kilocode/cli"} {
		if !strings.Contains(out1, want) {
			t.Fatalf("expected main view to contain %q\nGot:\n%s", want, out1)
		}
	}

	// Toggle Priority Edit Mode with 'e'
	updatedE, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	me := updatedE.(Model)
	if !me.editPriority || !strings.Contains(me.View(), "EDIT PRIORITY") {
		t.Fatalf("expected Priority Edit Mode banner, got:\n%s", me.View())
	}

	// Exit edit mode with Esc, then open Tips tab with 't'
	updatedEsc, _ := me.Update(tea.KeyMsg{Type: tea.KeyEsc})
	updatedT, _ := updatedEsc.(Model).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	mt := updatedT.(Model)
	outTips := mt.View()
	for _, want := range []string{"TIPS: FREE & TOP CODING TOOLS", "NO LOGIN REQUIRED", "npm install -g @kilocode/cli"} {
		if !strings.Contains(outTips, want) {
			t.Fatalf("expected Tips tab to contain %q\nGot:\n%s", want, outTips)
		}
	}
}

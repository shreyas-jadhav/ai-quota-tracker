package adapters

import (
	"testing"
	"time"
)

func TestParseAntigravityUsageOutput(t *testing.T) {
	sample := `
Models & Quota
Account:
dev@example.com
(Google AI Pro)
GEMINI MODELS
Models within this group: Gemini 4 Neon, Gemini 4 Carbon, Gemini 4 Hydrogen
Weekly Limit Remaining
[ █████████████ ░░░░░░░ ]
25.78%
Refreshes in 3d 10h 32m
Five Hour Limit Remaining
[ ████████████████████ ]
87.04%
Refreshes in 4h 23m
CLAUDE AND GPT MODELS
Models within this group: Claude Opus 5.5, Claude Sonnet 5.5
Weekly Limit Remaining
[ ████████████████████ ]
100.00%
Refreshes in 6d 1h
`
	acc, pools := parseAntigravityUsageOutput(sample, time.Now())
	if acc != "dev@example.com (Google AI Pro)" {
		t.Fatalf("unexpected account: %q", acc)
	}
	if len(pools) != 2 {
		t.Fatalf("expected 2 quota pools, got %d", len(pools))
	}
	if pools[0].minPct == nil || *pools[0].minPct != 25.78 {
		t.Fatalf("expected GEMINI pool minPct 25.78, got %v", pools[0].minPct)
	}
	if pools[1].minPct == nil || *pools[1].minPct != 100.0 {
		t.Fatalf("expected CLAUDE pool minPct 100.0, got %v", pools[1].minPct)
	}
}

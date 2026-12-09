package adapters

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

// AntigravityAdapter extracts live model lists and pool quotas directly from `agy`.
type AntigravityAdapter struct{}

func NewAntigravityAdapter() *AntigravityAdapter { return &AntigravityAdapter{} }

func (a *AntigravityAdapter) ID() string     { return "antigravity" }
func (a *AntigravityAdapter) Name() string   { return "Antigravity" }
func (a *AntigravityAdapter) Binary() string { return "agy" }

type agyPoolQuota struct {
	groupTitle   string
	memberModels string
	windows      []core.QuotaWindow
	minPct       *float64
}

func (a *AntigravityAdapter) FetchLive(ctx context.Context) core.AgentSnapshot {
	now := time.Now()
	bin := FindBinary("agy")
	snap := core.AgentSnapshot{
		AgentID:       a.ID(),
		AgentName:     a.Name(),
		Binary:        a.Binary(),
		BinaryPath:    bin,
		Installed:     bin != "",
		Status:        core.StatusNotLoggedIn,
		LaunchCommand: []string{"agy"},
		LoginCommand:  []string{"agy"},
		CheckedAt:     now,
	}
	if bin == "" {
		return snap
	}

	// Step 1: Query `agy models` (fast live authenticated RPC).
	mCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(mCtx, bin, "models").CombinedOutput()
	outText := string(out)
	lowerOut := strings.ToLower(outText)
	if err != nil || strings.Contains(lowerOut, "not logged in") || strings.Contains(lowerOut, "authenticate") || strings.Contains(lowerOut, "sign in") {
		snap.Status = core.StatusNotLoggedIn
		snap.Source = "cli_rpc"
		if err != nil && len(strings.TrimSpace(outText)) > 0 {
			snap.Error = strings.TrimSpace(outText)
		}
		return snap
	}

	type rawModel struct {
		id   string
		name string
	}
	var models []rawModel
	sc := bufio.NewScanner(strings.NewReader(outText))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "Fetching ") {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) == 2 {
			models = append(models, rawModel{id: strings.TrimSpace(parts[0]), name: strings.TrimSpace(parts[1])})
		}
	}
	if len(models) == 0 {
		snap.Status = core.StatusNotLoggedIn
		snap.Source = "cli_rpc"
		return snap
	}

	// Step 2: Query live pool percentages via documented `/usage` command in hidden tall PTY.
	pCtx, pCancel := context.WithTimeout(ctx, 14*time.Second)
	defer pCancel()
	ptyOut, _ := RunPTYSlashCommand(pCtx, bin, nil, "for shortcuts", "/usage", "Limit Remaining", 2400*time.Millisecond)
	account, pools := parseAntigravityUsageOutput(ptyOut, now)

	snap.Account = account
	snap.Source = "pty_cli"

	anyAvail := false
	for _, rm := range models {
		pool := matchAntigravityPool(rm.id, rm.name, pools)
		var remPct *float64
		var windows []core.QuotaWindow
		st := core.StatusAvailable

		if pool != nil {
			windows = pool.windows
			remPct = pool.minPct
			if remPct != nil && *remPct <= 0.01 {
				st = core.StatusExhausted
			}
		}
		if st == core.StatusAvailable {
			anyAvail = true
		}

		snap.Models = append(snap.Models, core.ModelQuota{
			AgentID:       a.ID(),
			AgentName:     a.Name(),
			Binary:        a.Binary(),
			ModelID:       rm.id,
			DisplayName:   rm.name,
			Status:        st,
			RemainingPct:  remPct,
			Windows:       windows,
			Source:        snap.Source,
			LaunchCommand: []string{"agy", "--model", rm.id},
			LoginCommand:  []string{"agy"},
		})
	}

	if len(pools) > 0 {
		snap.Windows = pools[0].windows
	}
	if anyAvail {
		snap.Status = core.StatusAvailable
	} else {
		snap.Status = core.StatusExhausted
	}
	return snap
}

func (a *AntigravityAdapter) ProbeModel(_ context.Context, modelID string) (core.Status, string, error) {
	return core.StatusAvailable, fmt.Sprintf("%s uses live pool quota via agy /usage", modelID), nil
}

var pctLineRe = regexp.MustCompile(`(\d+(?:\.\d+)?)%`)
var emailRe = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)

func parseAntigravityUsageOutput(text string, now time.Time) (string, []agyPoolQuota) {
	idx := strings.LastIndex(text, "Models & Quota")
	if idx != -1 {
		text = text[idx:]
	}

	lines := strings.Split(text, "\n")
	var clean []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			clean = append(clean, t)
		}
	}

	var account, plan string
	for _, l := range clean {
		if account == "" {
			if m := emailRe.FindString(l); m != "" {
				account = m
			}
		}
		if plan == "" && strings.HasPrefix(l, "(") && strings.HasSuffix(l, ")") && strings.Contains(strings.ToLower(l), "google") {
			plan = l
		}
	}
	if account != "" && plan != "" {
		account = account + " " + plan
	}

	var pools []agyPoolQuota
	var cur *agyPoolQuota
	var pendingWindowLabel string
	var lastWindow *core.QuotaWindow

	flushPool := func() {
		if cur != nil && len(cur.windows) > 0 {
			minV := math.MaxFloat64
			hasPct := false
			for _, w := range cur.windows {
				if w.RemainingPct != nil {
					hasPct = true
					if *w.RemainingPct < minV {
						minV = *w.RemainingPct
					}
				}
			}
			if hasPct {
				cur.minPct = &minV
			}
			pools = append(pools, *cur)
		}
		cur = nil
		pendingWindowLabel = ""
		lastWindow = nil
	}

	for _, l := range clean {
		upper := strings.ToUpper(l)
		if strings.HasSuffix(upper, "MODELS") && (strings.Contains(upper, "GEMINI") || strings.Contains(upper, "CLAUDE") || strings.Contains(upper, "GPT") || strings.Contains(upper, "OTHER")) {
			flushPool()
			cur = &agyPoolQuota{groupTitle: upper}
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(l, "Models within this group:") {
			cur.memberModels = strings.ToLower(strings.TrimPrefix(l, "Models within this group:"))
			continue
		}
		if strings.Contains(l, "Five Hour Limit Remaining") {
			pendingWindowLabel = "5h Rolling"
			continue
		}
		if strings.Contains(l, "Weekly Limit Remaining") {
			pendingWindowLabel = "Weekly"
			continue
		}
		if pendingWindowLabel != "" {
			if m := pctLineRe.FindStringSubmatch(l); len(m) == 2 {
				if val, err := strconv.ParseFloat(m[1], 64); err == nil {
					cur.windows = append(cur.windows, core.QuotaWindow{
						Label:        pendingWindowLabel,
						RemainingPct: &val,
					})
					lastWindow = &cur.windows[len(cur.windows)-1]
					pendingWindowLabel = ""
					continue
				}
			}
		}
		if lastWindow != nil && strings.HasPrefix(l, "Refreshes in ") {
			durText := strings.TrimSpace(strings.TrimPrefix(l, "Refreshes in "))
			lastWindow.ResetsInText = durText
			lastWindow.ResetsAt = ParseHumanDuration(durText, now)
			lastWindow = nil
		}
	}
	flushPool()

	return account, pools
}

func matchAntigravityPool(modelID, displayName string, pools []agyPoolQuota) *agyPoolQuota {
	if len(pools) == 0 {
		return nil
	}
	hay := strings.ToLower(modelID + " " + displayName)
	isClaudeOrGPT := strings.Contains(hay, "claude") || strings.Contains(hay, "opus") || strings.Contains(hay, "sonnet") || strings.Contains(hay, "gpt")
	for i := range pools {
		title := pools[i].groupTitle
		if isClaudeOrGPT && (strings.Contains(title, "CLAUDE") || strings.Contains(title, "GPT")) {
			return &pools[i]
		}
		if !isClaudeOrGPT && strings.Contains(title, "GEMINI") {
			return &pools[i]
		}
	}
	return &pools[0]
}

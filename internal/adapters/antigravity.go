package adapters

import (
	"bufio"
	"context"
	"encoding/json"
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

	// Step 2: Query live pool quotas via the documented `agy usage --json` command,
	// falling back to the interactive `/usage` slash command in a hidden PTY for older agy builds.
	account := ""
	source := "cli_usage"
	uCtx, uCancel := context.WithTimeout(ctx, 12*time.Second)
	defer uCancel()
	var pools []agyPoolQuota
	if uOut, uErr := exec.CommandContext(uCtx, bin, "usage", "--json").Output(); uErr == nil {
		pools = parseAntigravityUsageJSON(uOut, now)
	}
	if len(pools) == 0 {
		pCtx, pCancel := context.WithTimeout(ctx, 14*time.Second)
		defer pCancel()
		ptyOut, _ := RunPTYSlashCommand(pCtx, bin, nil, "for shortcuts", "/usage", "Limit Remaining", 2400*time.Millisecond)
		account, pools = parseAntigravityUsageOutput(ptyOut, now)
		source = "pty_cli"
	}
	for i := range pools {
		pools[i].windows = core.SortWindows(pools[i].windows)
	}

	if account != "" {
		snap.Account = account
	}
	snap.Source = source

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

		var probedAt *time.Time
		var probeNote string
		if cached, ok := GetCachedPing(a.ID(), rm.id); ok {
			t := cached.TestedAt
			probedAt = &t
			probeNote = cached.Note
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
			LastProbedAt:  probedAt,
			ProbeNote:     probeNote,
			LaunchCommand: []string{"agy", "--model", rm.id},
			LoginCommand:  []string{"agy"},
		})
	}

	if len(pools) > 0 {
		// Agent-level summary shows the pool with the most quota usable right now.
		best := 0
		for i := range pools {
			if pools[i].minPct != nil && (pools[best].minPct == nil || *pools[i].minPct > *pools[best].minPct) {
				best = i
			}
		}
		snap.Windows = pools[best].windows
	}
	if anyAvail {
		snap.Status = core.StatusAvailable
	} else {
		snap.Status = core.StatusExhausted
	}
	return snap
}

func (a *AntigravityAdapter) ProbeModel(ctx context.Context, modelID string) (core.Status, string, error) {
	bin := FindBinary("agy")
	res, err := runShortCLIPing(ctx, a.ID(), modelID, bin, defaultPingCacheTTL, func(_ string) []string {
		args := []string{
			"--print",
			"--print-timeout", "15s",
			"--effort", "low",
			"--disable-slash-commands",
		}
		if modelID != "" {
			args = append(args, "--model", modelID)
		}
		args = append(args, "Reply only: OK")
		return args
	})
	if err != nil {
		return core.StatusExhausted, err.Error(), err
	}
	return res.Status, res.Note, nil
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
			pendingWindowLabel = "5-hour"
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

type agyUsageJSON struct {
	Command struct {
		Data struct {
			Groups []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Buckets     []struct {
					ID                string   `json:"id"`
					Name              string   `json:"name"`
					Window            string   `json:"window"`
					RemainingFraction *float64 `json:"remaining_fraction"`
					ResetTime         string   `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

// parseAntigravityUsageJSON parses `agy usage --json` into per-group quota pools.
func parseAntigravityUsageJSON(raw []byte, now time.Time) []agyPoolQuota {
	// agy may print status lines before the JSON object.
	if i := strings.IndexByte(string(raw), '{'); i > 0 {
		raw = raw[i:]
	}
	var payload agyUsageJSON
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	var pools []agyPoolQuota
	for _, g := range payload.Command.Data.Groups {
		pool := agyPoolQuota{
			groupTitle:   strings.ToUpper(g.Name),
			memberModels: strings.ToLower(strings.TrimPrefix(g.Description, "Models within this group:")),
		}
		for _, b := range g.Buckets {
			if b.RemainingFraction == nil {
				continue
			}
			pct := math.Round(math.Max(0, math.Min(1, *b.RemainingFraction))*10000) / 100
			w := core.QuotaWindow{RemainingPct: &pct}
			switch strings.ToLower(b.Window) {
			case "5h":
				w.Label, w.WindowSec = "5-hour", core.WindowSec5h
			case "weekly":
				w.Label, w.WindowSec = "Weekly", core.WindowSecWeekly
			case "daily":
				w.Label, w.WindowSec = "Daily", core.WindowSecDaily
			default:
				w.Label = strings.TrimSuffix(b.Name, " Remaining")
			}
			if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil {
				w.ResetsAt = &t
				w.ResetsInText = FormatDurationShort(t, now)
			}
			pool.windows = append(pool.windows, w)
		}
		if len(pool.windows) == 0 {
			continue
		}
		pool.windows = core.SortWindows(pool.windows)
		pool.minPct = core.UsableNowPct(pool.windows)
		pools = append(pools, pool)
	}
	return pools
}

func matchAntigravityPool(modelID, displayName string, pools []agyPoolQuota) *agyPoolQuota {
	if len(pools) == 0 {
		return nil
	}
	hay := strings.ToLower(modelID + " " + displayName)
	// Prefer the explicit "Models within this group" membership list.
	base := strings.ToLower(displayName)
	if i := strings.Index(base, " ("); i > 0 {
		base = base[:i]
	}
	for i := range pools {
		if base != "" && pools[i].memberModels != "" && strings.Contains(pools[i].memberModels, base) {
			return &pools[i]
		}
	}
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

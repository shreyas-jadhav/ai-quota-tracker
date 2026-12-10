package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

const claudeOAuthUsageURL = "https://api.anthropic.com/api/oauth/usage"

// ClaudeAdapter extracts live 5-hour and 7-day usage directly from Claude Code's OAuth API,
// falling back to hidden PTY `/usage` execution.
type ClaudeAdapter struct {
	client *http.Client
}

func NewClaudeAdapter() *ClaudeAdapter {
	return &ClaudeAdapter{
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *ClaudeAdapter) ID() string     { return "claude" }
func (c *ClaudeAdapter) Name() string   { return "Claude Code" }
func (c *ClaudeAdapter) Binary() string { return "claude" }

type claudeUsageBucket struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    string   `json:"resets_at"`
}

type claudeUsageResp struct {
	FiveHour       *claudeUsageBucket `json:"five_hour"`
	SevenDay       *claudeUsageBucket `json:"seven_day"`
	SevenDayOpus   *claudeUsageBucket `json:"seven_day_opus"`
	SevenDaySonnet *claudeUsageBucket `json:"seven_day_sonnet"`
}

func (c *ClaudeAdapter) FetchLive(ctx context.Context) core.AgentSnapshot {
	now := time.Now()
	bin := FindBinary("claude")
	snap := core.AgentSnapshot{
		AgentID:       c.ID(),
		AgentName:     c.Name(),
		Binary:        c.Binary(),
		BinaryPath:    bin,
		Installed:     bin != "",
		Status:        core.StatusNotLoggedIn,
		LaunchCommand: []string{"claude"},
		LoginCommand:  []string{"claude", "auth", "login"},
		CheckedAt:     now,
	}
	if bin == "" {
		return snap
	}

	token, subType := readClaudeOAuthToken()
	if token != "" {
		if subType != "" {
			snap.Account = "Claude (" + subType + ")"
		}
		if err := c.populateFromHTTP(ctx, token, &snap, now); err == nil {
			return snap
		}
	}

	// Fallback: Hidden PTY `/usage` inside `claude`.
	pCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	ptyText, err := RunPTYSlashCommand(pCtx, bin, nil, "", "/usage", "%", 1800*time.Millisecond)
	if err == nil && parseClaudePTYUsage(ptyText, &snap, now) {
		return snap
	}

	snap.Status = core.StatusNotLoggedIn
	return snap
}

func (c *ClaudeAdapter) populateFromHTTP(ctx context.Context, token string, snap *core.AgentSnapshot, now time.Time) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeOAuthUsageURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		snap.Status = core.StatusNotLoggedIn
		snap.Source = "http_api"
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("claude oauth usage HTTP %d", resp.StatusCode)
	}

	var payload claudeUsageResp
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return err
	}

	toWin := func(label string, sec int64, b *claudeUsageBucket) *core.QuotaWindow {
		if b == nil || b.Utilization == nil {
			return nil
		}
		rem := math.Max(0, 100.0-*b.Utilization)
		w := &core.QuotaWindow{
			Label:        label,
			WindowSec:    sec,
			RemainingPct: &rem,
		}
		if b.ResetsAt != "" {
			if t, err := time.Parse(time.RFC3339, b.ResetsAt); err == nil {
				w.ResetsAt = &t
				w.ResetsInText = FormatDurationShort(t, now)
			}
		}
		return w
	}

	w5h := toWin("5-hour", core.WindowSec5h, payload.FiveHour)
	w7d := toWin("Weekly", core.WindowSecWeekly, payload.SevenDay)
	w7dOpus := toWin("Weekly Opus", core.WindowSecWeekly, payload.SevenDayOpus)
	w7dSonnet := toWin("Weekly Sonnet", core.WindowSecWeekly, payload.SevenDaySonnet)

	var baseWindows []core.QuotaWindow
	if w5h != nil {
		baseWindows = append(baseWindows, *w5h)
	}
	if w7d != nil {
		baseWindows = append(baseWindows, *w7d)
	}
	snap.Windows = baseWindows
	snap.Source = "http_api"

	buildModel := func(id, name string, extra *core.QuotaWindow) core.ModelQuota {
		wins := append([]core.QuotaWindow{}, baseWindows...)
		if extra != nil {
			wins = append(wins, *extra)
		}
		minRem := 100.0
		hasPct := false
		for _, w := range wins {
			if w.RemainingPct != nil {
				hasPct = true
				if *w.RemainingPct < minRem {
					minRem = *w.RemainingPct
				}
			}
		}
		var pctPtr *float64
		st := core.StatusAvailable
		if hasPct {
			pctPtr = &minRem
			if minRem <= 0.01 {
				st = core.StatusExhausted
			}
		}
		var probedAt *time.Time
		var probeNote string
		if cached, ok := GetCachedPing(c.ID(), id); ok {
			t := cached.TestedAt
			probedAt = &t
			probeNote = cached.Note
		}
		return core.ModelQuota{
			AgentID:       c.ID(),
			AgentName:     c.Name(),
			Binary:        c.Binary(),
			ModelID:       id,
			DisplayName:   name,
			Status:        st,
			RemainingPct:  pctPtr,
			Windows:       wins,
			Source:        "http_api",
			LastProbedAt:  probedAt,
			ProbeNote:     probeNote,
			LaunchCommand: []string{"claude", "--model", id},
			LoginCommand:  []string{"claude", "auth", "login"},
		}
	}

	opus := buildModel("opus", "Claude Opus", w7dOpus)
	sonnet := buildModel("sonnet", "Claude Sonnet", w7dSonnet)
	snap.Models = []core.ModelQuota{opus, sonnet}

	if opus.Status == core.StatusAvailable || sonnet.Status == core.StatusAvailable {
		snap.Status = core.StatusAvailable
	} else {
		snap.Status = core.StatusExhausted
	}
	return nil
}

func (c *ClaudeAdapter) ProbeModel(ctx context.Context, modelID string) (core.Status, string, error) {
	bin := FindBinary("claude")
	res, err := runShortCLIPing(ctx, c.ID(), modelID, bin, defaultPingCacheTTL, func(_ string) []string {
		args := []string{"--bare", "-p"}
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

var claudeUsedRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)%\s*used`)
var claudeLeftRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)%\s*(?:left|remaining)`)

func parseClaudePTYUsage(text string, snap *core.AgentSnapshot, now time.Time) bool {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "not logged in") || strings.Contains(lower, "login") && !strings.Contains(lower, "%") {
		snap.Status = core.StatusNotLoggedIn
		return true
	}

	var remPct *float64
	if m := claudeUsedRe.FindStringSubmatch(text); len(m) == 2 {
		if used, err := strconv.ParseFloat(m[1], 64); err == nil {
			r := math.Max(0, 100.0-used)
			remPct = &r
		}
	} else if m := claudeLeftRe.FindStringSubmatch(text); len(m) == 2 {
		if left, err := strconv.ParseFloat(m[1], 64); err == nil {
			remPct = &left
		}
	}
	if remPct == nil {
		return false
	}

	st := core.StatusAvailable
	if *remPct <= 0.01 {
		st = core.StatusExhausted
	}
	wins := []core.QuotaWindow{{Label: "5-hour", WindowSec: core.WindowSec5h, RemainingPct: remPct}}
	snap.Source = "pty_cli"
	snap.Status = st
	snap.Windows = wins
	snap.CheckedAt = now
	snap.Models = []core.ModelQuota{
		{
			AgentID:       "claude",
			AgentName:     "Claude Code",
			Binary:        "claude",
			ModelID:       "opus",
			DisplayName:   "Claude Opus",
			Status:        st,
			RemainingPct:  remPct,
			Windows:       wins,
			Source:        "pty_cli",
			LaunchCommand: []string{"claude", "--model", "opus"},
			LoginCommand:  []string{"claude", "auth", "login"},
		},
		{
			AgentID:       "claude",
			AgentName:     "Claude Code",
			Binary:        "claude",
			ModelID:       "sonnet",
			DisplayName:   "Claude Sonnet",
			Status:        st,
			RemainingPct:  remPct,
			Windows:       wins,
			Source:        "pty_cli",
			LaunchCommand: []string{"claude", "--model", "sonnet"},
			LoginCommand:  []string{"claude", "auth", "login"},
		},
	}
	return true
}

func readClaudeOAuthToken() (token, subType string) {
	type credPayload struct {
		ClaudeAiOauth struct {
			AccessToken      string `json:"accessToken"`
			SubscriptionType string `json:"subscriptionType"`
		} `json:"claudeAiOauth"`
	}

	// 1. Check ~/.claude/.credentials.json
	if home, err := os.UserHomeDir(); err == nil {
		for _, rel := range []string{".claude/.credentials.json", ".config/claude/.credentials.json"} {
			if b, err := os.ReadFile(filepath.Join(home, rel)); err == nil {
				var p credPayload
				if json.Unmarshal(b, &p) == nil && p.ClaudeAiOauth.AccessToken != "" {
					return p.ClaudeAiOauth.AccessToken, p.ClaudeAiOauth.SubscriptionType
				}
			}
		}
	}

	// 2. Check macOS Keychain ("Claude Code-credentials")
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("security", "find-generic-password", "-s", "Claude Code-credentials", "-w").Output()
		if err == nil {
			var p credPayload
			if json.Unmarshal(out, &p) == nil && p.ClaudeAiOauth.AccessToken != "" {
				return p.ClaudeAiOauth.AccessToken, p.ClaudeAiOauth.SubscriptionType
			}
		}
	}
	return "", ""
}

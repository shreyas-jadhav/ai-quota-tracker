package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

const codexWhamUsageURL = "https://chatgpt.com/backend-api/wham/usage"

// CodexAdapter extracts live rate-limit windows (5-hour / weekly / monthly, depending on plan) directly from Codex CLI's OAuth backend,
// falling back to hidden PTY `/status` execution.
type CodexAdapter struct {
	client *http.Client
}

func NewCodexAdapter() *CodexAdapter {
	return &CodexAdapter{
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *CodexAdapter) ID() string     { return "codex" }
func (c *CodexAdapter) Name() string   { return "Codex CLI" }
func (c *CodexAdapter) Binary() string { return "codex" }

type codexWindow struct {
	UsedPercent        *float64 `json:"used_percent"`
	LimitWindowSeconds int64    `json:"limit_window_seconds"`
	ResetAfterSeconds  *int64   `json:"reset_after_seconds"`
	ResetAt            *int64   `json:"reset_at"`
}

type codexWhamResp struct {
	PlanType  string `json:"plan_type"`
	RateLimit *struct {
		Allowed         *bool        `json:"allowed"`
		LimitReached    bool         `json:"limit_reached"`
		PrimaryWindow   *codexWindow `json:"primary_window"`
		SecondaryWindow *codexWindow `json:"secondary_window"`
	} `json:"rate_limit"`
}

func (c *CodexAdapter) FetchLive(ctx context.Context) core.AgentSnapshot {
	now := time.Now()
	bin := FindBinary("codex")
	snap := core.AgentSnapshot{
		AgentID:       c.ID(),
		AgentName:     c.Name(),
		Binary:        c.Binary(),
		BinaryPath:    bin,
		Installed:     bin != "",
		Status:        core.StatusNotLoggedIn,
		LaunchCommand: []string{"codex"},
		LoginCommand:  []string{"codex", "login"},
		CheckedAt:     now,
	}
	if bin == "" {
		return snap
	}

	accessToken, accountID := readCodexAuth()
	if accessToken != "" {
		if err := c.populateFromHTTP(ctx, accessToken, accountID, &snap, now); err == nil {
			return snap
		} else {
			snap.Error = err.Error()
		}
	}

	// Fallback: Hidden PTY `/status` inside `codex`.
	pCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	ptyText, err := RunPTYSlashCommand(pCtx, bin, nil, "", "/status", "%", 1800*time.Millisecond)
	if err == nil && parseCodexPTYStatus(ptyText, &snap, now) {
		snap.Error = ""
		return snap
	}

	snap.Status = core.StatusNotLoggedIn
	return snap
}

func (c *CodexAdapter) populateFromHTTP(ctx context.Context, token, accountID string, snap *core.AgentSnapshot, now time.Time) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, codexWhamUsageURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if accountID != "" {
		req.Header.Set("ChatGPT-Account-Id", accountID)
	}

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
		return fmt.Errorf("codex wham/usage HTTP %d", resp.StatusCode)
	}

	var payload codexWhamResp
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return err
	}
	applyCodexUsage(ctx, payload, snap, now)
	return nil
}

// applyCodexUsage converts the wham/usage payload into labelled windows and the user's real Codex models.
func applyCodexUsage(ctx context.Context, payload codexWhamResp, snap *core.AgentSnapshot, now time.Time) {
	if payload.PlanType != "" {
		snap.Account = "ChatGPT (" + payload.PlanType + ")"
	}

	var wins []core.QuotaWindow
	addWin := func(cw *codexWindow, fallbackSec int64) {
		if cw == nil || cw.UsedPercent == nil {
			return
		}
		rem := math.Max(0, 100.0-*cw.UsedPercent)
		sec := cw.LimitWindowSeconds
		if sec <= 0 {
			sec = fallbackSec
		}
		qw := core.QuotaWindow{
			Label:        core.WindowLabelForSeconds(sec),
			WindowSec:    sec,
			RemainingPct: &rem,
		}
		var reset *time.Time
		if cw.ResetAt != nil && *cw.ResetAt > 0 {
			t := time.Unix(*cw.ResetAt, 0)
			reset = &t
		} else if cw.ResetAfterSeconds != nil && *cw.ResetAfterSeconds > 0 {
			t := now.Add(time.Duration(*cw.ResetAfterSeconds) * time.Second)
			reset = &t
		}
		if reset != nil {
			qw.ResetsAt = reset
			qw.ResetsInText = FormatDurationShort(*reset, now)
		}
		wins = append(wins, qw)
	}

	limitReached := false
	if payload.RateLimit != nil {
		addWin(payload.RateLimit.PrimaryWindow, core.WindowSec5h)
		addWin(payload.RateLimit.SecondaryWindow, core.WindowSecWeekly)
		limitReached = payload.RateLimit.LimitReached ||
			(payload.RateLimit.Allowed != nil && !*payload.RateLimit.Allowed)
	}
	wins = core.SortWindows(wins)
	remPtr := core.UsableNowPct(wins)

	st := core.StatusAvailable
	if limitReached || (remPtr != nil && *remPtr <= 0.01) {
		st = core.StatusExhausted
	}

	snap.Source = "http_api"
	snap.Status = st
	snap.Windows = wins
	snap.Models = codexModelQuotas(ctx, snap.BinaryPath, st, remPtr, wins, "http_api")
	if len(snap.Models) == 0 {
		snap.Status = core.StatusExhausted
	}
}

// codexModelQuotas lists the models the user's Codex CLI actually offers (from its own models cache
// and config.toml) and, when ping consent is granted, verifies each candidate model via a cached
// 1-word ping test so non-existent or unsupported models are excluded automatically.
func codexModelQuotas(ctx context.Context, bin string, st core.Status, rem *float64, wins []core.QuotaWindow, source string) []core.ModelQuota {
	models := ReadCodexModels()
	out := make([]core.ModelQuota, 0, len(models))
	canPing := core.HasPingConsent() && bin != "" && st == core.StatusAvailable

	for _, m := range models {
		launch := []string{"codex"}
		if m.Slug != "" {
			launch = []string{"codex", "-m", m.Slug}
		}
		id := m.Slug
		if id == "" {
			id = "codex-default"
		}

		modelStatus := st
		var probedAt *time.Time
		var probeNote string

		if cached, ok := GetCachedPing("codex", id); ok {
			if !cached.ModelExists {
				continue
			}
			t := cached.TestedAt
			probedAt = &t
			probeNote = cached.Note
			if cached.Status == core.StatusExhausted {
				modelStatus = core.StatusExhausted
			}
		} else if canPing {
			if res, err := pingCodexModel(ctx, bin, id); err == nil {
				if !res.ModelExists {
					continue
				}
				t := res.TestedAt
				probedAt = &t
				probeNote = res.Note
				if res.Status == core.StatusExhausted {
					modelStatus = core.StatusExhausted
				}
			}
		}

		out = append(out, core.ModelQuota{
			AgentID:       "codex",
			AgentName:     "Codex CLI",
			Binary:        "codex",
			ModelID:       id,
			DisplayName:   m.DisplayName,
			Status:        modelStatus,
			RemainingPct:  rem,
			Windows:       wins,
			Source:        source,
			LastProbedAt:  probedAt,
			ProbeNote:     probeNote,
			LaunchCommand: launch,
			LoginCommand:  []string{"codex", "login"},
		})
	}

	// If every candidate model slug was unsupported on this account, try default codex once.
	if len(out) == 0 && len(models) > 0 && models[0].Slug != "" {
		id := "codex-default"
		modelStatus := st
		var probedAt *time.Time
		var probeNote string
		if cached, ok := GetCachedPing("codex", id); ok {
			if !cached.ModelExists {
				return nil
			}
			t := cached.TestedAt
			probedAt = &t
			probeNote = cached.Note
		} else if canPing {
			if res, err := pingCodexModel(ctx, bin, id); err == nil {
				if !res.ModelExists {
					return nil
				}
				t := res.TestedAt
				probedAt = &t
				probeNote = res.Note
				modelStatus = res.Status
			}
		}
		out = append(out, core.ModelQuota{
			AgentID:       "codex",
			AgentName:     "Codex CLI",
			Binary:        "codex",
			ModelID:       id,
			DisplayName:   "Codex (default model)",
			Status:        modelStatus,
			RemainingPct:  rem,
			Windows:       wins,
			Source:        source,
			LastProbedAt:  probedAt,
			ProbeNote:     probeNote,
			LaunchCommand: []string{"codex"},
			LoginCommand:  []string{"codex", "login"},
		})
	}

	return out
}

// CodexModel is one model offered by the local Codex CLI.
type CodexModel struct {
	Slug        string
	DisplayName string
}

func codexHomeDir() string {
	if h := os.Getenv("CODEX_HOME"); h != "" {
		return h
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

var codexConfigModelRe = regexp.MustCompile(`^\s*model\s*=\s*"([^"]+)"`)

// ReadCodexConfiguredModel returns the top-level `model = "..."` from ~/.codex/config.toml.
func ReadCodexConfiguredModel() string {
	b, err := os.ReadFile(filepath.Join(codexHomeDir(), "config.toml"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			break // only top-level keys
		}
		if m := codexConfigModelRe.FindStringSubmatch(t); len(m) == 2 {
			return m[1]
		}
	}
	return ""
}

// ReadCodexModels returns the user's configured model first, followed by the user-visible models in
// Codex's own models_cache.json. Falls back to a generic "default model" entry (launches plain `codex`).
func ReadCodexModels() []CodexModel {
	type cacheModel struct {
		Slug        string `json:"slug"`
		DisplayName string `json:"display_name"`
		Visibility  string `json:"visibility"`
		Priority    int    `json:"priority"`
	}
	var cache struct {
		Models []cacheModel `json:"models"`
	}
	known := map[string]cacheModel{}
	var listed []cacheModel
	if b, err := os.ReadFile(filepath.Join(codexHomeDir(), "models_cache.json")); err == nil {
		if json.Unmarshal(b, &cache) == nil {
			for _, m := range cache.Models {
				if m.Slug == "" {
					continue
				}
				known[m.Slug] = m
				if m.Visibility == "" || m.Visibility == "list" {
					listed = append(listed, m)
				}
			}
		}
	}
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].Priority < listed[j].Priority })

	var out []CodexModel
	seen := map[string]bool{}
	add := func(slug, name string) {
		if slug == "" || seen[slug] {
			return
		}
		seen[slug] = true
		if name == "" {
			name = slug
		}
		out = append(out, CodexModel{Slug: slug, DisplayName: name})
	}
	if cfg := ReadCodexConfiguredModel(); cfg != "" {
		add(cfg, known[cfg].DisplayName)
	}
	for _, m := range listed {
		add(m.Slug, m.DisplayName)
	}
	if len(out) == 0 {
		out = append(out, CodexModel{Slug: "", DisplayName: "Codex (default model)"})
	}
	return out
}

func pingCodexModel(ctx context.Context, bin, modelID string) (PingResult, error) {
	return runShortCLIPing(ctx, "codex", modelID, bin, defaultPingCacheTTL, func(tmpDir string) []string {
		args := []string{
			"exec",
			"-C", tmpDir,
			"--skip-git-repo-check",
			"--ephemeral",
			"--ignore-rules",
			"-s", "read-only",
			"-c", `model_reasoning_effort="low"`,
		}
		if modelID != "" && modelID != "codex-default" {
			args = append(args, "-m", modelID)
		}
		args = append(args, "Reply only: OK")
		return args
	})
}

func (c *CodexAdapter) ProbeModel(ctx context.Context, modelID string) (core.Status, string, error) {
	bin := FindBinary("codex")
	res, err := pingCodexModel(ctx, bin, modelID)
	if err != nil {
		return core.StatusExhausted, err.Error(), err
	}
	return res.Status, res.Note, nil
}

var codexLeftRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)%\s*(?:left|remaining)`)

func parseCodexPTYStatus(text string, snap *core.AgentSnapshot, now time.Time) bool {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "not logged in") || strings.Contains(lower, "codex login") {
		snap.Status = core.StatusNotLoggedIn
		return true
	}
	m := codexLeftRe.FindStringSubmatch(text)
	if len(m) != 2 {
		return false
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return false
	}
	st := core.StatusAvailable
	if val <= 0.01 {
		st = core.StatusExhausted
	}
	wins := []core.QuotaWindow{{Label: "Limit", RemainingPct: &val}}
	snap.Source = "pty_cli"
	snap.Status = st
	snap.Windows = wins
	snap.CheckedAt = now
	snap.Models = codexModelQuotas(context.Background(), snap.BinaryPath, st, &val, wins, "pty_cli")
	return true
}

func readCodexAuth() (accessToken, accountID string) {
	b, err := os.ReadFile(filepath.Join(codexHomeDir(), "auth.json"))
	if err != nil {
		return "", ""
	}
	var payload struct {
		Tokens struct {
			AccessToken string `json:"access_token"`
			AccountID   string `json:"account_id"`
		} `json:"tokens"`
	}
	if json.Unmarshal(b, &payload) == nil {
		return payload.Tokens.AccessToken, payload.Tokens.AccountID
	}
	return "", ""
}

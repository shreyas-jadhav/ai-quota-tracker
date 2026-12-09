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
	"strconv"
	"strings"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

const codexWhamUsageURL = "https://chatgpt.com/backend-api/wham/usage"

// CodexAdapter extracts live 5-hour and weekly rate limits directly from Codex CLI's OAuth backend,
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
	UsedPercent *float64 `json:"used_percent"`
	ResetAt     *int64   `json:"reset_at"`
}

type codexWhamResp struct {
	PlanType  string `json:"plan_type"`
	RateLimit *struct {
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
		}
	}

	// Fallback: Hidden PTY `/status` inside `codex`.
	pCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	ptyText, err := RunPTYSlashCommand(pCtx, bin, nil, "", "/status", "%", 1800*time.Millisecond)
	if err == nil && parseCodexPTYStatus(ptyText, &snap, now) {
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
	if payload.PlanType != "" {
		snap.Account = "ChatGPT (" + payload.PlanType + ")"
	}

	var wins []core.QuotaWindow
	minRem := 100.0
	hasPct := false

	addWin := func(label string, cw *codexWindow) {
		if cw == nil || cw.UsedPercent == nil {
			return
		}
		rem := math.Max(0, 100.0-*cw.UsedPercent)
		hasPct = true
		if rem < minRem {
			minRem = rem
		}
		qw := core.QuotaWindow{
			Label:        label,
			RemainingPct: &rem,
		}
		if cw.ResetAt != nil && *cw.ResetAt > 0 {
			t := time.Unix(*cw.ResetAt, 0)
			qw.ResetsAt = &t
			qw.ResetsInText = FormatDurationShort(t, now)
		}
		wins = append(wins, qw)
	}

	if payload.RateLimit != nil {
		addWin("5h Rolling", payload.RateLimit.PrimaryWindow)
		addWin("Weekly", payload.RateLimit.SecondaryWindow)
	}

	var remPtr *float64
	st := core.StatusAvailable
	if hasPct {
		remPtr = &minRem
		if minRem <= 0.01 {
			st = core.StatusExhausted
		}
	}

	snap.Source = "http_api"
	snap.Status = st
	snap.Windows = wins
	snap.Models = []core.ModelQuota{
		{
			AgentID:       c.ID(),
			AgentName:     c.Name(),
			Binary:        c.Binary(),
			ModelID:       "gpt-5-codex",
			DisplayName:   "GPT-5 Codex",
			Status:        st,
			RemainingPct:  remPtr,
			Windows:       wins,
			Source:        "http_api",
			LaunchCommand: []string{"codex", "-m", "gpt-5-codex"},
			LoginCommand:  []string{"codex", "login"},
		},
	}
	return nil
}

func (c *CodexAdapter) ProbeModel(_ context.Context, modelID string) (core.Status, string, error) {
	return core.StatusAvailable, fmt.Sprintf("%s uses live OAuth quota via Codex CLI", modelID), nil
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
	wins := []core.QuotaWindow{{Label: "5h Rolling", RemainingPct: &val}}
	snap.Source = "pty_cli"
	snap.Status = st
	snap.Windows = wins
	snap.CheckedAt = now
	snap.Models = []core.ModelQuota{
		{
			AgentID:       "codex",
			AgentName:     "Codex CLI",
			Binary:        "codex",
			ModelID:       "gpt-5-codex",
			DisplayName:   "GPT-5 Codex",
			Status:        st,
			RemainingPct:  &val,
			Windows:       wins,
			Source:        "pty_cli",
			LaunchCommand: []string{"codex", "-m", "gpt-5-codex"},
			LoginCommand:  []string{"codex", "login"},
		},
	}
	return true
}

func readCodexAuth() (accessToken, accountID string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", ""
	}
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	b, err := os.ReadFile(filepath.Join(codexHome, "auth.json"))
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

package adapters

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

const openCodeModelsURL = "https://opencode.ai/inference/openai/v1/models"
const openCodeChatURL = "https://opencode.ai/inference/openai/v1/chat/completions"
const openCodeResponsesURL = "https://opencode.ai/inference/openai/v1/responses"

type probeCacheEntry struct {
	status    core.Status
	note      string
	probedAt  time.Time
	expiresAt time.Time
	windows   []core.QuotaWindow
}

// OpenCodeAdapter tracks OpenCode's built-in Zen & Free coding models (opencode/*),
// ignoring user-configured 3rd-party API keys and local Ollama models.
type OpenCodeAdapter struct {
	client *http.Client
	mu     sync.RWMutex
	probes map[string]probeCacheEntry
	apiMap map[string]string // modelID -> recommended_api ("chat-completions" or "responses")
}

func NewOpenCodeAdapter() *OpenCodeAdapter {
	return &OpenCodeAdapter{
		client: &http.Client{Timeout: 10 * time.Second},
		probes: make(map[string]probeCacheEntry),
		apiMap: make(map[string]string),
	}
}

func (o *OpenCodeAdapter) ID() string     { return "opencode" }
func (o *OpenCodeAdapter) Name() string   { return "OpenCode" }
func (o *OpenCodeAdapter) Binary() string { return "opencode" }

type openCodeCatalogResp struct {
	Data []struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Type           string `json:"type"`
		RecommendedAPI string `json:"recommended_api"`
		Cost           struct {
			Text struct {
				Input struct {
					Price float64 `json:"price"`
				} `json:"input"`
				Output struct {
					Price float64 `json:"price"`
				} `json:"output"`
			} `json:"text"`
		} `json:"cost"`
	} `json:"data"`
}

func (o *OpenCodeAdapter) FetchLive(ctx context.Context) core.AgentSnapshot {
	now := time.Now()
	bin := FindBinary("opencode")
	snap := core.AgentSnapshot{
		AgentID:       o.ID(),
		AgentName:     o.Name(),
		Binary:        o.Binary(),
		BinaryPath:    bin,
		Installed:     bin != "",
		Status:        core.StatusAvailable,
		LaunchCommand: []string{"opencode"},
		LoginCommand:  []string{"opencode", "auth", "login"},
		CheckedAt:     now,
	}
	if bin == "" {
		snap.Status = core.StatusNotLoggedIn
		return snap
	}

	zenKey := readOpenCodeZenKey()
	if zenKey != "" {
		snap.Account = "OpenCode Zen + Built-in Free"
	} else {
		snap.Account = "Built-in Free Tier (opencode/*)"
	}

	// Step 1: Primary Direct HTTP catalog API from opencode.ai.
	models, err := o.fetchFromHTTP(ctx, zenKey != "", now)
	if err == nil && len(models) > 0 {
		snap.Source = "http_api"
		snap.Models = models
	} else {
		// Step 2: Fallback to `opencode models` CLI filtered strictly to `opencode/*`.
		cliModels, cliErr := o.fetchFromCLI(ctx, bin, now)
		snap.Source = "cli_cmd"
		snap.Models = cliModels
		if cliErr != nil {
			snap.Error = cliErr.Error()
		}
	}

	anyAvail := false
	for _, m := range snap.Models {
		if m.Status == core.StatusAvailable {
			anyAvail = true
			break
		}
	}
	if anyAvail {
		snap.Status = core.StatusAvailable
	} else if len(snap.Models) > 0 {
		snap.Status = core.StatusExhausted
	}
	return snap
}

func (o *OpenCodeAdapter) fetchFromHTTP(ctx context.Context, hasZenAuth bool, now time.Time) ([]core.ModelQuota, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openCodeModelsURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("opencode models API HTTP %d", resp.StatusCode)
	}

	var catalog openCodeCatalogResp
	if err := json.NewDecoder(resp.Body).Decode(&catalog); err != nil {
		return nil, err
	}

	var out []core.ModelQuota
	for _, item := range catalog.Data {
		if item.Type != "" && item.Type != "chat" {
			continue
		}
		isFree := item.Cost.Text.Input.Price == 0 && item.Cost.Text.Output.Price == 0
		if !isFree && !hasZenAuth {
			continue
		}

		fullID := "opencode/" + item.ID
		o.mu.Lock()
		o.apiMap[fullID] = item.RecommendedAPI
		probe, hasProbe := o.probes[fullID]
		o.mu.Unlock()

		st := core.StatusAvailable
		src := "http_api"
		var probedAt *time.Time
		note := "Built-in model"
		if isFree {
			note = "Built-in free model (press [p] to ping)"
		} else {
			note = "OpenCode Zen model"
		}
		var wins []core.QuotaWindow
		if hasProbe && now.Before(probe.expiresAt) {
			st = probe.status
			note = probe.note
			t := probe.probedAt
			probedAt = &t
			src = "live_probe"
			wins = probe.windows
		}

		disp := item.Name
		if disp == "" {
			disp = item.ID
		}

		out = append(out, core.ModelQuota{
			AgentID:       o.ID(),
			AgentName:     o.Name(),
			Binary:        o.Binary(),
			ModelID:       fullID,
			DisplayName:   disp,
			Status:        st,
			Windows:       wins,
			Source:        src,
			LastProbedAt:  probedAt,
			ProbeNote:     note,
			LaunchCommand: []string{"opencode", "-m", fullID},
			LoginCommand:  []string{"opencode", "auth", "login"},
		})
	}
	return out, nil
}

func (o *OpenCodeAdapter) fetchFromCLI(ctx context.Context, bin string, now time.Time) ([]core.ModelQuota, error) {
	cCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(cCtx, bin, "models").CombinedOutput()
	if err != nil {
		return nil, err
	}

	var out []core.ModelQuota
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "opencode/") {
			continue
		}
		st := core.StatusAvailable
		note := "Built-in model"
		var probedAt *time.Time
		o.mu.RLock()
		probe, hasProbe := o.probes[line]
		o.mu.RUnlock()
		if hasProbe && now.Before(probe.expiresAt) {
			st = probe.status
			note = probe.note
			t := probe.probedAt
			probedAt = &t
		}

		out = append(out, core.ModelQuota{
			AgentID:       o.ID(),
			AgentName:     o.Name(),
			Binary:        o.Binary(),
			ModelID:       line,
			DisplayName:   strings.TrimPrefix(line, "opencode/"),
			Status:        st,
			Source:        "cli_cmd",
			LastProbedAt:  probedAt,
			ProbeNote:     note,
			LaunchCommand: []string{"opencode", "-m", line},
			LoginCommand:  []string{"opencode", "auth", "login"},
		})
	}
	return out, nil
}

// ProbeModel sends a minimal 1-token completion request to verify live availability and rate-limit headers.
func (o *OpenCodeAdapter) ProbeModel(ctx context.Context, modelID string) (core.Status, string, error) {
	if !core.HasPingConsent() {
		return core.StatusExhausted, "Ping test consent required", fmt.Errorf("ping test consent has not been granted")
	}
	shortID := strings.TrimPrefix(modelID, "opencode/")
	o.mu.RLock()
	recAPI := o.apiMap["opencode/"+shortID]
	o.mu.RUnlock()

	targetURL := openCodeChatURL
	var payload []byte
	if recAPI == "responses" {
		targetURL = openCodeResponsesURL
		payload, _ = json.Marshal(map[string]any{
			"model":             shortID,
			"input":             "ping",
			"max_output_tokens": 1,
		})
	} else {
		payload, _ = json.Marshal(map[string]any{
			"model":      shortID,
			"messages":   []map[string]string{{"role": "user", "content": "ping"}},
			"max_tokens": 1,
		})
	}

	start := time.Now()
	pCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(pCtx, http.MethodPost, targetURL, bytes.NewReader(payload))
	if err != nil {
		return core.StatusExhausted, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if zenKey := readOpenCodeZenKey(); zenKey != "" {
		req.Header.Set("Authorization", "Bearer "+zenKey)
	} else {
		req.Header.Set("Authorization", "Bearer public")
	}

	resp, err := o.client.Do(req)
	if err != nil {
		return core.StatusExhausted, err.Error(), err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 2048))

	latency := time.Since(start).Milliseconds()
	now := time.Now()
	var st core.Status
	var note string
	var wins []core.QuotaWindow

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		st = core.StatusAvailable
		note = fmt.Sprintf("Live probe OK (%dms)", latency)
		if rem := resp.Header.Get("x-ratelimit-remaining-requests"); rem != "" {
			note = fmt.Sprintf("Live probe OK (%dms · %s req left)", latency, rem)
		}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		st = core.StatusNotLoggedIn
		note = fmt.Sprintf("HTTP %d (Zen login required)", resp.StatusCode)
	default:
		st = core.StatusExhausted
		retry := resp.Header.Get("Retry-After")
		if secs, convErr := strconv.Atoi(strings.TrimSpace(retry)); convErr == nil && secs > 0 {
			resetsAt := now.Add(time.Duration(secs) * time.Second)
			human := FormatDurationShort(resetsAt, now)
			zero := 0.0
			note = fmt.Sprintf("Rate limited (resets in %s)", human)
			wins = []core.QuotaWindow{{
				Label:        "Rate Limit",
				RemainingPct: &zero,
				ResetsAt:     &resetsAt,
				ResetsInText: human,
			}}
		} else if retry != "" {
			note = fmt.Sprintf("HTTP %d rate limited (retry after %s)", resp.StatusCode, retry)
		} else {
			note = fmt.Sprintf("HTTP %d unavailable", resp.StatusCode)
		}
	}

	fullKey := "opencode/" + shortID
	o.mu.Lock()
	o.probes[fullKey] = probeCacheEntry{
		status:    st,
		note:      note,
		probedAt:  now,
		expiresAt: now.Add(15 * time.Minute),
		windows:   wins,
	}
	o.mu.Unlock()

	return st, note, nil
}

func readOpenCodeZenKey() string {
	if k := os.Getenv("OPENCODE_API_KEY"); k != "" {
		return k
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	authPath := filepath.Join(home, ".local", "share", "opencode", "auth.json")
	b, err := os.ReadFile(authPath)
	if err != nil {
		return ""
	}
	var raw map[string]struct {
		Type string `json:"type"`
		Key  string `json:"key"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return ""
	}
	if entry, ok := raw["opencode"]; ok && entry.Key != "" {
		return entry.Key
	}
	return ""
}

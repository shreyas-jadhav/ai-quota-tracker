package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

const defaultPingCacheTTL = 24 * time.Hour

// PingResult records the outcome of a very short 1-word model ping test.
type PingResult struct {
	AgentID     string      `json:"agent_id"`
	ModelID     string      `json:"model_id"`
	Status      core.Status `json:"status"`
	ModelExists bool        `json:"model_exists"`
	LatencyMS   int64       `json:"latency_ms"`
	Note        string      `json:"note"`
	TestedAt    time.Time   `json:"tested_at"`
	ExpiresAt   time.Time   `json:"expires_at"`
}

var pingCacheMu sync.Mutex

func pingCachePath() (string, error) {
	p, err := core.ConsentFilePath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "ping_cache.json"), nil
}

func pingCacheKey(agentID, modelID string) string {
	return agentID + ":" + modelID
}

// GetCachedPing returns a valid cached PingResult if one exists and has not expired.
func GetCachedPing(agentID, modelID string) (PingResult, bool) {
	pingCacheMu.Lock()
	defer pingCacheMu.Unlock()

	p, err := pingCachePath()
	if err != nil {
		return PingResult{}, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return PingResult{}, false
	}
	var all map[string]PingResult
	if json.Unmarshal(b, &all) != nil {
		return PingResult{}, false
	}
	res, ok := all[pingCacheKey(agentID, modelID)]
	if !ok || time.Now().After(res.ExpiresAt) {
		return PingResult{}, false
	}
	return res, true
}

// SaveCachedPing persists a PingResult to disk when ping consent is active.
func SaveCachedPing(res PingResult) {
	if !core.HasPingConsent() {
		return
	}
	pingCacheMu.Lock()
	defer pingCacheMu.Unlock()

	p, err := pingCachePath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	all := make(map[string]PingResult)
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	all[pingCacheKey(res.AgentID, res.ModelID)] = res
	if b, err := json.MarshalIndent(all, "", "  "); err == nil {
		_ = os.WriteFile(p, append(b, '\n'), 0o600)
	}
}

// runShortCLIPing executes a minimal 1-word "OK" CLI completion inside an isolated empty temp directory.
func runShortCLIPing(
	ctx context.Context,
	agentID, modelID, bin string,
	ttl time.Duration,
	buildArgs func(tmpDir string) []string,
) (PingResult, error) {
	if !core.HasPingConsent() {
		return PingResult{}, fmt.Errorf("ping test consent has not been granted")
	}
	if bin == "" {
		return PingResult{}, fmt.Errorf("binary not installed for %s", agentID)
	}

	tmpDir, err := os.MkdirTemp("", "aiq-ping-*")
	if err != nil {
		return PingResult{}, err
	}
	defer os.RemoveAll(tmpDir)

	pCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()

	args := buildArgs(tmpDir)
	cmd := exec.CommandContext(pCtx, bin, args...)
	cmd.Dir = tmpDir
	cmd.Env = append(os.Environ(), "NO_COLOR=1")

	start := time.Now()
	out, runErr := cmd.CombinedOutput()
	latency := time.Since(start).Milliseconds()

	res := classifyPingOutput(agentID, modelID, string(out), runErr, latency, ttl)
	SaveCachedPing(res)
	return res, nil
}

func classifyPingOutput(agentID, modelID, raw string, runErr error, latencyMS int64, ttl time.Duration) PingResult {
	now := time.Now()
	if ttl <= 0 {
		ttl = defaultPingCacheTTL
	}
	res := PingResult{
		AgentID:     agentID,
		ModelID:     modelID,
		Status:      core.StatusAvailable,
		ModelExists: true,
		LatencyMS:   latencyMS,
		TestedAt:    now,
		ExpiresAt:   now.Add(ttl),
	}

	lower := strings.ToLower(raw)

	// 1. Model does not exist or is not supported on this account/plan.
	nonExistentMarkers := []string{
		"model is not supported",
		"is not supported when using",
		"does not exist",
		"model_not_found",
		"unknown model",
		"invalid model",
		"model not found",
		"no access to model",
		"unsupported model",
	}
	for _, m := range nonExistentMarkers {
		if strings.Contains(lower, m) {
			res.ModelExists = false
			res.Status = core.StatusExhausted
			res.Note = "Ping failed: model not supported on this account"
			return res
		}
	}

	// 2. Authentication required.
	authMarkers := []string{
		"not logged in",
		"please log in",
		"unauthorized",
		"authentication required",
		"invalid api key",
		"401 unauthorized",
	}
	for _, m := range authMarkers {
		if strings.Contains(lower, m) {
			res.Status = core.StatusNotLoggedIn
			res.Note = "Ping failed: login required"
			return res
		}
	}

	// 3. Quota / rate limit reached.
	quotaMarkers := []string{
		"usage limit",
		"rate limit",
		"rate_limit",
		"quota exceeded",
		"out of quota",
		"limit reached",
		"too many requests",
		"429",
	}
	for _, m := range quotaMarkers {
		if strings.Contains(lower, m) {
			res.Status = core.StatusExhausted
			res.Note = "Ping failed: quota or rate limit reached"
			res.ExpiresAt = now.Add(15 * time.Minute)
			return res
		}
	}

	// 4. Explicit CLI error line or non-zero exit.
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), "error:") {
			res.Status = core.StatusExhausted
			res.Note = truncatePingNote(trimmed)
			res.ExpiresAt = now.Add(15 * time.Minute)
			return res
		}
	}
	if runErr != nil {
		res.Status = core.StatusExhausted
		res.Note = truncatePingNote("Ping error: " + firstMeaningfulLine(raw, runErr.Error()))
		res.ExpiresAt = now.Add(15 * time.Minute)
		return res
	}

	res.Status = core.StatusAvailable
	res.Note = fmt.Sprintf("Ping OK (%dms)", latencyMS)
	return res
}

func firstMeaningfulLine(raw, fallback string) string {
	lines := strings.Split(raw, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t != "" {
			return t
		}
	}
	return fallback
}

func truncatePingNote(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= 80 {
		return string(r)
	}
	return string(r[:79]) + "…"
}

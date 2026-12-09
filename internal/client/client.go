package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

// Client is the UI-agnostic REST + SSE SDK used by the TUI, CLI, and any Go-based UI clients.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New creates a new API client targeting the aiq background daemon.
func New(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: 25 * time.Second},
	}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("daemon API %s %s returned HTTP %d", method, path, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// GetSnapshot returns the latest cached Model-Priority-First snapshot from the daemon.
func (c *Client) GetSnapshot(ctx context.Context) (core.DashboardSnapshot, error) {
	var snap core.DashboardSnapshot
	err := c.do(ctx, http.MethodGet, "/api/v1/snapshot", nil, &snap)
	return snap, err
}

// Refresh triggers an immediate live poll on the daemon (all tools if agentID == "").
func (c *Client) Refresh(ctx context.Context, agentID string) (core.DashboardSnapshot, error) {
	path := "/api/v1/refresh"
	if agentID != "" {
		path += "?agent=" + url.QueryEscape(agentID)
	}
	var snap core.DashboardSnapshot
	err := c.do(ctx, http.MethodPost, path, nil, &snap)
	return snap, err
}

// ProbeModel triggers a live 1-token availability ping on the daemon for the given model.
func (c *Client) ProbeModel(ctx context.Context, agentID, modelID string) (core.DashboardSnapshot, error) {
	var snap core.DashboardSnapshot
	err := c.do(ctx, http.MethodPost, "/api/v1/probe", map[string]string{
		"agent_id": agentID,
		"model_id": modelID,
	}, &snap)
	return snap, err
}

// MovePriority promotes (delta = -1) or demotes (delta = +1) a model family's priority rank.
func (c *Client) MovePriority(ctx context.Context, key, displayName string, delta int) (core.DashboardSnapshot, error) {
	var snap core.DashboardSnapshot
	err := c.do(ctx, http.MethodPost, "/api/v1/priorities/move", map[string]any{
		"key":          key,
		"display_name": displayName,
		"delta":        delta,
	}, &snap)
	return snap, err
}

// SetPriorityRank sets a model family's exact rank (1..N, or 0 to unprioritize).
func (c *Client) SetPriorityRank(ctx context.Context, key, displayName string, rank int) (core.DashboardSnapshot, error) {
	var snap core.DashboardSnapshot
	err := c.do(ctx, http.MethodPost, "/api/v1/priorities/set", map[string]any{
		"key":          key,
		"display_name": displayName,
		"rank":         rank,
	}, &snap)
	return snap, err
}

// ResetBenchmarkPriorities resets model priorities to current coding benchmark defaults.
func (c *Client) ResetBenchmarkPriorities(ctx context.Context) (core.DashboardSnapshot, error) {
	var snap core.DashboardSnapshot
	err := c.do(ctx, http.MethodPost, "/api/v1/priorities/reset", nil, &snap)
	return snap, err
}

// SubscribeSnapshots connects to /api/v1/events SSE stream and pushes live snapshot updates into ch.
func (c *Client) SubscribeSnapshots(ctx context.Context, ch chan<- core.DashboardSnapshot) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/v1/events", nil)
	if err != nil {
		return err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	streamClient := &http.Client{}
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("SSE HTTP %d", resp.StatusCode)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
	var eventName string
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if eventName == "snapshot.updated" {
				var snap core.DashboardSnapshot
				if json.Unmarshal([]byte(raw), &snap) == nil {
					select {
					case ch <- snap:
					case <-ctx.Done():
						return nil
					}
				}
			}
		}
	}
	return sc.Err()
}

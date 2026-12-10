package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/adapters"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/store"
)

// Config configures the background polling daemon and HTTP/SSE API server.
type Config struct {
	ListenAddr   string
	PollInterval time.Duration
	RemoteToken  string
	RequireToken bool
	NotifyOS     bool
}

// SSEEvent represents an event pushed over /api/v1/events to subscribed UIs.
type SSEEvent struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

// Daemon coordinates periodic live tool polling, SQLite persistence, notifications, and REST/SSE clients.
type Daemon struct {
	cfg      Config
	store    *store.Store
	adapters []adapters.Adapter

	mu          sync.RWMutex
	rawAgents   []core.AgentSnapshot
	currentSnap *core.DashboardSnapshot
	refreshing  bool

	pollMu sync.Mutex

	subMu       sync.Mutex
	subscribers map[chan SSEEvent]struct{}
}

// NewDaemon initializes a new Daemon with the given store and adapters.
func NewDaemon(cfg Config, st *store.Store, adps []adapters.Adapter) *Daemon {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 5 * time.Minute
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:7420"
	}
	d := &Daemon{
		cfg:         cfg,
		store:       st,
		adapters:    adps,
		subscribers: make(map[chan SSEEvent]struct{}),
	}
	if st != nil {
		if prev := st.LoadLastSnapshot(); prev != nil {
			d.currentSnap = prev
			d.rawAgents = append([]core.AgentSnapshot(nil), prev.Agents...)
		}
	}
	return d
}

// Run starts the initial background poll, recurring 5-minute poller, and HTTP/SSE server.
func (d *Daemon) Run(ctx context.Context) error {
	// Kick off initial live poll asynchronously so /api/v1/health responds immediately on boot.
	go func() {
		_, _ = d.Refresh(ctx, "")
	}()

	go func() {
		ticker := time.NewTicker(d.cfg.PollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = d.Refresh(ctx, "")
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", d.handleHealth)
	mux.HandleFunc("/api/v1/snapshot", d.withAuth(d.handleSnapshot))
	mux.HandleFunc("/api/v1/events", d.withAuth(d.handleEvents))
	mux.HandleFunc("/api/v1/refresh", d.withAuth(d.handleRefresh))
	mux.HandleFunc("/api/v1/probe", d.withAuth(d.handleProbe))
	mux.HandleFunc("/api/v1/priorities", d.withAuth(d.handlePriorities))
	mux.HandleFunc("/api/v1/priorities/move", d.withAuth(d.handlePriorityMove))
	mux.HandleFunc("/api/v1/priorities/set", d.withAuth(d.handlePrioritySet))
	mux.HandleFunc("/api/v1/priorities/reset", d.withAuth(d.handlePriorityReset))
	mux.HandleFunc("/api/v1/tips", d.withAuth(d.handleTips))
	mux.HandleFunc("/api/v1/history", d.withAuth(d.handleHistory))

	srv := &http.Server{
		Addr:    d.cfg.ListenAddr,
		Handler: withCORS(mux),
	}

	go func() {
		<-ctx.Done()
		sCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(sCtx)
	}()

	log.Printf("aiq daemon listening on http://%s (poll interval: %s)", d.cfg.ListenAddr, d.cfg.PollInterval)
	err := srv.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Refresh polls all adapters (or a single agentID) live, updates SQLite, fires early-reset alerts, and broadcasts SSE.
func (d *Daemon) Refresh(ctx context.Context, targetAgentID string) (core.DashboardSnapshot, error) {
	if !core.HasPingConsent() {
		return core.DashboardSnapshot{}, fmt.Errorf("ping test consent has not been granted; refusing to run")
	}
	d.pollMu.Lock()
	defer d.pollMu.Unlock()

	d.mu.Lock()
	d.refreshing = true
	existing := make(map[string]core.AgentSnapshot, len(d.rawAgents))
	for _, a := range d.rawAgents {
		existing[a.AgentID] = a
	}
	prevSnap := d.currentSnap
	d.mu.Unlock()

	defer func() {
		d.mu.Lock()
		d.refreshing = false
		d.mu.Unlock()
	}()

	results := make([]core.AgentSnapshot, len(d.adapters))
	var wg sync.WaitGroup
	for i, adp := range d.adapters {
		if targetAgentID != "" && adp.ID() != targetAgentID {
			if prev, ok := existing[adp.ID()]; ok {
				results[i] = prev
				continue
			}
		}
		wg.Add(1)
		go func(idx int, a adapters.Adapter) {
			defer wg.Done()
			aCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			results[idx] = a.FetchLive(aCtx)
		}(i, adp)
	}
	wg.Wait()

	snap, err := d.rebuildAndPersist(results, prevSnap, true)
	return snap, err
}

func (d *Daemon) rebuildAndPersist(agents []core.AgentSnapshot, prevSnap *core.DashboardSnapshot, recordHistory bool) (core.DashboardSnapshot, error) {
	rules, err := d.store.GetPriorityRules()
	if err != nil {
		rules = core.DefaultPriorityRules()
	}
	burnRates, _ := d.store.ComputeBurnRates()
	recentAlerts, _ := d.store.GetRecentAlerts(10)
	installedBins := adapters.DetectInstalledCatalogBinaries()

	snap := core.BuildDashboardSnapshot(agents, rules, burnRates, recentAlerts, installedBins, int(d.cfg.PollInterval.Seconds()))

	if recordHistory {
		newAlerts := core.DetectResetAlerts(prevSnap, &snap)
		if len(newAlerts) > 0 {
			_ = d.store.SaveAlerts(newAlerts)
			for _, al := range newAlerts {
				if d.cfg.NotifyOS {
					go core.SendOSNotification(al)
				}
				d.broadcast(SSEEvent{Event: "alert.quota_restored", Data: al})
			}
			snap.RecentAlerts, _ = d.store.GetRecentAlerts(10)
		}
		_ = d.store.RecordSnapshot(snap)
		_ = d.store.SaveLastSnapshot(snap)
	}

	d.mu.Lock()
	d.rawAgents = agents
	d.currentSnap = &snap
	d.mu.Unlock()

	d.broadcast(SSEEvent{Event: "snapshot.updated", Data: snap})
	return snap, nil
}

func (d *Daemon) broadcast(ev SSEEvent) {
	d.subMu.Lock()
	defer d.subMu.Unlock()
	for ch := range d.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (d *Daemon) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		isLoopback := err == nil && (host == "127.0.0.1" || host == "::1")
		if isLoopback && !d.cfg.RequireToken {
			next(w, r)
			return
		}
		if d.cfg.RemoteToken == "" {
			http.Error(w, "remote access disabled", http.StatusForbidden)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(d.cfg.RemoteToken)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (d *Daemon) handleHealth(w http.ResponseWriter, _ *http.Request) {
	d.mu.RLock()
	ready := d.currentSnap != nil
	refreshing := d.refreshing
	d.mu.RUnlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"ready":             ready,
		"refreshing":        refreshing,
		"poll_interval_sec": int(d.cfg.PollInterval.Seconds()),
	})
}

func (d *Daemon) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	// Wait briefly if initial boot poll is still in-flight so first CLI command gets live data.
	deadline := time.Now().Add(16 * time.Second)
	for {
		d.mu.RLock()
		snap := d.currentSnap
		d.mu.RUnlock()
		if snap != nil {
			writeJSON(w, http.StatusOK, snap)
			return
		}
		if time.Now().After(deadline) || r.Context().Err() != nil {
			http.Error(w, "initial poll still running", http.StatusAccepted)
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

func (d *Daemon) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agentID := r.URL.Query().Get("agent")
	snap, err := d.Refresh(r.Context(), agentID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (d *Daemon) handleProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !core.HasPingConsent() {
		http.Error(w, "ping test consent required", http.StatusForbidden)
		return
	}
	var req struct {
		AgentID string `json:"agent_id"`
		ModelID string `json:"model_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	var target adapters.Adapter
	for _, a := range d.adapters {
		if a.ID() == req.AgentID {
			target = a
			break
		}
	}
	if target == nil {
		http.Error(w, "unknown agent_id", http.StatusNotFound)
		return
	}
	_, _, _ = target.ProbeModel(r.Context(), req.ModelID)
	snap, err := d.Refresh(r.Context(), req.AgentID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (d *Daemon) handlePriorities(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules, err := d.store.GetPriorityRules()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, rules)
	case http.MethodPut:
		var body struct {
			Rules []core.PriorityRule `json:"rules"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if err := d.store.SavePriorityRules(body.Rules); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		d.mu.RLock()
		agents := append([]core.AgentSnapshot{}, d.rawAgents...)
		prev := d.currentSnap
		d.mu.RUnlock()
		snap, _ := d.rebuildAndPersist(agents, prev, false)
		writeJSON(w, http.StatusOK, snap)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (d *Daemon) handlePriorityMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Key         string `json:"key"`
		DisplayName string `json:"display_name"`
		Delta       int    `json:"delta"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if _, err := d.store.MovePriority(body.Key, body.DisplayName, body.Delta); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	d.mu.RLock()
	agents := append([]core.AgentSnapshot{}, d.rawAgents...)
	prev := d.currentSnap
	d.mu.RUnlock()
	snap, _ := d.rebuildAndPersist(agents, prev, false)
	writeJSON(w, http.StatusOK, snap)
}

func (d *Daemon) handlePrioritySet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Key         string `json:"key"`
		DisplayName string `json:"display_name"`
		Rank        int    `json:"rank"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if _, err := d.store.SetPriorityRank(body.Key, body.DisplayName, body.Rank); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	d.mu.RLock()
	agents := append([]core.AgentSnapshot{}, d.rawAgents...)
	prev := d.currentSnap
	d.mu.RUnlock()
	snap, _ := d.rebuildAndPersist(agents, prev, false)
	writeJSON(w, http.StatusOK, snap)
}

func (d *Daemon) handlePriorityReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := d.store.ResetBenchmarkPriorities(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	d.mu.RLock()
	agents := append([]core.AgentSnapshot{}, d.rawAgents...)
	prev := d.currentSnap
	d.mu.RUnlock()
	snap, _ := d.rebuildAndPersist(agents, prev, false)
	writeJSON(w, http.StatusOK, snap)
}

func (d *Daemon) handleTips(w http.ResponseWriter, _ *http.Request) {
	d.mu.RLock()
	snap := d.currentSnap
	d.mu.RUnlock()
	if snap == nil {
		writeJSON(w, http.StatusOK, []core.Tip{})
		return
	}
	writeJSON(w, http.StatusOK, snap.Tips)
}

func (d *Daemon) handleHistory(w http.ResponseWriter, r *http.Request) {
	agentID := r.URL.Query().Get("agent_id")
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	pts, err := d.store.GetHistory(agentID, hours)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, pts)
}

func (d *Daemon) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan SSEEvent, 16)
	d.subMu.Lock()
	d.subscribers[ch] = struct{}{}
	d.subMu.Unlock()
	defer func() {
		d.subMu.Lock()
		delete(d.subscribers, ch)
		d.subMu.Unlock()
	}()

	d.mu.RLock()
	initial := d.currentSnap
	d.mu.RUnlock()
	if initial != nil {
		b, _ := json.Marshal(initial)
		_, _ = fmt.Fprintf(w, "event: snapshot.updated\ndata: %s\n\n", b)
		flusher.Flush()
	}

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case ev := <-ch:
			b, err := json.Marshal(ev.Data)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Event, b)
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

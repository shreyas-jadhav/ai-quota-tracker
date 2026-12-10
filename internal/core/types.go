package core

import "time"

// Status represents the unified availability state across all coding tools and UIs.
type Status string

const (
	StatusAvailable   Status = "AVAILABLE"
	StatusExhausted   Status = "EXHAUSTED"
	StatusNotLoggedIn Status = "NOT_LOGGED_IN"
)

// QuotaWindow represents a single metering window (e.g., 5h rolling or weekly).
type QuotaWindow struct {
	Label        string     `json:"label"`
	WindowSec    int64      `json:"window_sec,omitempty"` // length of the metering window (18000 = 5h, 604800 = weekly)
	RemainingPct *float64   `json:"remaining_pct,omitempty"`
	ResetsAt     *time.Time `json:"resets_at,omitempty"`
	ResetsInText string     `json:"resets_in_text,omitempty"`
}

// ModelQuota represents a specific model's live availability within one coding tool.
type ModelQuota struct {
	AgentID          string        `json:"agent_id"`
	AgentName        string        `json:"agent_name"`
	Binary           string        `json:"binary"`
	ModelID          string        `json:"model_id"`
	DisplayName      string        `json:"display_name"`
	Variants         []string      `json:"variants,omitempty"`
	FamilyKey        string        `json:"family_key"`
	FamilyName       string        `json:"family_name"`
	Priority         int           `json:"priority"` // 1..N, 0 = unprioritized
	Status           Status        `json:"status"`
	RemainingPct     *float64      `json:"remaining_pct,omitempty"`
	Windows          []QuotaWindow `json:"windows,omitempty"`
	BurnRatePctPerHr *float64      `json:"burn_rate_pct_per_hr,omitempty"`
	Source           string        `json:"source"` // http_api, pty_cli, live_probe
	LastProbedAt     *time.Time    `json:"last_probed_at,omitempty"`
	ProbeNote        string        `json:"probe_note,omitempty"`
	LaunchCommand    []string      `json:"launch_command"`
	LoginCommand     []string      `json:"login_command,omitempty"`
}

// AgentSnapshot captures the live state of one coding agent CLI.
type AgentSnapshot struct {
	AgentID       string        `json:"agent_id"`
	AgentName     string        `json:"agent_name"`
	Binary        string        `json:"binary"`
	BinaryPath    string        `json:"binary_path,omitempty"`
	Installed     bool          `json:"installed"`
	Status        Status        `json:"status"`
	Account       string        `json:"account,omitempty"`
	Source        string        `json:"source,omitempty"`
	Windows       []QuotaWindow `json:"windows,omitempty"`
	Models        []ModelQuota  `json:"models"`
	LaunchCommand []string      `json:"launch_command"`
	LoginCommand  []string      `json:"login_command"`
	Error         string        `json:"error,omitempty"`
	CheckedAt     time.Time     `json:"checked_at"`
}

// PriorityRule defines an ordered coding model priority bucket.
type PriorityRule struct {
	Key           string   `json:"key"`
	DisplayName   string   `json:"display_name"`
	Rank          int      `json:"rank"` // 1 = P1 (highest), 0 = unprioritized
	Patterns      []string `json:"patterns"`
	BenchmarkNote string   `json:"benchmark_note,omitempty"`
	BuiltIn       bool     `json:"built_in"`
}

// PriorityModelGroup is the primary UI unit: a prioritized model tier and the tools providing it.
type PriorityModelGroup struct {
	Key              string       `json:"key"`
	DisplayName      string       `json:"display_name"`
	BenchmarkNote    string       `json:"benchmark_note,omitempty"`
	Priority         int          `json:"priority"` // 1..N, 0 = unprioritized
	Status           Status       `json:"status"`
	AvailableCount   int          `json:"available_count"`
	ExhaustedCount   int          `json:"exhausted_count"`
	NotLoggedInCount int          `json:"not_logged_in_count"`
	BestProvider     *ModelQuota  `json:"best_provider,omitempty"`
	Providers        []ModelQuota `json:"providers"`
}

// TipAction categorizes what a recommendation helps the user unlock.
type TipAction string

const (
	TipActionLogin       TipAction = "LOGIN"
	TipActionFreeNoLogin TipAction = "FREE_NO_LOGIN"
	TipActionFreeTier    TipAction = "FREE_TIER"
	TipActionInstallPro  TipAction = "INSTALL_PRO"
	TipActionOfflineFree TipAction = "OFFLINE_FREE"
)

// Tip is an actionable recommendation to install or log in to a coding tool (especially free / no-login options).
type Tip struct {
	ID            string    `json:"id"`
	Action        TipAction `json:"action"`
	ToolID        string    `json:"tool_id"`
	ToolName      string    `json:"tool_name"`
	Badge         string    `json:"badge"`          // e.g. "FREE · NO LOGIN", "FREE TIER", "LOGIN NEEDED", "LOCAL FREE"
	Headline      string    `json:"headline"`       // Short 1-line summary
	Detail        string    `json:"detail"`         // Why it helps & which top models it unlocks
	Command       string    `json:"command"`        // Shell command to install or log in
	UnlocksModels []string  `json:"unlocks_models"` // Top coding models unlocked
	NoLoginFree   bool      `json:"no_login_free"`  // True if free cloud/local usage works with zero account login
	Installed     bool      `json:"installed"`
}

// AlertEvent records a quota restoration or early-reset notification.
type AlertEvent struct {
	ID         string    `json:"id"`
	Timestamp  time.Time `json:"timestamp"`
	Type       string    `json:"type"` // quota_restored, early_reset
	Priority   int       `json:"priority"`
	FamilyKey  string    `json:"family_key"`
	FamilyName string    `json:"family_name"`
	AgentID    string    `json:"agent_id"`
	AgentName  string    `json:"agent_name"`
	ModelID    string    `json:"model_id"`
	Title      string    `json:"title"`
	Message    string    `json:"message"`
	EarlyReset bool      `json:"early_reset"`
}

// DashboardSnapshot is the UI-agnostic payload served to TUI, CLI, macOS, Web, and Mobile apps.
type DashboardSnapshot struct {
	GeneratedAt         time.Time            `json:"generated_at"`
	PollIntervalSec     int                  `json:"poll_interval_sec"`
	Recommended         *ModelQuota          `json:"recommended,omitempty"`
	RecommendedPriority int                  `json:"recommended_priority,omitempty"`
	PriorityModels      []PriorityModelGroup `json:"priority_models"`
	Agents              []AgentSnapshot      `json:"agents"`
	LoginRequiredAgents []AgentSnapshot      `json:"login_required_agents,omitempty"`
	Tips                []Tip                `json:"tips"`
	RecentAlerts        []AlertEvent         `json:"recent_alerts,omitempty"`
}

// HistoryPoint represents one historical quota measurement stored in SQLite.
type HistoryPoint struct {
	Timestamp    time.Time `json:"timestamp"`
	AgentID      string    `json:"agent_id"`
	FamilyKey    string    `json:"family_key"`
	Status       Status    `json:"status"`
	RemainingPct *float64  `json:"remaining_pct,omitempty"`
}

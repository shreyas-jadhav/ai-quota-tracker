package core

import (
	"sort"
	"strings"
	"time"
)

// PrioritySeedVersion tracks changes to built-in benchmark rankings so existing DBs upgrade cleanly.
const PrioritySeedVersion = "2026.12-benchmarks-v2"

// DefaultPriorityRules returns the coding model hierarchy ordered by current coding benchmarks
// (SWE-bench Pro, Terminal-Bench 4.1, and LiveCodeBench).
func DefaultPriorityRules() []PriorityRule {
	return []PriorityRule{
		{
			Key:           "claude-opus",
			DisplayName:   "Claude Opus / Fable",
			Rank:          1,
			Patterns:      []string{"opus", "fable"},
			BenchmarkNote: "#1 SWE-bench Pro (~88%) & Terminal-Bench 4.1 leader (multi-file agentic coding)",
			BuiltIn:       true,
		},
		{
			Key:           "openai-gpt-codex",
			DisplayName:   "GPT-6 / GPT-5 / Codex",
			Rank:          2,
			Patterns:      []string{"gpt-6", "gpt-5", "codex", "astra", "o3", "o4"},
			BenchmarkNote: "#2 SWE-bench Pro & Terminal-Bench 4.1 co-leader (fast tool-use & automation)",
			BuiltIn:       true,
		},
		{
			Key:           "gemini-neon",
			DisplayName:   "Gemini 4 Neon",
			Rank:          3,
			Patterns:      []string{"neon"},
			BenchmarkNote: "Top-3 Terminal-Bench 4.1 (~64%) & LiveBench Coding (1M+ repo context)",
			BuiltIn:       true,
		},
		{
			Key:           "gemini-carbon-argon",
			DisplayName:   "Gemini 4 Carbon / Argon",
			Rank:          4,
			Patterns:      []string{"carbon", "argon"},
			BenchmarkNote: "High-efficiency Terminal-Bench 4.1 & multimodal debugging tier",
			BuiltIn:       true,
		},
		{
			Key:           "deepseek-coding",
			DisplayName:   "DeepSeek V4 Coding",
			Rank:          5,
			Patterns:      []string{"deepseek"},
			BenchmarkNote: "LiveCodeBench algorithmic reasoning leader & top free/open-weight coder",
			BuiltIn:       true,
		},
		{
			Key:           "claude-sonnet",
			DisplayName:   "Claude Sonnet",
			Rank:          6,
			Patterns:      []string{"sonnet"},
			BenchmarkNote: "Fast daily-driver SWE-bench & Terminal-Bench coding workhorse",
			BuiltIn:       true,
		},
		{
			Key:           "qwen-glm-coding",
			DisplayName:   "Qwen Coder / GLM / Kimi",
			Rank:          7,
			Patterns:      []string{"qwen", "glm", "kimi"},
			BenchmarkNote: "Top open-weight repository coding models (Qwen4-Max / GLM-5)",
			BuiltIn:       true,
		},
		{
			Key:           "gemini-hydrogen",
			DisplayName:   "Gemini 4 Hydrogen / Flash",
			Rank:          8,
			Patterns:      []string{"hydrogen", "gemini-3", "gemini-2.5"},
			BenchmarkNote: "Fast universal baseline coding tier across free & paid plans",
			BuiltIn:       true,
		},
	}
}

// ClassifyModel maps an agent's model ID and display name into a priority rule or individual family key.
func ClassifyModel(modelID, displayName string, rules []PriorityRule) (familyKey, familyName, benchNote string, rank int) {
	hay := strings.ToLower(modelID + " " + displayName)

	sorted := make([]PriorityRule, len(rules))
	copy(sorted, rules)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Rank == 0 && sorted[j].Rank == 0 {
			return sorted[i].Key < sorted[j].Key
		}
		if sorted[i].Rank == 0 {
			return false
		}
		if sorted[j].Rank == 0 {
			return true
		}
		return sorted[i].Rank < sorted[j].Rank
	})

	exactKey := "model:" + strings.ToLower(modelID)
	for _, r := range sorted {
		if r.Key == exactKey {
			name := r.DisplayName
			if name == "" {
				name = cleanDisplayName(modelID, displayName)
			}
			return r.Key, name, r.BenchmarkNote, r.Rank
		}
	}

	for _, r := range sorted {
		for _, pat := range r.Patterns {
			p := strings.ToLower(strings.TrimSpace(pat))
			if p != "" && strings.Contains(hay, p) {
				return r.Key, r.DisplayName, r.BenchmarkNote, r.Rank
			}
		}
	}

	return exactKey, cleanDisplayName(modelID, displayName), "", 0
}

func cleanDisplayName(modelID, displayName string) string {
	if strings.TrimSpace(displayName) != "" {
		return strings.TrimSpace(displayName)
	}
	parts := strings.Split(modelID, "/")
	return parts[len(parts)-1]
}

// BuildDashboardSnapshot aggregates raw per-agent snapshots into the Model-Priority-First dashboard.
func BuildDashboardSnapshot(
	agents []AgentSnapshot,
	rules []PriorityRule,
	burnRates map[string]float64,
	alerts []AlertEvent,
	installedBinaries map[string]bool,
	pollIntervalSec int,
) DashboardSnapshot {
	now := time.Now()

	type providerKey struct {
		agentID   string
		familyKey string
		modelKey  string
	}

	groupsMap := make(map[string]*PriorityModelGroup)
	ensureGroup := func(key, name, bench string, rank int) *PriorityModelGroup {
		g, ok := groupsMap[key]
		if !ok {
			g = &PriorityModelGroup{
				Key:           key,
				DisplayName:   name,
				BenchmarkNote: bench,
				Priority:      rank,
				Status:        StatusNotLoggedIn,
			}
			groupsMap[key] = g
		} else {
			if rank > 0 && (g.Priority == 0 || rank < g.Priority) {
				g.Priority = rank
			}
			if g.BenchmarkNote == "" && bench != "" {
				g.BenchmarkNote = bench
			}
		}
		return g
	}

	for _, r := range rules {
		if r.Rank > 0 {
			ensureGroup(r.Key, r.DisplayName, r.BenchmarkNote, r.Rank)
		}
	}

	var loginReq []AgentSnapshot
	seenVariant := make(map[providerKey]int)

	for ai := range agents {
		ag := &agents[ai]
		// Always present the current (shortest) window first, then weekly/monthly.
		ag.Windows = SortWindows(ag.Windows)
		for mi := range ag.Models {
			ag.Models[mi].Windows = SortWindows(ag.Models[mi].Windows)
			if len(ag.Models[mi].Windows) > 0 {
				ag.Models[mi].RemainingPct = UsableNowPct(ag.Models[mi].Windows)
			}
		}
		if ag.Installed && ag.Status == StatusNotLoggedIn {
			loginReq = append(loginReq, *ag)
		}
		if !ag.Installed {
			continue
		}

		models := ag.Models
		if ag.Status == StatusNotLoggedIn && len(models) == 0 {
			models = placeholderModelsForLoggedOutAgent(*ag)
		}

		for mi := range models {
			m := models[mi]
			key, name, bench, rank := ClassifyModel(m.ModelID, m.DisplayName, rules)
			m.FamilyKey = key
			m.FamilyName = name
			m.Priority = rank

			if br, ok := burnRates[ag.AgentID+":"+key]; ok {
				val := br
				m.BurnRatePctPerHr = &val
			}
			if mi < len(ag.Models) {
				ag.Models[mi] = m
			}

			g := ensureGroup(key, name, bench, rank)

			dedupModelKey := ""
			if strings.HasPrefix(key, "model:") {
				dedupModelKey = m.ModelID
			}
			pk := providerKey{agentID: ag.AgentID, familyKey: key, modelKey: dedupModelKey}
			if idx, exists := seenVariant[pk]; exists {
				existing := &g.Providers[idx]
				existing.Variants = appendUnique(existing.Variants, m.ModelID)
				if prefersVariant(m.ModelID, existing.ModelID) {
					variants := existing.Variants
					*existing = m
					existing.Variants = variants
				}
				continue
			}

			m.Variants = []string{m.ModelID}
			seenVariant[pk] = len(g.Providers)
			g.Providers = append(g.Providers, m)
		}
	}

	var groups []PriorityModelGroup
	for _, g := range groupsMap {
		if len(g.Providers) == 0 {
			continue
		}
		sortProviders(g.Providers)

		avail, exh, nli := 0, 0, 0
		for i := range g.Providers {
			switch g.Providers[i].Status {
			case StatusAvailable:
				avail++
			case StatusExhausted:
				exh++
			case StatusNotLoggedIn:
				nli++
			}
		}
		g.AvailableCount = avail
		g.ExhaustedCount = exh
		g.NotLoggedInCount = nli
		switch {
		case avail > 0:
			g.Status = StatusAvailable
		case exh > 0:
			g.Status = StatusExhausted
		default:
			g.Status = StatusNotLoggedIn
		}
		best := g.Providers[0]
		g.BestProvider = &best
		groups = append(groups, *g)
	}

	sort.SliceStable(groups, func(i, j int) bool {
		pi, pj := groups[i].Priority, groups[j].Priority
		if pi > 0 && pj > 0 && pi != pj {
			return pi < pj
		}
		if pi > 0 && pj == 0 {
			return true
		}
		if pi == 0 && pj > 0 {
			return false
		}
		if statusWeight(groups[i].Status) != statusWeight(groups[j].Status) {
			return statusWeight(groups[i].Status) < statusWeight(groups[j].Status)
		}
		return strings.ToLower(groups[i].DisplayName) < strings.ToLower(groups[j].DisplayName)
	})

	var recommended *ModelQuota
	recPrio := 0
	for i := range groups {
		if groups[i].Status == StatusAvailable && groups[i].BestProvider != nil {
			cp := *groups[i].BestProvider
			recommended = &cp
			recPrio = groups[i].Priority
			break
		}
	}

	tips := BuildTips(agents, groups, installedBinaries)

	return DashboardSnapshot{
		GeneratedAt:         now,
		PollIntervalSec:     pollIntervalSec,
		Recommended:         recommended,
		RecommendedPriority: recPrio,
		PriorityModels:      groups,
		Agents:              agents,
		LoginRequiredAgents: loginReq,
		Tips:                tips,
		RecentAlerts:        alerts,
	}
}

func sortProviders(providers []ModelQuota) {
	sort.SliceStable(providers, func(i, j int) bool {
		wi, wj := statusWeight(providers[i].Status), statusWeight(providers[j].Status)
		if wi != wj {
			return wi < wj
		}
		ri := pctValue(providers[i].RemainingPct, 50.0)
		rj := pctValue(providers[j].RemainingPct, 50.0)
		if ri != rj {
			return ri > rj
		}
		return providers[i].AgentName < providers[j].AgentName
	})
}

func statusWeight(s Status) int {
	switch s {
	case StatusAvailable:
		return 0
	case StatusExhausted:
		return 1
	default:
		return 2
	}
}

func pctValue(p *float64, fallback float64) float64 {
	if p == nil {
		return fallback
	}
	return *p
}

func prefersVariant(candidate, current string) bool {
	score := func(id string) int {
		s := strings.ToLower(id)
		switch {
		case strings.HasSuffix(s, "-high"):
			return 4
		case strings.HasSuffix(s, "-medium"):
			return 3
		case !strings.HasSuffix(s, "-low") && !strings.HasSuffix(s, "-xhigh"):
			return 2
		case strings.HasSuffix(s, "-xhigh"):
			return 1
		default:
			return 0
		}
	}
	return score(candidate) > score(current)
}

func appendUnique(slice []string, item string) []string {
	for _, s := range slice {
		if s == item {
			return slice
		}
	}
	return append(slice, item)
}

func placeholderModelsForLoggedOutAgent(ag AgentSnapshot) []ModelQuota {
	type seed struct {
		id   string
		name string
	}
	var seeds []seed
	switch ag.AgentID {
	case "antigravity":
		seeds = []seed{
			{"claude-opus-5-5-high", "Claude Opus 5.5"},
			{"gemini-4-neon-high", "Gemini 4 Neon"},
			{"gemini-4-carbon-high", "Gemini 4 Carbon"},
			{"claude-sonnet-5-5-high", "Claude Sonnet 5.5"},
		}
	case "claude":
		seeds = []seed{
			{"claude-opus", "Claude Opus"},
			{"claude-sonnet", "Claude Sonnet"},
		}
	case "codex":
		seeds = []seed{
			{"codex-default", "Codex (default model)"},
		}
	case "opencode":
		seeds = []seed{
			{"opencode/deepseek-v4.1-flash-free", "DeepSeek V4.1 Flash"},
		}
	case "kilo":
		seeds = []seed{
			{"kilo/auto-free", "DeepSeek / Qwen / GLM Auto-Free"},
		}
	}

	out := make([]ModelQuota, 0, len(seeds))
	for _, s := range seeds {
		out = append(out, ModelQuota{
			AgentID:       ag.AgentID,
			AgentName:     ag.AgentName,
			Binary:        ag.Binary,
			ModelID:       s.id,
			DisplayName:   s.name,
			Status:        StatusNotLoggedIn,
			Source:        ag.Source,
			LaunchCommand: ag.LaunchCommand,
			LoginCommand:  ag.LoginCommand,
		})
	}
	return out
}

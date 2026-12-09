package core

import (
	"fmt"
	"sort"
	"strings"
)

// KnownToolCatalogEntry describes a major CLI coding tool, how to install/authenticate it,
// and whether it offers free usage (with or without login) for top benchmark coding models.
type KnownToolCatalogEntry struct {
	ToolID        string
	ToolName      string
	Binaries      []string
	InstallCmd    string
	LoginCmd      string
	NoLoginFree   bool     // Works immediately for free with zero login/account
	HasFreeTier   bool     // Offers a $0 free account tier for top coding models
	IsOfflineFree bool     // Runs local open-weight coding models 100% free without login
	UnlocksModels []string // Canonical top coding models unlocked
	FreePitch     string   // Clear user-facing explanation of free/top model benefit
}

// KnownCodingTools returns the curated directory of major CLI coding agents and their install commands.
func KnownCodingTools() []KnownToolCatalogEntry {
	return []KnownToolCatalogEntry{
		{
			ToolID:        "opencode",
			ToolName:      "OpenCode",
			Binaries:      []string{"opencode"},
			InstallCmd:    "npm install -g opencode-ai",
			LoginCmd:      "opencode auth login",
			NoLoginFree:   true,
			HasFreeTier:   true,
			UnlocksModels: []string{"DeepSeek V4.1 Flash", "MiMo-V2.6-Flash", "Muse Ember 1.1", "Nemotron 3.5"},
			FreePitch:     "Download for FREE usage WITHOUT login — includes built-in free cloud coding models (DeepSeek V4.1, MiMo, Muse Ember) out of the box.",
		},
		{
			ToolID:        "kilo",
			ToolName:      "Kilo Code CLI",
			Binaries:      []string{"kilo", "kilocode"},
			InstallCmd:    "npm install -g @kilocode/cli",
			LoginCmd:      "kilo",
			NoLoginFree:   true,
			HasFreeTier:   true,
			UnlocksModels: []string{"DeepSeek V4", "Qwen Coder", "GLM-5"},
			FreePitch:     "Download for FREE usage WITHOUT login — 'Auto Free' gateway routes to free DeepSeek, Qwen Coder & GLM coding models with zero API keys.",
		},
		{
			ToolID:        "codex",
			ToolName:      "OpenAI Codex CLI",
			Binaries:      []string{"codex"},
			InstallCmd:    "npm install -g @openai/codex",
			LoginCmd:      "codex login",
			NoLoginFree:   false,
			HasFreeTier:   true,
			UnlocksModels: []string{"GPT-6 / GPT-5", "Codex"},
			FreePitch:     "Unlock [P2] GPT-5 / GPT-6 Codex for FREE — works with a $0 ChatGPT Free login (plus higher 5h pools on Plus/Pro).",
		},
		{
			ToolID:        "copilot",
			ToolName:      "GitHub Copilot CLI",
			Binaries:      []string{"copilot"},
			InstallCmd:    "npm install -g @github/copilot",
			LoginCmd:      "copilot",
			NoLoginFree:   false,
			HasFreeTier:   true,
			UnlocksModels: []string{"Claude Sonnet / Fable", "GPT-6 / GPT-5"},
			FreePitch:     "Unlock [P1/P2] Claude Fable/Sonnet & GPT-5/6 for FREE — GitHub Copilot Free tier includes monthly terminal agent quota.",
		},
		{
			ToolID:        "cursor",
			ToolName:      "Cursor Agent CLI",
			Binaries:      []string{"cursor-agent"},
			InstallCmd:    "curl https://cursor.com/install -fsS | bash",
			LoginCmd:      "cursor-agent login",
			NoLoginFree:   false,
			HasFreeTier:   true,
			UnlocksModels: []string{"Claude Opus / Sonnet", "GPT-6 / GPT-5", "Gemini 4"},
			FreePitch:     "Unlock [P1–P3] Claude, GPT & Gemini in terminal — Cursor's permanent Free plan includes CLI agent allowances.",
		},
		{
			ToolID:        "antigravity",
			ToolName:      "Google Antigravity CLI",
			Binaries:      []string{"agy"},
			InstallCmd:    "curl -fsSL https://antigravity.google/install.sh | bash",
			LoginCmd:      "agy",
			NoLoginFree:   false,
			HasFreeTier:   true,
			UnlocksModels: []string{"Claude Opus 5.5", "Gemini 4 Neon", "Gemini 4 Carbon", "Gemini 4 Hydrogen"},
			FreePitch:     "Includes a $0/mo Free tier (Gemini 4 Hydrogen weekly pool) and Pro 5h pools for Claude Opus 5.5 & Gemini 4 Neon/Carbon.",
		},
		{
			ToolID:        "claude",
			ToolName:      "Claude Code",
			Binaries:      []string{"claude"},
			InstallCmd:    "curl -fsSL https://claude.ai/install.sh | bash",
			LoginCmd:      "claude auth login",
			NoLoginFree:   false,
			HasFreeTier:   false,
			UnlocksModels: []string{"Claude Opus", "Claude Sonnet"},
			FreePitch:     "Official CLI for #1 SWE-bench Pro coding leader Claude Opus & Sonnet (requires Claude Pro/Max or Console login).",
		},
		{
			ToolID:        "ollama",
			ToolName:      "Ollama + Local Coding Agent",
			Binaries:      []string{"ollama"},
			InstallCmd:    "brew install ollama && ollama pull qwen2.5-coder",
			LoginCmd:      "",
			NoLoginFree:   true,
			HasFreeTier:   true,
			IsOfflineFree: true,
			UnlocksModels: []string{"Qwen Coder (Local)", "DeepSeek Coder (Local)"},
			FreePitch:     "100% FREE unlimited offline coding WITHOUT login or rate limits — pair local Qwen/DeepSeek with OpenCode, Cline (`npm i -g cline`), or Aider (`pipx install aider-chat`).",
		},
	}
}

// BuildTips generates context-aware install & login tips prioritized by:
// 1) Installed tools needing login,
// 2) Uninstalled tools offering FREE usage WITHOUT login for top models,
// 3) Uninstalled tools offering $0 FREE tiers for top benchmark models (boosted when a matching priority model is EXHAUSTED),
// 4) Pro / Offline backup coding tools.
func BuildTips(agents []AgentSnapshot, groups []PriorityModelGroup, installedBins map[string]bool) []Tip {
	agentMap := make(map[string]AgentSnapshot, len(agents))
	for _, a := range agents {
		agentMap[a.AgentID] = a
	}

	exhaustedText := ""
	for _, g := range groups {
		if g.Priority > 0 && g.Status != StatusAvailable {
			exhaustedText += " " + strings.ToLower(g.DisplayName)
		}
	}

	type scoredTip struct {
		tip   Tip
		score int
	}
	var scored []scoredTip

	for _, entry := range KnownCodingTools() {
		installed := false
		if ag, ok := agentMap[entry.ToolID]; ok && ag.Installed {
			installed = true
		}
		for _, b := range entry.Binaries {
			if installedBins[b] {
				installed = true
			}
		}

		// Case 1: Installed on machine, but NOT_LOGGED_IN -> prompt user to log in!
		if ag, ok := agentMap[entry.ToolID]; ok && ag.Installed && ag.Status == StatusNotLoggedIn {
			loginCmd := entry.LoginCmd
			if len(ag.LoginCommand) > 0 {
				loginCmd = strings.Join(ag.LoginCommand, " ")
			}
			scored = append(scored, scoredTip{
				score: 100,
				tip: Tip{
					ID:            "login-" + entry.ToolID,
					Action:        TipActionLogin,
					ToolID:        entry.ToolID,
					ToolName:      entry.ToolName,
					Badge:         "LOGIN NEEDED",
					Headline:      fmt.Sprintf("Log in to %s to unlock %s", entry.ToolName, strings.Join(entry.UnlocksModels, ", ")),
					Detail:        entry.FreePitch,
					Command:       loginCmd,
					UnlocksModels: entry.UnlocksModels,
					NoLoginFree:   entry.NoLoginFree,
					Installed:     true,
				},
			})
			continue
		}

		if installed {
			continue
		}

		// Case 2: Not installed — build actionable install tip!
		var action TipAction
		var badge string
		baseScore := 50

		switch {
		case entry.NoLoginFree && !entry.IsOfflineFree:
			action = TipActionFreeNoLogin
			badge = "FREE · NO LOGIN"
			baseScore = 90
		case entry.HasFreeTier && !entry.IsOfflineFree:
			action = TipActionFreeTier
			badge = "FREE TIER"
			baseScore = 75
		case entry.IsOfflineFree:
			action = TipActionOfflineFree
			badge = "FREE · OFFLINE"
			baseScore = 60
		default:
			action = TipActionInstallPro
			badge = "TOP BENCHMARK"
			baseScore = 68
		}

		// Boost score if one of the user's exhausted/unavailable top models is unlocked by this tool!
		for _, m := range entry.UnlocksModels {
			tok := strings.ToLower(strings.Fields(m)[0])
			if tok != "" && strings.Contains(exhaustedText, tok) {
				baseScore += 12
				break
			}
		}

		headline := fmt.Sprintf("Install %s for %s", entry.ToolName, strings.Join(entry.UnlocksModels, ", "))
		if entry.NoLoginFree && !entry.IsOfflineFree {
			headline = fmt.Sprintf("Download %s for FREE usage (no login) on %s", entry.ToolName, strings.Join(entry.UnlocksModels, ", "))
		} else if entry.HasFreeTier && !entry.IsOfflineFree {
			headline = fmt.Sprintf("Install %s to get FREE tier quota for %s", entry.ToolName, strings.Join(entry.UnlocksModels, ", "))
		}

		scored = append(scored, scoredTip{
			score: baseScore,
			tip: Tip{
				ID:            "install-" + entry.ToolID,
				Action:        action,
				ToolID:        entry.ToolID,
				ToolName:      entry.ToolName,
				Badge:         badge,
				Headline:      headline,
				Detail:        entry.FreePitch,
				Command:       entry.InstallCmd,
				UnlocksModels: entry.UnlocksModels,
				NoLoginFree:   entry.NoLoginFree,
				Installed:     false,
			},
		})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})

	out := make([]Tip, 0, len(scored))
	for _, s := range scored {
		out = append(out, s.tip)
	}
	return out
}

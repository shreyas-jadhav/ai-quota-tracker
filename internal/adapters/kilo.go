package adapters

import (
	"context"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

// KiloAdapter tracks Kilo Code CLI (`kilo`), which provides free no-login "Auto Free" routing
// to open-weight coding models (DeepSeek, Qwen Coder, GLM).
type KiloAdapter struct{}

func NewKiloAdapter() *KiloAdapter { return &KiloAdapter{} }

func (k *KiloAdapter) ID() string     { return "kilo" }
func (k *KiloAdapter) Name() string   { return "Kilo Code" }
func (k *KiloAdapter) Binary() string { return "kilo" }

func (k *KiloAdapter) FetchLive(_ context.Context) core.AgentSnapshot {
	now := time.Now()
	bin := FindBinary("kilo")
	if bin == "" {
		bin = FindBinary("kilocode")
	}
	snap := core.AgentSnapshot{
		AgentID:       k.ID(),
		AgentName:     k.Name(),
		Binary:        k.Binary(),
		BinaryPath:    bin,
		Installed:     bin != "",
		Status:        core.StatusAvailable,
		Account:       "Auto-Free Gateway (No login required)",
		Source:        "cli_cmd",
		LaunchCommand: []string{"kilo"},
		LoginCommand:  []string{"kilo"},
		CheckedAt:     now,
	}
	if bin == "" {
		snap.Status = core.StatusNotLoggedIn
		return snap
	}

	snap.Models = []core.ModelQuota{
		{
			AgentID:       k.ID(),
			AgentName:     k.Name(),
			Binary:        k.Binary(),
			ModelID:       "auto-free-deepseek",
			DisplayName:   "DeepSeek (Kilo Auto-Free)",
			Status:        core.StatusAvailable,
			Source:        "cli_cmd",
			ProbeNote:     "Built-in Auto-Free gateway (no login required)",
			LaunchCommand: []string{"kilo"},
		},
		{
			AgentID:       k.ID(),
			AgentName:     k.Name(),
			Binary:        k.Binary(),
			ModelID:       "auto-free-qwen-coder",
			DisplayName:   "Qwen Coder / GLM (Kilo Auto-Free)",
			Status:        core.StatusAvailable,
			Source:        "cli_cmd",
			ProbeNote:     "Built-in Auto-Free gateway (no login required)",
			LaunchCommand: []string{"kilo"},
		},
	}
	return snap
}

func (k *KiloAdapter) ProbeModel(_ context.Context, _ string) (core.Status, string, error) {
	return core.StatusAvailable, "Kilo Auto-Free gateway active", nil
}

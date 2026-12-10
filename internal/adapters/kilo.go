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

	buildKiloModel := func(id, name string) core.ModelQuota {
		note := "Built-in Auto-Free gateway (no login required)"
		var probedAt *time.Time
		st := core.StatusAvailable
		if cached, ok := GetCachedPing(k.ID(), id); ok {
			t := cached.TestedAt
			probedAt = &t
			note = cached.Note
			st = cached.Status
		}
		return core.ModelQuota{
			AgentID:       k.ID(),
			AgentName:     k.Name(),
			Binary:        k.Binary(),
			ModelID:       id,
			DisplayName:   name,
			Status:        st,
			Source:        "cli_cmd",
			LastProbedAt:  probedAt,
			ProbeNote:     note,
			LaunchCommand: []string{"kilo"},
		}
	}

	snap.Models = []core.ModelQuota{
		buildKiloModel("auto-free-deepseek", "DeepSeek (Kilo Auto-Free)"),
		buildKiloModel("auto-free-qwen-coder", "Qwen Coder / GLM (Kilo Auto-Free)"),
	}
	return snap
}

func (k *KiloAdapter) ProbeModel(ctx context.Context, modelID string) (core.Status, string, error) {
	bin := FindBinary("kilo")
	if bin == "" {
		bin = FindBinary("kilocode")
	}
	if modelID == "" {
		modelID = "auto-free-deepseek"
	}
	res, err := runShortCLIPing(ctx, k.ID(), modelID, bin, 6*time.Hour, func(_ string) []string {
		return []string{"run", "Reply only: OK"}
	})
	if err != nil {
		return core.StatusExhausted, err.Error(), err
	}
	return res.Status, res.Note, nil
}

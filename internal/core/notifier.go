package core

import (
	"fmt"
	"os/exec"
	"runtime"
	"time"
)

// DetectResetAlerts compares the previous and new dashboard snapshots and emits high-signal alerts
// whenever a prioritized coding model transitions from EXHAUSTED -> AVAILABLE (including surprise early resets).
func DetectResetAlerts(prev, curr *DashboardSnapshot) []AlertEvent {
	if prev == nil || curr == nil {
		return nil
	}

	prevGroupByKey := make(map[string]PriorityModelGroup, len(prev.PriorityModels))
	prevProviderStatus := make(map[string]ModelQuota)
	for _, g := range prev.PriorityModels {
		prevGroupByKey[g.Key] = g
		for _, p := range g.Providers {
			prevProviderStatus[p.AgentID+":"+g.Key] = p
		}
	}

	var alerts []AlertEvent
	now := time.Now()

	for _, cg := range curr.PriorityModels {
		// Focus alerts on prioritized coding models (P1..Pn).
		if cg.Priority <= 0 {
			continue
		}
		pg, existed := prevGroupByKey[cg.Key]
		if !existed {
			continue
		}

		for _, cp := range cg.Providers {
			if cp.Status != StatusAvailable {
				continue
			}
			pp, hadPrev := prevProviderStatus[cp.AgentID+":"+cg.Key]
			if !hadPrev || pp.Status != StatusExhausted {
				continue
			}

			// Detect surprise early reset: tool previously advertised a reset > 15m in the future!
			earlyReset := false
			for _, w := range pp.Windows {
				if w.ResetsAt != nil && w.ResetsAt.After(now.Add(15*time.Minute)) {
					earlyReset = true
					break
				}
			}

			// High-signal filter: notify if the entire model family was previously unavailable
			// OR if this was an unexpected early reset.
			if pg.Status != StatusAvailable || earlyReset {
				alertType := "quota_restored"
				title := fmt.Sprintf("[P%d] %s is AVAILABLE", cg.Priority, cg.DisplayName)
				msg := fmt.Sprintf("%s now has quota available for %s.", cp.AgentName, cp.DisplayName)
				if earlyReset {
					alertType = "early_reset"
					title = fmt.Sprintf("Early Reset! [P%d] %s AVAILABLE", cg.Priority, cg.DisplayName)
					msg = fmt.Sprintf("%s restored %s ahead of its reported reset timer.", cp.AgentName, cp.DisplayName)
				}
				if cp.RemainingPct != nil {
					msg = fmt.Sprintf("%s (%.0f%% remaining)", msg, *cp.RemainingPct)
				}

				alerts = append(alerts, AlertEvent{
					ID:         fmt.Sprintf("%d-%s-%s", now.UnixNano(), cp.AgentID, cg.Key),
					Timestamp:  now,
					Type:       alertType,
					Priority:   cg.Priority,
					FamilyKey:  cg.Key,
					FamilyName: cg.DisplayName,
					AgentID:    cp.AgentID,
					AgentName:  cp.AgentName,
					ModelID:    cp.ModelID,
					Title:      title,
					Message:    msg,
					EarlyReset: earlyReset,
				})
			}
		}
	}

	return alerts
}

// SendOSNotification dispatches a native desktop notification on macOS or Linux.
func SendOSNotification(alert AlertEvent) {
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf(`display notification %q with title %q subtitle "ai-quota-tracker (aiq)"`, alert.Message, alert.Title)
		_ = exec.Command("osascript", "-e", script).Run()
	case "linux":
		_ = exec.Command("notify-send", alert.Title, alert.Message).Run()
	}
}

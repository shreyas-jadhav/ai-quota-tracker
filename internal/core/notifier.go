package core

import (
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"time"
)

// DetectResetAlerts compares the previous and new dashboard snapshots and emits high-signal alerts
// for prioritized coding models:
//  1. Quota restored (EXHAUSTED -> AVAILABLE, including surprise early resets)
//  2. Quota window refreshed (remaining % jumped by >= 15 percentage points while already available)
//  3. Quota exhausted (AVAILABLE -> EXHAUSTED, suggesting the next best available option)
//  4. Low quota warning (crossed from > 15% down to <= 15% usable now)
func DetectResetAlerts(prev, curr *DashboardSnapshot) []AlertEvent {
	if prev == nil || curr == nil {
		return nil
	}

	prevProviderStatus := make(map[string]ModelQuota)
	for _, g := range prev.PriorityModels {
		for _, p := range g.Providers {
			prevProviderStatus[p.AgentID+":"+g.Key] = p
		}
	}

	var alerts []AlertEvent
	now := time.Now()

	bestAlt := ""
	if curr.Recommended != nil {
		name := curr.Recommended.FamilyName
		if name == "" {
			name = curr.Recommended.DisplayName
		}
		bestAlt = fmt.Sprintf(" Best ready now: %s via %s.", name, curr.Recommended.AgentName)
	}

	for _, cg := range curr.PriorityModels {
		if cg.Priority <= 0 {
			continue
		}

		for _, cp := range cg.Providers {
			pp, hadPrev := prevProviderStatus[cp.AgentID+":"+cg.Key]
			if !hadPrev {
				continue
			}

			// 1. EXHAUSTED -> AVAILABLE
			if pp.Status == StatusExhausted && cp.Status == StatusAvailable {
				earlyReset := false
				for _, w := range pp.Windows {
					if w.ResetsAt != nil && w.ResetsAt.After(now.Add(15*time.Minute)) {
						earlyReset = true
						break
					}
				}
				alertType := "quota_restored"
				title := fmt.Sprintf("[P%d] %s Ready Again", cg.Priority, cg.DisplayName)
				msg := fmt.Sprintf("%s now has quota available for %s.", cp.AgentName, cp.DisplayName)
				if earlyReset {
					alertType = "early_reset"
					title = fmt.Sprintf("Early Reset! [P%d] %s Ready", cg.Priority, cg.DisplayName)
					msg = fmt.Sprintf("%s restored %s ahead of its reset timer.", cp.AgentName, cp.DisplayName)
				}
				if cp.RemainingPct != nil {
					msg = fmt.Sprintf("%s (%.0f%% usable now)", msg, *cp.RemainingPct)
				}
				alerts = append(alerts, AlertEvent{
					ID:         fmt.Sprintf("%d-%s-%s-restored", now.UnixNano(), cp.AgentID, cg.Key),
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
				continue
			}

			// 2. AVAILABLE -> EXHAUSTED
			if pp.Status == StatusAvailable && cp.Status == StatusExhausted {
				title := fmt.Sprintf("[P%d] %s Limit Reached", cg.Priority, cg.DisplayName)
				msg := fmt.Sprintf("%s has 0%% usable quota for %s.%s", cp.AgentName, cp.DisplayName, bestAlt)
				alerts = append(alerts, AlertEvent{
					ID:         fmt.Sprintf("%d-%s-%s-exhausted", now.UnixNano(), cp.AgentID, cg.Key),
					Timestamp:  now,
					Type:       "quota_exhausted",
					Priority:   cg.Priority,
					FamilyKey:  cg.Key,
					FamilyName: cg.DisplayName,
					AgentID:    cp.AgentID,
					AgentName:  cp.AgentName,
					ModelID:    cp.ModelID,
					Title:      title,
					Message:    msg,
				})
				continue
			}

			// Percentage-based transitions when both snapshots have live percentages.
			if pp.Status == StatusAvailable && cp.Status == StatusAvailable &&
				pp.RemainingPct != nil && cp.RemainingPct != nil {
				prevPct := *pp.RemainingPct
				currPct := *cp.RemainingPct

				// 3. Window refreshed while still above 0% (e.g. 5-hour window reset from 30% -> 100%).
				if currPct-prevPct >= 15.0 {
					title := fmt.Sprintf("[P%d] %s Quota Refreshed", cg.Priority, cg.DisplayName)
					msg := fmt.Sprintf("%s %s jumped from %.0f%% to %.0f%% usable now.", cp.AgentName, cp.DisplayName, prevPct, currPct)
					alerts = append(alerts, AlertEvent{
						ID:         fmt.Sprintf("%d-%s-%s-refreshed", now.UnixNano(), cp.AgentID, cg.Key),
						Timestamp:  now,
						Type:       "quota_refreshed",
						Priority:   cg.Priority,
						FamilyKey:  cg.Key,
						FamilyName: cg.DisplayName,
						AgentID:    cp.AgentID,
						AgentName:  cp.AgentName,
						ModelID:    cp.ModelID,
						Title:      title,
						Message:    msg,
					})
					continue
				}

				// 4. Low quota warning when crossing below 15%.
				if prevPct > 15.0 && currPct <= 15.0 && math.Abs(prevPct-currPct) >= 1.0 {
					title := fmt.Sprintf("[P%d] %s Running Low (%.0f%%)", cg.Priority, cg.DisplayName, currPct)
					msg := fmt.Sprintf("%s has %.0f%% usable quota left for %s.%s", cp.AgentName, currPct, cp.DisplayName, bestAlt)
					alerts = append(alerts, AlertEvent{
						ID:         fmt.Sprintf("%d-%s-%s-low", now.UnixNano(), cp.AgentID, cg.Key),
						Timestamp:  now,
						Type:       "quota_low",
						Priority:   cg.Priority,
						FamilyKey:  cg.Key,
						FamilyName: cg.DisplayName,
						AgentID:    cp.AgentID,
						AgentName:  cp.AgentName,
						ModelID:    cp.ModelID,
						Title:      title,
						Message:    msg,
					})
				}
			}
		}
	}

	return alerts
}

// SendOSNotification dispatches a native desktop notification on macOS or Linux.
func SendOSNotification(alert AlertEvent) {
	switch runtime.GOOS {
	case "darwin":
		// The menu bar app owns native notifications when it is running and receives
		// the same alert over SSE. Avoid posting the same event twice from osascript.
		if exec.Command("pgrep", "-x", "AIQMenuBar").Run() == nil {
			return
		}
		script := fmt.Sprintf(`display notification %q with title %q subtitle "ai-quota-tracker (aiq)" sound name "Glass"`, alert.Message, alert.Title)
		_ = exec.Command("osascript", "-e", script).Run()
	case "linux":
		_ = exec.Command("notify-send", alert.Title, alert.Message).Run()
	}
}

package core

import (
	"fmt"
	"sort"
	"strings"
)

const (
	WindowSec5h      int64 = 5 * 3600
	WindowSecDaily   int64 = 24 * 3600
	WindowSecWeekly  int64 = 7 * 24 * 3600
	WindowSecMonthly int64 = 30 * 24 * 3600
)

// WindowLabelForSeconds converts a metering window length into a short human label.
func WindowLabelForSeconds(sec int64) string {
	switch {
	case sec <= 0:
		return "Limit"
	case sec%86400 == 0 && sec/86400 == 7:
		return "Weekly"
	case sec >= 28*86400 && sec <= 31*86400:
		return "Monthly"
	case sec%86400 == 0 && sec/86400 == 1:
		return "Daily"
	case sec%86400 == 0:
		return fmt.Sprintf("%d-day", sec/86400)
	case sec%3600 == 0:
		return fmt.Sprintf("%d-hour", sec/3600)
	default:
		return fmt.Sprintf("%d-min", sec/60)
	}
}

// windowSortKey returns the effective window length, inferring it from the label when unknown.
func windowSortKey(w QuotaWindow) int64 {
	if w.WindowSec > 0 {
		return w.WindowSec
	}
	l := strings.ToLower(w.Label)
	switch {
	case strings.Contains(l, "5h"), strings.Contains(l, "5-hour"), strings.Contains(l, "five hour"), strings.Contains(l, "session"):
		return WindowSec5h
	case strings.Contains(l, "daily"), strings.Contains(l, "day"):
		return WindowSecDaily
	case strings.Contains(l, "week"), strings.Contains(l, "7d"):
		return WindowSecWeekly
	case strings.Contains(l, "month"):
		return WindowSecMonthly
	}
	return WindowSecWeekly + 1
}

// SortWindows orders windows shortest-first so the "current" (5-hour) limit always shows before weekly/monthly ones.
func SortWindows(ws []QuotaWindow) []QuotaWindow {
	out := append([]QuotaWindow(nil), ws...)
	sort.SliceStable(out, func(i, j int) bool { return windowSortKey(out[i]) < windowSortKey(out[j]) })
	return out
}

// UsableNowPct is the quota that can actually be used right now: the tightest of all windows.
func UsableNowPct(ws []QuotaWindow) *float64 {
	var best *float64
	for _, w := range ws {
		if w.RemainingPct == nil {
			continue
		}
		if best == nil || *w.RemainingPct < *best {
			v := *w.RemainingPct
			best = &v
		}
	}
	return best
}

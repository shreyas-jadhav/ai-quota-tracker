package adapters

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/creack/pty"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

// Adapter extracts live usage and model availability directly from an installed coding tool.
type Adapter interface {
	ID() string
	Name() string
	Binary() string
	FetchLive(ctx context.Context) core.AgentSnapshot
	ProbeModel(ctx context.Context, modelID string) (core.Status, string, error)
}

// DefaultAdapters returns the core coding agent adapters tracked by aiu.
func DefaultAdapters() []Adapter {
	return []Adapter{
		NewAntigravityAdapter(),
		NewClaudeAdapter(),
		NewOpenCodeAdapter(),
		NewCodexAdapter(),
		NewKiloAdapter(),
	}
}

// DetectInstalledCatalogBinaries scans the host machine for all known CLI coding tools
// so the Tips engine only suggests installing tools the user doesn't already have.
func DetectInstalledCatalogBinaries() map[string]bool {
	found := make(map[string]bool)
	for _, entry := range core.KnownCodingTools() {
		for _, bin := range entry.Binaries {
			if FindBinary(bin) != "" {
				found[bin] = true
			}
		}
	}
	return found
}

// UserBinDirs returns common user-level CLI directories (including NVM Node bins)
// so background launchd/systemd daemons and GUI apps find tools and `#!/usr/bin/env node` interpreters reliably.
func UserBinDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := []string{
		"/opt/homebrew/bin",
		"/usr/local/bin",
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".opencode", "bin"),
		filepath.Join(home, ".claude", "local"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, ".cargo", "bin"),
	}
	if matches, err := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin")); err == nil {
		dirs = append(dirs, matches...)
	}
	return dirs
}

// EnsureRichPATH prepends missing user CLI directories to PATH for child subprocesses.
func EnsureRichPATH() {
	cur := os.Getenv("PATH")
	existing := make(map[string]bool)
	for _, p := range filepath.SplitList(cur) {
		existing[p] = true
	}
	var add []string
	for _, d := range UserBinDirs() {
		if existing[d] {
			continue
		}
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			add = append(add, d)
			existing[d] = true
		}
	}
	if len(add) > 0 {
		newPath := strings.Join(add, string(os.PathListSeparator))
		if cur != "" {
			newPath += string(os.PathListSeparator) + cur
		}
		_ = os.Setenv("PATH", newPath)
	}
}

// FindBinary locates an executable in PATH as well as common user-level CLI install directories
// so background launchd/systemd daemons find tools reliably.
func FindBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil && p != "" {
		return p
	}
	for _, dir := range UserBinDirs() {
		c := filepath.Join(dir, name)
		if info, err := os.Stat(c); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return c
		}
	}
	return ""
}

var ansiRegex = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07]*\x07|\x1b\][^\x1b]*\x1b\\|\r`)

// StripANSI removes terminal escape sequences, replacing cursor jumps with newlines so TUI frames parse cleanly.
func StripANSI(raw []byte) string {
	cleaned := ansiRegex.ReplaceAll(raw, []byte("\n"))
	return string(cleaned)
}

var durationPartRe = regexp.MustCompile(`(\d+)\s*([dhm])`)

// ParseHumanDuration parses strings like "4h 23m" or "3d 10h 32m" into a future reset timestamp.
func ParseHumanDuration(text string, base time.Time) *time.Time {
	matches := durationPartRe.FindAllStringSubmatch(strings.ToLower(text), -1)
	if len(matches) == 0 {
		return nil
	}
	var total time.Duration
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		switch m[2] {
		case "d":
			total += time.Duration(n) * 24 * time.Hour
		case "h":
			total += time.Duration(n) * time.Hour
		case "m":
			total += time.Duration(n) * time.Minute
		}
	}
	if total <= 0 {
		return nil
	}
	t := base.Add(total)
	return &t
}

// FormatDurationShort formats a remaining duration into compact "2h 18m" or "1d 4h".
func FormatDurationShort(until time.Time, now time.Time) string {
	d := until.Sub(now)
	if d <= 0 {
		return "now"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return strconv.Itoa(days) + "d " + strconv.Itoa(hours) + "h"
	}
	if hours > 0 {
		return strconv.Itoa(hours) + "h " + strconv.Itoa(mins) + "m"
	}
	return strconv.Itoa(mins) + "m"
}

// RunPTYSlashCommand launches an interactive CLI inside a hidden tall PTY, waits for readyMarker,
// types slashCmd, presses Enter, and returns the stripped output once doneMarker appears or timeout expires.
func RunPTYSlashCommand(
	ctx context.Context,
	binPath string,
	args []string,
	readyMarker string,
	slashCmd string,
	doneMarker string,
	waitAfterDone time.Duration,
) (string, error) {
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "NO_COLOR=1")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 120, Cols: 220})
	if err != nil {
		return "", err
	}
	defer func() {
		_ = ptmx.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	type chunk struct {
		data []byte
		err  error
	}
	ch := make(chan chunk, 64)
	go func() {
		buf := make([]byte, 16384)
		for {
			n, rerr := ptmx.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				ch <- chunk{data: cp}
			}
			if rerr != nil {
				ch <- chunk{err: rerr}
				return
			}
		}
	}()

	var raw []byte
	stage := 0
	var stageTime time.Time
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return StripANSI(raw), ctx.Err()
		case c := <-ch:
			if len(c.data) > 0 {
				raw = append(raw, c.data...)
			}
			if c.err != nil && stage >= 2 {
				return StripANSI(raw), nil
			}
		case <-ticker.C:
			text := StripANSI(raw)
			lower := strings.ToLower(text)
			// Bail early if interactive login prompt is detected.
			if strings.Contains(lower, "sign in") && strings.Contains(lower, "browser") ||
				strings.Contains(lower, "not logged in") ||
				strings.Contains(lower, "please log in") {
				return text, nil
			}

			switch stage {
			case 0:
				if readyMarker == "" || strings.Contains(text, readyMarker) {
					time.Sleep(250 * time.Millisecond)
					_, _ = ptmx.Write([]byte(slashCmd))
					stage = 1
					stageTime = time.Now()
				}
			case 1:
				if time.Since(stageTime) >= 550*time.Millisecond {
					_, _ = ptmx.Write([]byte("\r"))
					stage = 2
					stageTime = time.Now()
				}
			case 2:
				if doneMarker != "" && strings.Contains(text, doneMarker) && time.Since(stageTime) >= waitAfterDone {
					return text, nil
				}
				if time.Since(stageTime) >= 5*time.Second {
					return text, nil
				}
			}
		}
	}
}

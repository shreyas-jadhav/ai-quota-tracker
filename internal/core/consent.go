package core

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ConsentRecord stores the user's explicit agreement to run short model ping tests.
type ConsentRecord struct {
	PingTestAgreed bool      `json:"ping_test_agreed"`
	AgreedAt       time.Time `json:"agreed_at"`
}

// ConsentFilePath returns the path to consent.json without creating any directories.
func ConsentFilePath() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "aiq", "consent.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "aiq", "consent.json"), nil
}

// HasPingConsent reports whether the user has explicitly agreed to short ping tests.
func HasPingConsent() bool {
	if env := strings.TrimSpace(strings.ToLower(os.Getenv("AIQ_PING_CONSENT"))); env != "" {
		switch env {
		case "1", "true", "yes", "y":
			return true
		case "0", "false", "no", "n":
			return false
		}
	}
	p, err := ConsentFilePath()
	if err != nil {
		return false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	var rec ConsentRecord
	if json.Unmarshal(b, &rec) != nil {
		return false
	}
	return rec.PingTestAgreed
}

// SavePingConsent persists the user's ping-test consent. When agreed is false, no directory or file is created.
func SavePingConsent(agreed bool) error {
	p, err := ConsentFilePath()
	if err != nil {
		return err
	}
	if !agreed {
		_ = os.Remove(p)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	rec := ConsentRecord{
		PingTestAgreed: true,
		AgreedAt:       time.Now().UTC(),
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o600)
}

// PromptPingConsent asks the user interactively on out/in whether they agree to short ping tests.
// If declined or non-interactive EOF is reached, it returns false without writing anything to disk.
func PromptPingConsent(in io.Reader, out io.Writer) bool {
	fmt.Fprintln(out, "ai-quota-tracker (aiq) — Ping Test Consent")
	fmt.Fprintln(out, "──────────────────────────────────────────")
	fmt.Fprintln(out, "To verify that coding models actually exist on your account and are")
	fmt.Fprintln(out, "usable right now, aiq runs a very short ping test (a 1-word 'OK' probe).")
	fmt.Fprintln(out, "If you do not agree, aiq will exit immediately without running anything.")
	fmt.Fprint(out, "\nDo you agree to allow very short ping tests? [y/N]: ")

	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		fmt.Fprintln(out)
		return false
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

package server

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/store"
)

// DefaultDaemonURL is the local REST/SSE endpoint used by TUI, CLI, and macOS apps.
const DefaultDaemonURL = "http://127.0.0.1:7420"

// IsDaemonHealthy checks whether the local background daemon is reachable.
func IsDaemonHealthy(baseURL string) bool {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(baseURL + "/api/v1/health")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// EnsureDaemonRunning auto-starts `aiq daemon run` in the background if it isn't already running.
func EnsureDaemonRunning(baseURL string) error {
	if !core.HasPingConsent() {
		return fmt.Errorf("ping test consent has not been granted")
	}
	if IsDaemonHealthy(baseURL) {
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dataDir, err := store.DefaultDataDir()
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(dataDir, "daemon.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.Command(exe, "daemon", "run")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start background daemon: %w", err)
	}
	_ = cmd.Process.Release()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if IsDaemonHealthy(baseURL) {
			return nil
		}
		time.Sleep(120 * time.Millisecond)
	}
	return fmt.Errorf("daemon started but did not respond at %s", baseURL)
}

// InstallSystemService installs a user-level launchd agent (macOS) or systemd user service (Linux)
// so the 5-minute quota poller stays active across reboots.
func InstallSystemService(interval string, remote bool) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dataDir, err := store.DefaultDataDir()
	if err != nil {
		return "", err
	}

	switch runtime.GOOS {
	case "darwin":
		plistDir := filepath.Join(home, "Library", "LaunchAgents")
		if err := os.MkdirAll(plistDir, 0o755); err != nil {
			return "", err
		}
		plistPath := filepath.Join(plistDir, "com.aiq.daemon.plist")
		remoteArg := ""
		if remote {
			remoteArg = "\n    <string>--remote</string>"
		}
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.aiq.daemon</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
    <string>run</string>
    <string>--interval</string>
    <string>%s</string>%s
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`, exe, interval, remoteArg, filepath.Join(dataDir, "daemon.log"), filepath.Join(dataDir, "daemon.log"))
		if err := os.WriteFile(plistPath, []byte(plist), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("launchctl", "unload", plistPath).Run()
		if err := exec.Command("launchctl", "load", plistPath).Run(); err != nil {
			return plistPath, fmt.Errorf("wrote %s, launchctl load returned: %w", plistPath, err)
		}
		return plistPath, nil

	case "linux":
		unitDir := filepath.Join(home, ".config", "systemd", "user")
		if err := os.MkdirAll(unitDir, 0o755); err != nil {
			return "", err
		}
		unitPath := filepath.Join(unitDir, "aiq-daemon.service")
		remoteFlag := ""
		if remote {
			remoteFlag = " --remote"
		}
		unit := fmt.Sprintf(`[Unit]
Description=ai-quota-tracker (aiq) background quota poller
After=network.target

[Service]
ExecStart=%s daemon run --interval %s%s
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
`, exe, interval, remoteFlag)
		if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
			return "", err
		}
		_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		_ = exec.Command("systemctl", "--user", "enable", "--now", "aiq-daemon.service").Run()
		return unitPath, nil
	default:
		return "", fmt.Errorf("automatic service install not supported on %s", runtime.GOOS)
	}
}

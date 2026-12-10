package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPingConsentPersistenceAndRevoke(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("AIQ_PING_CONSENT", "")

	if HasPingConsent() {
		t.Fatal("consent should be absent initially")
	}
	if _, err := os.Stat(filepath.Join(configHome, "aiq")); !os.IsNotExist(err) {
		t.Fatalf("checking consent created its directory: %v", err)
	}
	if err := SavePingConsent(true); err != nil {
		t.Fatal(err)
	}
	if !HasPingConsent() {
		t.Fatal("saved consent was not read")
	}
	if err := SavePingConsent(false); err != nil {
		t.Fatal(err)
	}
	if HasPingConsent() {
		t.Fatal("revoked consent is still active")
	}
}

func TestPingConsentEnvironmentOverride(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AIQ_PING_CONSENT", "yes")
	if !HasPingConsent() {
		t.Fatal("explicit yes environment override should grant consent")
	}
	t.Setenv("AIQ_PING_CONSENT", "no")
	if HasPingConsent() {
		t.Fatal("explicit no environment override should deny consent")
	}
}

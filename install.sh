#!/usr/bin/env bash
set -euo pipefail

REPO="${AIQ_REPO:-shreyas-jadhav/ai-quota-tracker}"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
SHARE_DIR="${SHARE_DIR:-$HOME/.local/share/aiq}"

ask_ping_consent() {
  local env_choice="${AIQ_PING_CONSENT:-}"
  case "$(printf '%s' "$env_choice" | tr '[:upper:]' '[:lower:]')" in
    1|y|yes|true)
      return 0
      ;;
    0|n|no|false)
      echo "Ping test consent declined (AIQ_PING_CONSENT=${env_choice}). Nothing was installed or executed."
      exit 1
      ;;
  esac

  echo "ai-quota-tracker (aiq) — Ping Test Consent"
  echo "──────────────────────────────────────────"
  echo "To verify that coding models actually exist on your account and are"
  echo "usable right now, aiq runs a very short ping test (a 1-word 'OK' probe)."
  echo "If you do not agree, nothing will be installed or executed."
  echo ""

  local reply=""
  if [ -t 0 ]; then
    printf "Do you agree to allow very short ping tests? [y/N]: "
    IFS= read -r reply || reply=""
  elif ( : </dev/tty ) 2>/dev/null; then
    printf "Do you agree to allow very short ping tests? [y/N]: " >/dev/tty
    IFS= read -r reply </dev/tty || reply=""
  else
    echo "Non-interactive shell without AIQ_PING_CONSENT=yes. Nothing was installed or executed." >&2
    exit 1
  fi

  case "$(printf '%s' "$reply" | tr '[:upper:]' '[:lower:]')" in
    y|yes)
      return 0
      ;;
    *)
      echo "Ping test consent not granted. Nothing was installed or executed."
      exit 1
      ;;
  esac
}

# Gate before touching disk, network, or processes.
ask_ping_consent

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

mkdir -p "$INSTALL_DIR"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo ""
echo "Installing ai-quota-tracker (aiq) for ${OS}/${ARCH}..."

RELEASE_URL="https://github.com/${REPO}/releases/latest/download/aiq_${OS}_${ARCH}.tar.gz"
if curl -fsSL "$RELEASE_URL" -o "$TMP_DIR/aiq.tar.gz" 2>/dev/null; then
  tar -xzf "$TMP_DIR/aiq.tar.gz" -C "$TMP_DIR"
  install -m 0755 "$TMP_DIR/aiq" "$INSTALL_DIR/aiq"
  if [ -d "$TMP_DIR/apps/macos-menubar" ]; then
    mkdir -p "$SHARE_DIR/apps"
    rm -rf "$SHARE_DIR/apps/macos-menubar"
    cp -R "$TMP_DIR/apps/macos-menubar" "$SHARE_DIR/apps/macos-menubar"
  fi
else
  if ! command -v go >/dev/null 2>&1; then
    echo "No prebuilt release found yet and 'go' is not installed. Install Go (https://go.dev/dl/) and retry." >&2
    exit 1
  fi
  echo "Building static aiq binary from source..."
  git clone --depth 1 "https://github.com/${REPO}.git" "$TMP_DIR/src"
  (
    cd "$TMP_DIR/src"
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$INSTALL_DIR/aiq" ./cmd/aiq
    if [ "$OS" = "darwin" ] && [ -d "apps/macos-menubar" ]; then
      mkdir -p "$SHARE_DIR/apps"
      rm -rf "$SHARE_DIR/apps/macos-menubar"
      cp -R "apps/macos-menubar" "$SHARE_DIR/apps/macos-menubar"
    fi
  )
fi

"$INSTALL_DIR/aiq" consent grant >/dev/null

echo ""
echo "Installed aiq -> ${INSTALL_DIR}/aiq"
echo "Running initial short ping test..."
"$INSTALL_DIR/aiq" ping || true

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "Note: Add ${INSTALL_DIR} to your PATH: export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
esac
echo ""
echo "Get started:"
echo "  aiq                  # Open interactive TUI"
echo "  aiq status           # Quick quota summary"
echo "  aiq ping             # Run short model ping test anytime"
if [ "$OS" = "darwin" ]; then
  echo "  aiq menubar          # Launch floating macOS Menu Bar app"
fi
echo "  aiq daemon install   # Keep 5-minute background poller active across reboots"

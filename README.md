# ai-quota-tracker (`aiq`)

> **Efficiently exploit your quota from all your tools!**

When you use multiple AI coding agents, it’s easy to lose track of which models are available in which tool. You might hit a quota limit in one agent and miss that an equally strong—or better—model is ready to use in another.

`aiq` brings your options together in one live, ranked view. See the best model you can use right now and exactly which coding agent provides it, compare alternatives across tools, and launch your choice directly. It continuously polls usage across your tools, so unexpected quota refreshes show up as soon as they’re detected. Use the terminal UI, macOS menu bar app, or CLI, all backed by the same local daemon.

Use it to:

- **See your best option now:** models are ranked so the strongest available choice is easy to spot.
- **See where models are available:** compare the tools that provide each model.
- **Start right away:** launch the selected model in its provider directly from the interface.
- **Discover other free options:** find free models and tools you may not be using yet.
- **Catch quota refreshes:** continuous polling spots unexpected availability changes across your tools.

![Build](https://img.shields.io/badge/build-passing-brightgreen?style=flat-square) ![Go](https://img.shields.io/badge/Go-static%20binary-00ADD8?style=flat-square&logo=go) ![Platforms](https://img.shields.io/badge/macOS%20%7C%20Linux-supported-6E56CF?style=flat-square) [![License](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](LICENSE)

<a href="https://www.buymeacoffee.com/Shreyas" target="_blank">
  <img src="https://img.buymeacoffee.com/button-api/?text=Buy%20me%20a%20coffee&emoji=&slug=Shreyas&button_colour=FFDD00&font_colour=000000&font_family=Cookie&outline_colour=000000&coffee_colour=ffffff" alt="Buy Me A Coffee" height="50">
</a>

Supports Claude Code, Antigravity, Codex CLI, OpenCode, Kilo Code, and more.

<img src="screenshots/demo.gif" alt="aiq demo" width="560">

### Terminal UI

Browse ranked models, compare the tools that provide them, check quota, and launch directly from the keyboard.

<img src="screenshots/terminal-tui.png" alt="aiq terminal UI" width="900">

---

## Features

Models are ordered by the configured coding benchmark priorities, and can be customized with `aiq priority`. `aiq` reads status directly from each supported tool and displays availability, quota bars, and login state. It also provides launch and login commands, tool suggestions, and live probes for free models without a quota meter. A lightweight daemon refreshes data every five minutes and sends desktop notifications when a model becomes available.

### macOS menu bar app

See a model’s availability and remaining quota from the menu bar, then open it in Terminal with one click.

<img src="screenshots/macos-menubar.png" alt="aiq macOS menu bar app" width="520">

---

## Install

**One line (macOS and Linux):**

```bash
curl -fsSL https://raw.githubusercontent.com/shreyas-jadhav/ai-quota-tracker/main/install.sh | bash
```

**With Go:**

```bash
CGO_ENABLED=0 go install github.com/shreyas-jadhav/ai-quota-tracker/cmd/aiq@latest
```

**From source:**

```bash
git clone https://github.com/shreyas-jadhav/ai-quota-tracker.git
cd ai-quota-tracker
make install
```

## Quick start

```bash
aiq                     # open the terminal UI (starts the background daemon for you)
aiq status              # quick colored table, plus top tips
aiq menubar             # macOS: float the menu bar app
aiq daemon install      # keep the 5 minute poller running across reboots
```

## Commands

| Command | What it does |
| :--- | :--- |
| `aiq` | Open the interactive TUI |
| `aiq status` | Models ranked by benchmark with the tools that provide them (`--by-tool`, `--live`, `--json`) |
| `aiq tips` | Free and no-login tools worth installing, with install commands |
| `aiq priority list / set / reset` | View, edit, or reset the model ranking |
| `aiq probe <agent> <model>` | One token live availability check |
| `aiq login <agent>` | Log in to a tool and refresh its quota |
| `aiq menubar [start / stop / build]` | Manage the macOS menu bar app |
| `aiq pair` | QR code and token to connect another UI (web, mobile) |
| `aiq daemon run / install / status` | Manage the background poller |

## TUI keys

| Key | Action |
| :--- | :--- |
| `j` `k` / arrows | Move selection |
| `h` `l` | Switch between the model list and the providing tools |
| `Enter` | Launch the selected tool with that model (or log in if needed) |
| `e` | Edit priority (`J` `K` move, `1` to `9` set rank, `0` clear, `b` benchmark order) |
| `t` | Open Tips and free tools (`Enter` install, `c` copy command) |
| `p` | Probe a free model for real availability |
| `L` | Log in to a tool that needs it |
| `Tab` | Cycle views: Top Models, By Tool, Tips |
| `r` / `q` | Refresh now / quit |

## Supported tools

| Tool | Free without login | Free account tier | Install |
| :--- | :---: | :---: | :--- |
| OpenCode | Yes | Yes | `npm install -g opencode-ai` |
| Kilo Code CLI | Yes | Yes | `npm install -g @kilocode/cli` |
| Ollama (local models) | Yes | Yes | `brew install ollama && ollama pull qwen2.5-coder` |
| OpenAI Codex CLI | No | Yes | `npm install -g @openai/codex` |
| GitHub Copilot CLI | No | Yes | `npm install -g @github/copilot` |
| Cursor Agent CLI | No | Yes | `curl https://cursor.com/install -fsS \| bash` |
| Google Antigravity | No | Yes | `curl -fsSL https://antigravity.google/install.sh \| bash` |
| Claude Code | No | Paid | `curl -fsSL https://claude.ai/install.sh \| bash` |

`aiq` is a new project, and contributions can help make it more useful for everyone. Please contribute bug reports, ideas, documentation, or support for more coding agents to improve the experience for others. See [CONTRIBUTING.md](CONTRIBUTING.md) to get started.

---

## Support

If `aiq` is useful, [⭐ star the project on GitHub](https://github.com/shreyas-jadhav/ai-quota-tracker/stargazers) to help others discover it.

## License

MIT, see [LICENSE](LICENSE).

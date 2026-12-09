# ai-quota-tracker (`aiq`)

> **Know which AI coding model is ready before you start.**

When you work across multiple AI coding agents, it’s hard to keep track of which accounts are signed in, which models still have quota, and when a limit will reset. You end up checking tools one by one or starting a session only to discover you can’t use the model you wanted.

`aiq` gives you one live view of your AI coding options. It checks your installed tools, ranks available models, shows quota and login status, and gives you the exact command to start coding with your best option. A shared local daemon keeps the terminal UI, macOS menu bar app, and CLI up to date, and can notify you when an exhausted model becomes available again.

Use it to:

- **Pick your next model quickly:** see which top ranked models are available across your tools.
- **Avoid dead ends:** check quota and login status before starting a session.
- **Switch with less friction:** launch a model or run its login command directly from the interface.
- **Catch quota resets:** get a desktop notification when a model becomes available again.
- **Find more options:** discover supported tools that can unlock models or free usage you don’t currently have.

![Build](https://img.shields.io/badge/build-passing-brightgreen?style=flat-square) ![Go](https://img.shields.io/badge/Go-static%20binary-00ADD8?style=flat-square&logo=go) ![Platforms](https://img.shields.io/badge/macOS%20%7C%20Linux-supported-6E56CF?style=flat-square) [![License](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](LICENSE)

Using several AI coding agents makes it easy to lose track of account logins, model limits, and reset times. Checking each tool manually slows you down, and choosing the wrong one can mean hitting a quota wall just as you start a task.

`aiq` brings your options together: it checks supported tools for live availability, ranks models, shows quota and login status, and lets you launch the model you choose. Its background poller can notify you when a model becomes available again. Use the terminal UI, macOS menu bar app, or CLI, all backed by the same local daemon.

- **Choose confidently:** compare ranked models and their availability across tools.
- **Skip quota surprises:** see current usage and login status before launching.
- **Get coding faster:** launch a model or run its login command from the interface.
- **Find another route:** discover tools and free tiers that provide more model options.
- **Catch resets automatically:** receive desktop alerts when exhausted models return.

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

Adding another tool takes one small Go file. See [CONTRIBUTING.md](CONTRIBUTING.md).

---

## Support

If `aiq` is useful, [⭐ star the project on GitHub](https://github.com/shreyas-jadhav/ai-quota-tracker/stargazers) to help others discover it.

<a href="https://www.buymeacoffee.com/Shreyas" target="_blank">
  <img src="https://img.buymeacoffee.com/button-api/?text=Buy%20me%20a%20coffee&emoji=&slug=Shreyas&button_colour=FFDD00&font_colour=000000&font_family=Cookie&outline_colour=000000&coffee_colour=ffffff" alt="Buy Me A Coffee" height="50">
</a>

## License

MIT, see [LICENSE](LICENSE).

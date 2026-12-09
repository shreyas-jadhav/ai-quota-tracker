<div align="center">

# ai-quota-tracker (`aiq`)

**Stop guessing which AI coding tool is ready.**

When you work across multiple AI coding agents, it’s hard to keep track of which accounts are signed in, which models still have quota, and when a limit will reset. You end up checking tools one by one or starting a session only to discover you can’t use the model you wanted.

`aiq` gives you one live view of your AI coding options. It checks your installed tools, ranks available models, shows quota and login status, and gives you the exact command to start coding with your best option. A shared local daemon keeps the terminal UI, macOS menu bar app, and CLI up to date, and can notify you when an exhausted model becomes available again.

Use it to:

- **Pick your next model quickly:** see which top ranked models are available across your tools.
- **Avoid dead ends:** check quota and login status before starting a session.
- **Switch with less friction:** launch a model or run its login command directly from the interface.
- **Catch quota resets:** get a desktop notification when a model becomes available again.
- **Find more options:** discover supported tools that can unlock models or free usage you don’t currently have.

<p>
  <a href="https://github.com/shreyas-jadhav/ai-quota-tracker/actions"><img src="https://img.shields.io/badge/build-passing-brightgreen?style=flat-square" alt="Build"></a>
  <img src="https://img.shields.io/badge/Go-static%20binary-00ADD8?style=flat-square&logo=go" alt="Go">
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux-supported-6E56CF?style=flat-square" alt="Platforms">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="MIT"></a>
</p>

<a href="https://www.buymeacoffee.com/Shreyas" target="_blank">
  <img src="https://img.buymeacoffee.com/button-api/?text=Buy%20me%20a%20coffee&emoji=&slug=Shreyas&button_colour=FFDD00&font_colour=000000&font_family=Cookie&outline_colour=000000&coffee_colour=ffffff" alt="Buy Me A Coffee" height="42">
</a>

<p><strong>Live quota</strong> · <strong>Ranked model choices</strong> · <strong>Quick launch</strong> · <strong>Reset alerts</strong></p>

Works with Claude Code, Antigravity, Codex CLI, OpenCode, Kilo Code, and more. Available as a terminal UI, macOS menu bar app, and CLI.

<br>

<img src="screenshots/demo.gif" alt="aiq demo" width="560">

<p><a href="https://github.com/shreyas-jadhav/ai-quota-tracker/stargazers">⭐ If aiq saves you time, give it a star on GitHub</a></p>

</div>

---

## Features

`aiq` tracks AI coding agent availability and quota across Claude Code, Antigravity, Codex CLI, OpenCode, Kilo Code, and other supported tools. It ranks models by coding benchmarks and shows where each model is available.

- Live quota and login status, gathered directly from each tool
- Color coded availability and quota bars
- Ready to run model launch and login commands
- Suggestions for tools that provide access to more top models
- Background quota checks and desktop notifications when models become available
- Terminal UI, macOS menu bar app, and CLI backed by a shared local daemon
- Custom model ranking and benchmark based defaults

### Sorted by the best coding models, from current benchmarks

Models are ranked using the latest coding benchmarks (SWE-bench Pro, Terminal-Bench, LiveCodeBench), so the model you most want to use is always at the top, and every tool that can serve it is listed underneath.

| Rank | Model family | Why it ranks here |
| :--- | :--- | :--- |
| P1 | Claude Opus / Fable | Leads SWE-bench Pro and Terminal-Bench |
| P2 | GPT-6 / GPT-5 / Codex | Co-leader on agentic coding |
| P3 | Gemini 4 Neon | Top tier Terminal-Bench, huge context |
| P4 | Gemini 4 Carbon / Argon | Efficient, strong at multimodal debugging |
| P5 | DeepSeek V4 | LiveCodeBench leader, best free open-weight option |
| P6 | Claude Sonnet | Fast daily driver |
| P7 | Qwen Coder / GLM / Kimi | Top open-weight coders |
| P8 | Gemini 4 Hydrogen / Flash | Fast baseline tier |

You can reorder this list any time (press `e` in the TUI, or `aiq priority set <key> <rank>`), and reset to the benchmark order with one key (`b`) or `aiq priority reset`.

### Live data pulled from inside each tool

No guessing from logs. `aiq` asks each tool directly: its quota endpoint, its own `/usage` or `/status` command, or its model list. For free models with no meter, you can send a one token probe to see a real `200 OK` versus a `429 Retry-After`.

### Color coded at a glance

Green means available, amber means low or login needed, red means exhausted. Every model and tool shows exactly one of three plain statuses: **AVAILABLE**, **EXHAUSTED**, or **NOT_LOGGED_IN**. Quota bars change color as they drain.

### Launch commands, ready to go

Every model comes with the exact command to start it (for example `agy --model claude-opus-5-5-high`). Press `Enter` in the TUI to launch it in your current directory, or hit **Open in Terminal** in the menu bar app. Tools that need a login show the login command instead, and one key runs it.

### Tips that grow your quota

`aiq` notices which tools you have not installed or logged into, and suggests the ones that unlock more top models, with the exact install command. Tools that offer **free usage without any login** are surfaced first.

### Never miss an early reset

A lightweight background daemon re-checks every 5 minutes. When a top ranked model flips from exhausted to available (even if the tool said "resets in 2 days"), you get a native desktop notification.

### Terminal UI, menu bar app, and plain CLI

Use whichever you like. They all read from the same local daemon.

---

## Screenshots

### Terminal UI

Benchmark ranked models on the left, every tool providing the selected model on the right, with color coded status, quota bars, the launch command, and tips at the bottom.

<img src="screenshots/terminal-tui.png" alt="aiq terminal UI" width="900">

### macOS menu bar app

Always visible in your menu bar (for example `Opus · 100%`). Click to see the best model to use right now, its remaining quota, and a one click **Open in Terminal** button.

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

If `aiq` saves you time, a star helps others find it, and a coffee keeps it going.

<a href="https://www.buymeacoffee.com/Shreyas" target="_blank">
  <img src="https://img.buymeacoffee.com/button-api/?text=Buy%20me%20a%20coffee&emoji=&slug=Shreyas&button_colour=FFDD00&font_colour=000000&font_family=Cookie&outline_colour=000000&coffee_colour=ffffff" alt="Buy Me A Coffee" height="50">
</a>

## License

MIT, see [LICENSE](LICENSE).

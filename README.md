<div align="center">

# ⚡ `ai-quota-tracker` (`aiq`)

**Stop guessing which AI coding agent has quota left — or missing surprise early resets.**

Track **live** model availability and subscription pools across **Claude Code**, **Google Antigravity**, **OpenAI Codex CLI**, **OpenCode**, and **Kilo Code** — ranked by **Coding Benchmarks** first, powered by a lightweight **5-minute background daemon**, with an interactive **Terminal TUI**, a **macOS Liquid Glass Menu Bar app**, and a **UI-agnostic REST + SSE API**.

<p>
  <a href="https://github.com/shreyasjadhav/ai-quota-tracker/actions"><img src="https://img.shields.io/badge/build-passing-brightgreen?style=flat-square" alt="Build Status"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-CGO__ENABLED%3D0-00ADD8?style=flat-square&logo=go" alt="Pure Go Static Binary"></a>
  <img src="https://img.shields.io/badge/macOS-Liquid%20Glass%20Menu%20Bar-000000?style=flat-square&logo=apple" alt="macOS Liquid Glass">
  <img src="https://img.shields.io/badge/Linux%20%26%20macOS-TUI%20%2B%20Daemon-6E56CF?style=flat-square" alt="Cross Platform">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="MIT License"></a>
</p>

<p>
  <a href="https://www.buymeacoffee.com/Shreyas" target="_blank">
    <img src="https://img.buymeacoffee.com/button-api/?text=Buy%20me%20a%20coffee&emoji=&slug=Shreyas&button_colour=FFDD00&font_colour=000000&font_family=Cookie&outline_colour=000000&coffee_colour=ffffff" alt="Buy Me A Coffee" height="42">
  </a>
</p>

[Installation](#-installation) •
[Why `aiq`?](#-why-aiq) •
[TUI & macOS Menu Bar](#-interfaces) •
[Free No-Login Tools](#-built-in-free--no-login-tool-discovery) •
[Architecture & API](#-pluggable-multi-ui-architecture)

</div>

---

## 💡 Why `aiq`?

Most developers now have **3–5 AI coding agents** installed (`claude`, `agy`, `codex`, `opencode`, `kilo`, `copilot`, `cursor-agent`) and switch whenever one hits a 5-hour or weekly limit.

Without `aiq`, rotating tools means opening each CLI manually just to remember:
- *"Did my 5-hour Claude Opus or Gemini Neon pool come back yet?"*
- *"Which installed tool still has quota for a top coding model right now?"*
- *"Did a tool that claimed 'resets in 2 days' quietly restore my quota an hour later?"*

**`aiq` fixes all of this automatically:**

1. **100% Live Extraction From Each Tool (Zero Stale Log Guessing):** Queries official OAuth/HTTP quota endpoints and documented tool commands (`/usage`, `/status`, `models`), plus on-demand 1-token `[p]` probes for free cloud models.
2. **Model-Priority-First (Seeded by Coding Benchmarks):** Ranks top coding models by **SWE-bench Pro**, **Terminal-Bench 4.1**, and **LiveCodeBench** (`P1: Claude Opus / Fable`, `P2: GPT-6 / GPT-5 / Codex`, `P3: Gemini 4 Neon`, `P4: Gemini 4 Carbon / Argon`, `P5: DeepSeek V4`, `P6: Claude Sonnet`) and shows which installed tools provide each model right now. Reorder priorities anytime (`[e]`).
3. **Catch Surprise Early Resets (5-Minute Background Poller):** Coding tools frequently top up or reset rolling pools hours before their advertised timestamp. `aiq`'s lightweight background daemon checks every 5 minutes and fires a **native macOS / Linux notification** the moment a top priority model flips back to `AVAILABLE`.
4. **Three Zero-Jargon Statuses Only:** Every model and tool reports **`AVAILABLE`**, **`EXHAUSTED`**, or **`NOT_LOGGED_IN`**.
5. **Built-In Free & No-Login Tool Discovery (`aiq tips`):** Suggests coding tools you haven't installed yet — highlighting tools that give **FREE usage with zero login** alongside exact 1-line install commands.

---

## 🚀 Installation

### Option 1: One-Line Installer (macOS & Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/shreyasjadhav/ai-quota-tracker/main/install.sh | bash
```

### Option 2: Install with Go (`CGO_ENABLED=0` pure static binary)

```bash
CGO_ENABLED=0 go install github.com/shreyasjadhav/ai-quota-tracker/cmd/aiq@latest
```

### Option 3: Build from Source (+ macOS Liquid Glass Menu Bar App)

```bash
git clone https://github.com/shreyasjadhav/ai-quota-tracker.git
cd ai-quota-tracker
make install

# Launch the interactive Terminal TUI (auto-starts the background daemon)
aiq

# (macOS) Float the native SwiftUI Liquid Glass widget in your top menu bar
aiq menubar

# Keep the 5-minute poller & early-reset notifications active across reboots
aiq daemon install --interval 5m
```

---

## 🖥️ Interfaces

Every UI below is a **100% decoupled thin client** over the local `aiq` daemon's REST + SSE API (`/api/v1`).

### 1. Interactive Terminal TUI (`aiq`)

Run `aiq` to browse benchmark-ranked models on the left, live providing tools & fuel bars on the right, edit model priority in-place (`[e]`), probe free models (`[p]`), or press **`Enter`** to launch the selected agent (`agy --model ...`, `claude --model ...`, `opencode -m ...`) directly in your current working directory.

```text
┌────────────────────────────────────────────────────────────────────────────────────────┐
│ aiq · ai-quota-tracker   [1: Top Models (Priority)]  2: By Tool  3: Tips & Free (6)    │
│ Best Now: [P1] Claude Opus / Fable via Antigravity (100% left)   Daemon: ● 5m · 12s    │
├────────────────────────────────────────┬───────────────────────────────────────────────┤
│ TOP MODELS BY PRIORITY  ([e] Edit)     │ TOOLS PROVIDING: [P1] CLAUDE OPUS / FABLE     │
│ ────────────────────────────────────── │ Benchmark: #1 SWE-bench Pro & Terminal-Bench  │
│ ▸ [P1] Claude Opus / Fable   AVAILABLE │ ───────────────────────────────────────────── │
│        Antigravity 100% · Claude (0%)  │ ▸ Antigravity     AVAILABLE                   │
│   [P2] GPT-6 / GPT-5 / Codex NOT_LOG.. │     Model : Claude Opus 5.5 (High)            │
│        Codex CLI (login)               │     Weekly      [██████████████] 100.0% · 6d  │
│   [P3] Gemini 4 Neon         AVAILABLE │                                               │
│        Antigravity 87%                 │   Claude Code     EXHAUSTED                   │
│   [P4] Gemini 4 Carbon / Arg AVAILABLE │     Model : Claude Opus (opus)                │
│        Antigravity 87%                 │     5h Rolling  [░░░░░░░░░░░░░░]   0.0% · 1h  │
│   [P5] DeepSeek V4 Coding    AVAILABLE │ ───────────────────────────────────────────── │
│        OpenCode                        │ LAUNCH ([Enter]): $ agy --model claude-opus…  │
├────────────────────────────────────────┴───────────────────────────────────────────────┤
│ TIPS — GET MORE FREE & TOP BENCHMARK MODELS  ([t] Open Full Tips & One-Key Install)    │
│  [FREE · NO LOGIN]  Download Kilo Code CLI for FREE usage   $ npm i -g @kilocode/cli   │
│  [FREE TIER]        Install OpenAI Codex CLI ($0 Free tier) $ npm i -g @openai/codex   │
└────────────────────────────────────────────────────────────────────────────────────────┘
```

#### TUI Keyboard Shortcuts

| Key | Action |
| :--- | :--- |
| `j` / `k` or `↑` / `↓` | Navigate models, providing tools, or tips |
| `h` / `l` or `←` / `→` | Switch focus between Priority Models list and Providing Tools pane |
| `Enter` | Launch selected coding agent + `--model <id>` in current directory (or run interactive login/install) |
| `e` | **Edit Priority Mode** inside the list (`J`/`K` move, `1`–`9` set exact `P#`, `0` clear, `b` benchmark reset) |
| `t` | Open **Tips & Free Tools** tab (`Enter`/`i` install or login now, `c` copy command) |
| `p` | Send a live 1-token availability probe (verifies `200 OK` vs `429 Retry-After` on free models) |
| `L` | Authenticate any `NOT_LOGGED_IN` tool interactively and auto-refresh its live quota |
| `Tab` | Cycle views: **Top Models (Priority)** → **By Tool** → **Tips & Free Tools** |
| `r` / `q` | Force immediate live poll (`r`) / Quit TUI (`q`, background daemon continues polling) |

---

### 2. Native macOS Liquid Glass Menu Bar App (`aiq menubar`)

Built with native SwiftUI **Liquid Glass** (`GlassEffectContainer`, `.glassEffect`, `.buttonStyle(.glass)`, `.buttonStyle(.glassProminent)`, and concentric continuous geometry):
- Always floats in your macOS top menu bar (e.g. **`Opus · 100%`**, zero Dock icon via `LSUIElement`).
- **Hero Spotlight Card** with circular quota ring and 1-click **`Open in Terminal`**.
- Side-by-side `5h` and `Weekly` fuel gauges, inline priority reordering, 1-click free model probing, and 1-click tool installers.

```bash
aiq menubar          # Build & launch floating macOS Menu Bar widget
aiq menubar stop     # Quit floating Menu Bar widget
```

---

### 3. Fast One-Shot CLI (`aiq status`, `aiq tips`, `aiq pair`)

```bash
aiq status              # Instant Model-Priority-First table + top free/install tips
aiq status --by-tool    # Group by installed coding agent
aiq status --live       # Force fresh live poll across all agents before printing
aiq status --json       # Machine-readable JSON for tmux, SketchyBar, Waybar, or Raycast
aiq tips                # Full catalog of free no-login & free-tier tools + install commands
aiq priority reset      # Reset model rankings to current coding benchmark defaults
aiq pair                # Render terminal QR code & Bearer token to pair Web / Mobile UIs
```

---

## 🎁 Built-In Free & No-Login Tool Discovery

`aiq` automatically detects which coding CLIs are missing or logged out on your machine and shows how to unlock extra quota — prioritizing **free no-login** and **$0 free-account** tools:

| Coding Agent | Free Without Login? | Free Account Tier? | Top Benchmark Models Unlocked | Install Command |
| :--- | :---: | :---: | :--- | :--- |
| **OpenCode** (`opencode`) | ✅ **Yes** | ✅ Yes | DeepSeek V4.1, MiMo-V2.6, Muse Ember, Nemotron | `npm install -g opencode-ai` |
| **Kilo Code CLI** (`kilo`) | ✅ **Yes** *(Auto-Free)* | ✅ Yes | DeepSeek V4, Qwen Coder, GLM-5 | `npm install -g @kilocode/cli` |
| **Ollama + Local Agent** | ✅ **Yes** *(Offline)* | ✅ Yes | Qwen Coder, DeepSeek Coder (Unlimited Local) | `brew install ollama && ollama pull qwen2.5-coder` |
| **OpenAI Codex CLI** (`codex`) | — | ✅ **$0 ChatGPT Free** | GPT-6 / GPT-5 / Codex (`P2`) | `npm install -g @openai/codex` |
| **GitHub Copilot CLI** (`copilot`) | — | ✅ **Copilot Free** | Claude Fable / Sonnet, GPT-6 / GPT-5 | `npm install -g @github/copilot` |
| **Cursor Agent CLI** (`cursor-agent`) | — | ✅ **Cursor Free** | Claude Opus / Sonnet, GPT-6 / GPT-5, Gemini 4 | `curl https://cursor.com/install -fsS \| bash` |
| **Google Antigravity** (`agy`) | — | ✅ **$0 Individual** | Claude Opus 5.5 (`P1`), Gemini 4 Neon/Carbon/Hydrogen | `curl -fsSL https://antigravity.google/install.sh \| bash` |
| **Claude Code** (`claude`) | — | Pro / Max / API | Claude Opus (`P1`), Claude Sonnet (`P6`) | `curl -fsSL https://claude.ai/install.sh \| bash` |

---

## 🧩 Pluggable Multi-UI Architecture

`aiq` strictly separates live quota extraction from presentation so **Web dashboards**, **iOS / Android companion apps** (paired over LAN / Tailscale via `aiq pair`), and **desktop widgets** all plug into the same daemon without duplicating a single line of adapter logic:

```mermaid
flowchart LR
    subgraph Agents["Installed Coding Agents"]
        AGY["Antigravity (agy)"]
        CC["Claude Code (claude)"]
        CX["Codex CLI (codex)"]
        OC["OpenCode (opencode/*)"]
        KL["Kilo Code (kilo)"]
    end

    subgraph Daemon["aiq daemon (5-Minute Background Poller)"]
        Adapters["Live Quota Adapters\n1. HTTP OAuth/Catalog API\n2. Hidden PTY /usage Fallback\n3. 1-Token Live Probe"]
        Engine["Benchmark Priority &\nEarly-Reset Alert Engine"]
        DB[("Pure-Go SQLite\nPriorities + 7d History")]
        API["REST + SSE Server (/api/v1)\n127.0.0.1 + --remote QR Auth"]
    end

    subgraph UIs["100% Decoupled Thin UIs"]
        TUI["aiq Terminal TUI\n(Bubble Tea)"]
        MAC["macOS Liquid Glass\nMenu Bar App (SwiftUI)"]
        CLI["aiq status / tips\n(CLI & JSON)"]
        WEB["Web & Mobile Apps\n(Pair via `aiq pair`)"]
    end

    Agents <-->|"Live HTTP / PTY"| Adapters
    Adapters --> Engine
    Engine <--> DB
    Engine --> API
    API <-->|"REST + SSE"| TUI
    API <-->|"REST + SSE"| MAC
    API <-->|"REST"| CLI
    API <-->|"Bearer + SSE"| WEB
```

See [`api/openapi.yaml`](api/openapi.yaml) for the complete REST + SSE schema (`/api/v1/snapshot`, `/api/v1/events`, `/api/v1/refresh`, `/api/v1/probe`, `/api/v1/priorities`, `/api/v1/tips`, `/api/v1/history`).

---

## 🤝 Contributing

Want to add an adapter for another coding agent or build a Web / iOS / Linux tray UI on top of `/api/v1`? Check out **[CONTRIBUTING.md](CONTRIBUTING.md)** — adding a new agent adapter takes ~60 lines of Go.

---

## ☕ Support the Project

If `ai-quota-tracker` (`aiq`) saves you time rotating coding agents and catching quota resets, consider starring the repo ⭐ and buying me a coffee!

<a href="https://www.buymeacoffee.com/Shreyas" target="_blank">
  <img src="https://img.buymeacoffee.com/button-api/?text=Buy%20me%20a%20coffee&emoji=&slug=Shreyas&button_colour=FFDD00&font_colour=000000&font_family=Cookie&outline_colour=000000&coffee_colour=ffffff" alt="Buy Me A Coffee" height="50">
</a>

<!-- Web / Docs Page Embed Widget:
<script type="text/javascript" src="https://cdnjs.buymeacoffee.com/1.0.0/button.prod.min.js" data-name="bmc-button" data-slug="Shreyas" data-color="#FFDD00" data-emoji="" data-font="Cookie" data-text="Buy me a coffee" data-outline-color="#000000" data-font-color="#000000" data-coffee-color="#ffffff"></script>
-->

## 📄 License

MIT © [Shreyas Jadhav](LICENSE)

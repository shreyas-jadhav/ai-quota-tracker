package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/adapters"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/client"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/server"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/store"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/tui"
)

func main() {
	adapters.EnsureRichPATH()

	if len(os.Args) < 2 {
		ensurePingConsentOrExit()
		runTUI()
		return
	}

	switch os.Args[1] {
	case "tui":
		ensurePingConsentOrExit()
		runTUI()
	case "status", "st":
		ensurePingConsentOrExit()
		runStatus(os.Args[2:])
	case "tips":
		ensurePingConsentOrExit()
		runTips()
	case "priority", "prio":
		ensurePingConsentOrExit()
		runPriorityCmd(os.Args[2:])
	case "ping", "probe":
		ensurePingConsentOrExit()
		runPing(os.Args[2:])
	case "consent":
		runConsentCmd(os.Args[2:])
	case "login":
		ensurePingConsentOrExit()
		runLogin(os.Args[2:])
	case "pair":
		ensurePingConsentOrExit()
		runPair(os.Args[2:])
	case "menubar":
		runMenuBarCmd(os.Args[2:])
	case "daemon":
		runDaemonCmd(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func ensurePingConsentOrExit() {
	if core.HasPingConsent() {
		return
	}
	if !core.PromptPingConsent(os.Stdin, os.Stderr) {
		fmt.Fprintln(os.Stderr, "Ping test consent declined. Exiting without running anything.")
		os.Exit(1)
	}
	if err := core.SavePingConsent(true); err != nil {
		fmt.Fprintf(os.Stderr, "failed to save consent: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "Consent saved.")
}

func printUsage() {
	fmt.Println(`aiq - Live Coding Agent Quota & Model Availability Tracker

USAGE:
  aiq                         Open interactive Model-Priority-First TUI
  aiq status [flags]          Print current model & tool availability + top tips
  aiq ping [agent] [model]    Run a very short 1-word live ping test to verify models
  aiq tips                    List free no-login & free-tier coding tools + install commands
  aiq priority <list|set|reset>
                              View, edit, or reset priorities to coding benchmark defaults
  aiq login <agent>           Authenticate an installed coding tool and refresh quota
  aiq pair [--port 7420]      Display QR code & token to pair Web / Mobile / macOS UIs
  aiq menubar [start|stop|build]
                              Launch or manage the native floating macOS Menu Bar app
  aiq daemon <run|install|status>
                              Manage the 5-minute background polling daemon
  aiq consent <status|grant|revoke>
                              View or update ping-test consent

STATUS FLAGS:
  --by-tool                   Group output by coding tool instead of model priority
  --live                      Force an immediate live poll before printing
  --json                      Output full UI-agnostic JSON snapshot`)
}

func apiBaseURL() string {
	if u := os.Getenv("AIQ_DAEMON_URL"); u != "" {
		return u
	}
	return server.DefaultDaemonURL
}

func mustConnectClient() *client.Client {
	base := apiBaseURL()
	if base == server.DefaultDaemonURL {
		if err := server.EnsureDaemonRunning(base); err != nil {
			fmt.Fprintf(os.Stderr, "warning: %v\n", err)
		}
	}
	return client.New(base, os.Getenv("AIQ_TOKEN"))
}

func runTUI() {
	api := mustConnectClient()
	res, err := tui.Run(api)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tui error: %v\n", err)
		os.Exit(1)
	}
	if len(res.ExecArgs) > 0 {
		bin := adapters.FindBinary(res.ExecArgs[0])
		if bin == "" {
			fmt.Fprintf(os.Stderr, "binary not found: %s\n", res.ExecArgs[0])
			os.Exit(1)
		}
		if err := syscall.Exec(bin, res.ExecArgs, os.Environ()); err != nil {
			fmt.Fprintf(os.Stderr, "exec failed: %v\n", err)
			os.Exit(1)
		}
	}
}

func runStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	byTool := fs.Bool("by-tool", false, "Group output by tool instead of model priority")
	live := fs.Bool("live", false, "Force an immediate live refresh")
	asJSON := fs.Bool("json", false, "Output raw JSON snapshot")
	_ = fs.Parse(args)

	api := mustConnectClient()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var snap core.DashboardSnapshot
	var err error
	if *live {
		snap, err = api.Refresh(ctx, "")
	} else {
		snap, err = api.GetSnapshot(ctx)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error fetching status: %v\n", err)
		os.Exit(1)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(snap)
		return
	}

	if snap.Recommended != nil {
		pTag := ""
		if snap.RecommendedPriority > 0 {
			pTag = colorize(fmt.Sprintf("[P%d] ", snap.RecommendedPriority), "36;1")
		}
		pct := ""
		if snap.Recommended.RemainingPct != nil {
			pct = colorize(fmt.Sprintf(" (%.1f%% left)", *snap.Recommended.RemainingPct), pctColorCode(*snap.Recommended.RemainingPct))
		}
		launch := ""
		if len(snap.Recommended.LaunchCommand) > 0 {
			launch = "  →  " + colorize("$ "+strings.Join(snap.Recommended.LaunchCommand, " "), "32;1")
		}
		fmt.Printf("%s %s%s via %s%s%s\n\n",
			colorize("BEST NOW:", "1"),
			pTag,
			colorize(snap.Recommended.FamilyName, "1"),
			colorize(snap.Recommended.AgentName, "1"),
			pct,
			launch,
		)
	}

	if *byTool {
		fmt.Printf("%-14s %-15s %-28s %s\n", "TOOL", "STATUS", "QUOTA / ACCOUNT", "MODELS")
		fmt.Println(strings.Repeat("─", 80))
		for _, ag := range snap.Agents {
			if !ag.Installed {
				continue
			}
			quotaInfo := ag.Account
			if len(ag.Windows) > 0 && ag.Windows[0].RemainingPct != nil {
				quotaInfo = fmt.Sprintf("%.1f%% (%s)", *ag.Windows[0].RemainingPct, ag.Windows[0].Label)
			}
			if ag.Status == core.StatusNotLoggedIn {
				quotaInfo = "run: aiq login " + ag.AgentID
			}
			fmt.Printf("%-14s %s %-28s %d models\n", ag.AgentName, padColoredStatus(ag.Status, 15), truncateStr(quotaInfo, 27), len(ag.Models))
		}
		printTopTips(snap.Tips, 3)
		return
	}

	fmt.Printf("%-5s %-26s %-15s %s\n", "PRIO", "MODEL (BENCHMARK ORDER)", "STATUS", "PROVIDING TOOLS")
	fmt.Println(strings.Repeat("─", 92))
	for _, g := range snap.PriorityModels {
		pStr := fmt.Sprintf("%-5s", "--")
		if g.Priority > 0 {
			pStr = colorize(fmt.Sprintf("%-5s", fmt.Sprintf("P%d", g.Priority)), "36;1")
		} else {
			pStr = colorize(pStr, "90")
		}
		var provs []string
		for _, p := range g.Providers {
			switch p.Status {
			case core.StatusAvailable:
				if p.RemainingPct != nil {
					pctTxt := colorize(fmt.Sprintf("%.1f%%", *p.RemainingPct), pctColorCode(*p.RemainingPct))
					provs = append(provs, fmt.Sprintf("%s (%s)", p.AgentName, pctTxt))
				} else {
					provs = append(provs, fmt.Sprintf("%s (%s)", p.AgentName, colorize(p.DisplayName, "32")))
				}
			case core.StatusExhausted:
				provs = append(provs, fmt.Sprintf("%s (%s)", p.AgentName, colorize("EXHAUSTED", "31;1")))
			case core.StatusNotLoggedIn:
				provs = append(provs, fmt.Sprintf("%s (%s)", p.AgentName, colorize("NOT_LOGGED_IN", "33;1")))
			}
		}
		fmt.Printf("%s %-26s %s %s\n", pStr, truncateStr(g.DisplayName, 25), padColoredStatus(g.Status, 15), strings.Join(provs, " | "))
	}

	printTopTips(snap.Tips, 3)
}

func colorize(s, code string) string {
	if os.Getenv("NO_COLOR") != "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func pctColorCode(pct float64) string {
	switch {
	case pct <= 10:
		return "31;1"
	case pct < 35:
		return "33;1"
	default:
		return "32;1"
	}
}

func padColoredStatus(st core.Status, width int) string {
	plain := fmt.Sprintf("%-*s", width, string(st))
	switch st {
	case core.StatusAvailable:
		return colorize(plain, "32;1")
	case core.StatusExhausted:
		return colorize(plain, "31;1")
	default:
		return colorize(plain, "33;1")
	}
}

func printTopTips(tips []core.Tip, limit int) {
	if len(tips) == 0 {
		return
	}
	fmt.Println("\n" + colorize("TIPS - UNLOCK MORE FREE & TOP BENCHMARK MODELS", "1") + " (run `aiq tips` for all):")
	n := limit
	if len(tips) < n {
		n = len(tips)
	}
	for i := 0; i < n; i++ {
		t := tips[i]
		badgeCode := "36;1"
		if t.NoLoginFree {
			badgeCode = "32;1"
		} else if t.Action == core.TipActionLogin {
			badgeCode = "33;1"
		}
		fmt.Printf("  %s %s\n      %s\n", colorize("["+t.Badge+"]", badgeCode), t.Headline, colorize("$ "+t.Command, "36"))
	}
}

func runTips() {
	api := mustConnectClient()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	snap, err := api.GetSnapshot(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if len(snap.Tips) == 0 {
		fmt.Println("All known coding tools are already installed and authenticated!")
		return
	}

	fmt.Println("TIPS - INSTALL / LOGIN TO UNLOCK FREE & TOP BENCHMARK MODELS")
	fmt.Println(strings.Repeat("─", 88))
	for _, t := range snap.Tips {
		fmt.Printf("[%s] %s\n", t.Badge, t.Headline)
		fmt.Printf("  Models  : %s\n", strings.Join(t.UnlocksModels, ", "))
		fmt.Printf("  Why     : %s\n", t.Detail)
		fmt.Printf("  Command : $ %s\n\n", t.Command)
	}
}

func runPriorityCmd(args []string) {
	sub := "list"
	if len(args) > 0 {
		sub = args[0]
	}
	api := mustConnectClient()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	switch sub {
	case "list":
		snap, err := api.GetSnapshot(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%-5s %-28s %-26s %s\n", "PRIO", "KEY", "MODEL FAMILY", "BENCHMARK NOTE")
		fmt.Println(strings.Repeat("─", 96))
		for _, g := range snap.PriorityModels {
			p := "--"
			if g.Priority > 0 {
				p = fmt.Sprintf("P%d", g.Priority)
			}
			fmt.Printf("%-5s %-28s %-26s %s\n", p, truncateStr(g.Key, 27), truncateStr(g.DisplayName, 25), g.BenchmarkNote)
		}

	case "set":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: aiq priority set <family_key> <rank (1..N or 0)>")
			os.Exit(1)
		}
		rank, err := strconv.Atoi(args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid rank %q\n", args[2])
			os.Exit(1)
		}
		if _, err := api.SetPriorityRank(ctx, args[1], args[1], rank); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Updated %s priority to %d.\n", args[1], rank)

	case "reset":
		if _, err := api.ResetBenchmarkPriorities(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Reset model priorities to current coding benchmark defaults.")

	default:
		fmt.Fprintf(os.Stderr, "unknown priority subcommand %q (expected list, set, or reset)\n", sub)
		os.Exit(1)
	}
}

func runConsentCmd(args []string) {
	sub := "status"
	if len(args) > 0 {
		sub = strings.ToLower(args[0])
	}
	switch sub {
	case "status":
		if core.HasPingConsent() {
			fmt.Println("Ping test consent: GRANTED")
		} else {
			fmt.Println("Ping test consent: NOT GRANTED (aiq will not run checks)")
			os.Exit(1)
		}
	case "grant", "agree", "yes":
		if err := core.SavePingConsent(true); err != nil {
			fmt.Fprintf(os.Stderr, "error saving consent: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Ping test consent granted.")
	case "revoke", "decline", "no":
		if err := core.SavePingConsent(false); err != nil {
			fmt.Fprintf(os.Stderr, "error revoking consent: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Ping test consent revoked.")
	default:
		fmt.Fprintf(os.Stderr, "unknown consent subcommand %q (expected status, grant, or revoke)\n", sub)
		os.Exit(1)
	}
}

func runPing(args []string) {
	api := mustConnectClient()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Specific agent + model
	if len(args) >= 2 {
		snap, err := api.ProbeModel(ctx, args[0], args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "ping failed: %v\n", err)
			os.Exit(1)
		}
		for _, ag := range snap.Agents {
			if ag.AgentID != args[0] {
				continue
			}
			for _, m := range ag.Models {
				if m.ModelID == args[1] || strings.TrimPrefix(m.ModelID, "opencode/") == args[1] {
					fmt.Printf("%s · %s (%s): %s — %s\n", ag.AgentName, m.DisplayName, m.ModelID, m.Status, m.ProbeNote)
					return
				}
			}
		}
		fmt.Printf("%s · %s: ping complete.\n", args[0], args[1])
		return
	}

	targetAgent := ""
	if len(args) == 1 {
		targetAgent = strings.ToLower(args[0])
	}

	snap, err := api.GetSnapshot(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error fetching snapshot: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("%-14s %-28s %-13s %s\n", "TOOL", "MODEL", "STATUS", "PING RESULT")
	fmt.Println(strings.Repeat("─", 84))

	tested := 0
	for _, ag := range snap.Agents {
		if !ag.Installed || ag.Status == core.StatusNotLoggedIn || len(ag.Models) == 0 {
			continue
		}
		if targetAgent != "" && ag.AgentID != targetAgent {
			continue
		}
		// Pick the primary model for this agent to keep the ping test very short.
		primary := ag.Models[0]
		pCtx, pCancel := context.WithTimeout(ctx, 22*time.Second)
		updated, pErr := api.ProbeModel(pCtx, ag.AgentID, primary.ModelID)
		pCancel()
		tested++
		if pErr != nil {
			fmt.Printf("%-14s %-28s %s %s\n", ag.AgentName, truncateStr(primary.DisplayName, 27), padColoredStatus(core.StatusExhausted, 13), pErr.Error())
			continue
		}
		note := "Ping OK"
		st := primary.Status
		for _, uag := range updated.Agents {
			if uag.AgentID != ag.AgentID {
				continue
			}
			for _, um := range uag.Models {
				if um.ModelID == primary.ModelID {
					st = um.Status
					if um.ProbeNote != "" {
						note = um.ProbeNote
					}
					break
				}
			}
		}
		fmt.Printf("%-14s %-28s %s %s\n", ag.AgentName, truncateStr(primary.DisplayName, 27), padColoredStatus(st, 13), note)
	}
	if tested == 0 {
		fmt.Println("No logged-in tools matched for ping test.")
	}
}

func runLogin(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: aiq login <antigravity|claude|opencode|codex|kilo>")
		os.Exit(1)
	}
	target := strings.ToLower(args[0])
	var cmdArgs []string
	var agentID string
	switch target {
	case "antigravity", "agy":
		agentID, cmdArgs = "antigravity", []string{"agy"}
	case "claude":
		agentID, cmdArgs = "claude", []string{"claude", "auth", "login"}
	case "opencode":
		agentID, cmdArgs = "opencode", []string{"opencode", "auth", "login"}
	case "codex":
		agentID, cmdArgs = "codex", []string{"codex", "login"}
	case "kilo", "kilocode":
		agentID, cmdArgs = "kilo", []string{"kilo"}
	default:
		fmt.Fprintf(os.Stderr, "unknown agent %q\n", target)
		os.Exit(1)
	}

	bin := adapters.FindBinary(cmdArgs[0])
	if bin == "" {
		fmt.Fprintf(os.Stderr, "%s is not installed on this machine.\n", cmdArgs[0])
		os.Exit(1)
	}

	cmd := exec.Command(bin, cmdArgs[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run()

	fmt.Printf("Refreshing live quota for %s...\n", agentID)
	api := mustConnectClient()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	_, _ = api.Refresh(ctx, agentID)
	fmt.Println("Done.")
}

func runPair(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	port := fs.Int("port", 7420, "Daemon port")
	_ = fs.Parse(args)

	dataDir, err := store.DefaultDataDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	st, err := store.Open(filepath.Join(dataDir, "aiq.db"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening store: %v\n", err)
		os.Exit(1)
	}
	defer st.Close()

	tok, err := st.GetOrCreateRemoteToken()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error generating token: %v\n", err)
		os.Exit(1)
	}

	url, payload := server.BuildPairingPayload(*port, tok)
	qrArt, err := server.RenderTerminalQR(payload)
	if err != nil {
		fmt.Fprintf(os.Stderr, "qr error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Pair Web / macOS / Mobile UI with aiq daemon:")
	fmt.Println()
	fmt.Print(qrArt)
	fmt.Println()
	fmt.Printf("  Server URL   : %s\n", url)
	fmt.Printf("  Bearer Token : %s\n", tok)
	fmt.Printf("\nEnsure daemon is running with --remote:\n  aiq daemon run --remote\n")
}

func runMenuBarCmd(args []string) {
	if runtime.GOOS != "darwin" {
		fmt.Fprintln(os.Stderr, "aiq menubar is only supported on macOS.")
		os.Exit(1)
	}
	sub := "start"
	if len(args) > 0 {
		sub = args[0]
	}

	exe, _ := os.Executable()
	repoRoot := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(repoRoot, "apps", "macos-menubar", "build.sh")); err != nil {
		if cwd, cerr := os.Getwd(); cerr == nil {
			if _, serr := os.Stat(filepath.Join(cwd, "apps", "macos-menubar", "build.sh")); serr == nil {
				repoRoot = cwd
			} else if home, herr := os.UserHomeDir(); herr == nil {
				sharedRoot := filepath.Join(home, ".local", "share", "aiq")
				if _, shErr := os.Stat(filepath.Join(sharedRoot, "apps", "macos-menubar", "build.sh")); shErr == nil {
					repoRoot = sharedRoot
				}
			}
		}
	}
	buildScript := filepath.Join(repoRoot, "apps", "macos-menubar", "build.sh")
	appBundle := filepath.Join(repoRoot, "apps", "macos-menubar", "build", "AIQMenuBar.app")

	switch sub {
	case "build":
		cmd := exec.Command("bash", buildScript)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "menubar build failed: %v\n", err)
			os.Exit(1)
		}

	case "start":
		ensurePingConsentOrExit()
		_ = server.EnsureDaemonRunning(apiBaseURL())
		if _, err := os.Stat(filepath.Join(appBundle, "Contents", "MacOS", "AIQMenuBar")); err != nil {
			cmd := exec.Command("bash", buildScript)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if berr := cmd.Run(); berr != nil {
				fmt.Fprintf(os.Stderr, "menubar build failed: %v\n", berr)
				os.Exit(1)
			}
		}
		if exec.Command("pgrep", "-x", "AIQMenuBar").Run() == nil {
			_ = exec.Command("pkill", "-x", "AIQMenuBar").Run()
			for i := 0; i < 20; i++ {
				if exec.Command("pgrep", "-x", "AIQMenuBar").Run() != nil {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
		if err := exec.Command("open", appBundle).Run(); err != nil {
			fmt.Fprintf(os.Stderr, "failed to launch %s: %v\n", appBundle, err)
			os.Exit(1)
		}
		fmt.Printf("Launched floating macOS Menu Bar app: %s\n", appBundle)

	case "stop":
		_ = exec.Command("pkill", "-x", "AIQMenuBar").Run()
		fmt.Println("Stopped AIQ Menu Bar app.")

	default:
		fmt.Fprintf(os.Stderr, "unknown menubar subcommand %q (expected start, stop, or build)\n", sub)
		os.Exit(1)
	}
}

func runDaemonCmd(args []string) {
	sub := "run"
	var rest []string
	if len(args) > 0 {
		sub = args[0]
		rest = args[1:]
	}

	switch sub {
	case "run":
		if !core.HasPingConsent() {
			fmt.Fprintln(os.Stderr, "aiq daemon: ping test consent has not been granted; refusing to run.")
			os.Exit(1)
		}
		fs := flag.NewFlagSet("daemon run", flag.ExitOnError)
		addr := fs.String("addr", "127.0.0.1:7420", "HTTP/SSE listen address")
		interval := fs.Duration("interval", 5*time.Minute, "Live quota polling interval")
		remote := fs.Bool("remote", false, "Bind 0.0.0.0:7420 with Bearer token auth for Web/Mobile UIs")
		notify := fs.Bool("notify", true, "Send native OS notifications when prioritized models become AVAILABLE")
		_ = fs.Parse(rest)

		dataDir, err := store.DefaultDataDir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "data dir error: %v\n", err)
			os.Exit(1)
		}
		st, err := store.Open(filepath.Join(dataDir, "aiq.db"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "db error: %v\n", err)
			os.Exit(1)
		}
		defer st.Close()

		tok, _ := st.GetOrCreateRemoteToken()
		listenAddr := *addr
		if *remote && listenAddr == "127.0.0.1:7420" {
			listenAddr = "0.0.0.0:7420"
		}

		d := server.NewDaemon(server.Config{
			ListenAddr:   listenAddr,
			PollInterval: *interval,
			RemoteToken:  tok,
			NotifyOS:     *notify,
		}, st, adapters.DefaultAdapters())

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := d.Run(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "daemon error: %v\n", err)
			os.Exit(1)
		}

	case "install":
		ensurePingConsentOrExit()
		fs := flag.NewFlagSet("daemon install", flag.ExitOnError)
		interval := fs.String("interval", "5m", "Live quota polling interval")
		remote := fs.Bool("remote", false, "Enable --remote LAN/Mobile mode")
		_ = fs.Parse(rest)

		path, err := server.InstallSystemService(*interval, *remote)
		if err != nil {
			fmt.Fprintf(os.Stderr, "service install warning: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Installed and started background service: %s\n", path)

	case "status":
		base := apiBaseURL()
		if server.IsDaemonHealthy(base) {
			fmt.Printf("Daemon is RUNNING at %s\n", base)
		} else {
			fmt.Printf("Daemon is STOPPED (%s)\n", base)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "unknown daemon subcommand %q (expected run, install, or status)\n", sub)
		os.Exit(1)
	}
}

func truncateStr(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

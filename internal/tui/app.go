package tui

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/client"
	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

type viewTab int

const (
	tabByPriority viewTab = iota
	tabByTool
	tabTips
)

type paneFocus int

const (
	focusLeft paneFocus = iota
	focusRight
)

type snapshotMsg struct {
	snap core.DashboardSnapshot
	err  error
}

type sseSnapshotMsg core.DashboardSnapshot
type tickMsg time.Time
type shellFinishedMsg struct {
	agentID string
	err     error
}

// Result describes any post-TUI action requested by the user (e.g. launching a coding agent in cwd).
type Result struct {
	ExecArgs []string
}

// Model is the Bubble Tea state for the aiq terminal UI.
// Note: This package strictly depends on client + core DTOs - never adapters or storage.
type Model struct {
	api       *client.Client
	sseCh     chan core.DashboardSnapshot
	sseCancel context.CancelFunc

	snap         core.DashboardSnapshot
	hasSnap      bool
	busyText     string
	noticeText   string
	errText      string
	tab          viewTab
	focus        paneFocus
	editPriority bool
	width        int
	height       int

	modelIdx    int
	providerIdx int
	toolIdx     int
	toolModIdx  int
	tipIdx      int

	result Result
}

// Run launches the interactive Bubble Tea TUI against the running daemon API.
func Run(api *client.Client) (Result, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sseCh := make(chan core.DashboardSnapshot, 8)
	go func() {
		for ctx.Err() == nil {
			_ = api.SubscribeSnapshots(ctx, sseCh)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()

	m := Model{
		api:       api,
		sseCh:     sseCh,
		sseCancel: cancel,
		busyText:  "Fetching live quotas from daemon...",
		width:     110,
		height:    32,
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		return Result{}, err
	}
	if fm, ok := finalModel.(Model); ok {
		return fm.result, nil
	}
	return Result{}, nil
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.fetchSnapshotCmd(),
		m.waitSSECmd(),
		tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }),
	)
}

func (m Model) fetchSnapshotCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s, err := m.api.GetSnapshot(ctx)
		return snapshotMsg{snap: s, err: err}
	}
}

func (m Model) refreshCmd(agentID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		s, err := m.api.Refresh(ctx, agentID)
		return snapshotMsg{snap: s, err: err}
	}
}

func (m Model) probeCmd(agentID, modelID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		s, err := m.api.ProbeModel(ctx, agentID, modelID)
		return snapshotMsg{snap: s, err: err}
	}
}

func (m Model) movePriorityCmd(key, name string, delta int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		s, err := m.api.MovePriority(ctx, key, name, delta)
		return snapshotMsg{snap: s, err: err}
	}
}

func (m Model) setPriorityRankCmd(key, name string, rank int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		s, err := m.api.SetPriorityRank(ctx, key, name, rank)
		return snapshotMsg{snap: s, err: err}
	}
}

func (m Model) resetBenchmarkPriorityCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		s, err := m.api.ResetBenchmarkPriorities(ctx)
		return snapshotMsg{snap: s, err: err}
	}
}

func (m Model) waitSSECmd() tea.Cmd {
	return func() tea.Msg {
		s, ok := <-m.sseCh
		if !ok {
			return nil
		}
		return sseSnapshotMsg(s)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		return m, tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })

	case snapshotMsg:
		m.busyText = ""
		if msg.err != nil {
			m.errText = msg.err.Error()
			return m, nil
		}
		m.errText = ""
		m.applySnapshot(msg.snap)
		return m, nil

	case sseSnapshotMsg:
		m.applySnapshot(core.DashboardSnapshot(msg))
		return m, m.waitSSECmd()

	case shellFinishedMsg:
		m.busyText = "Re-scanning installed tools & live quotas..."
		return m, m.refreshCmd(msg.agentID)

	case tea.KeyMsg:
		m.noticeText = ""
		key := msg.String()

		// Dedicated handling while inside in-list Priority Edit Mode ([e]).
		if m.editPriority {
			switch key {
			case "ctrl+c":
				return m, tea.Quit
			case "esc", "e", "enter", "q":
				m.editPriority = false
				m.noticeText = "Exited priority edit mode"
				return m, nil
			case "j", "down":
				m.moveCursor(1)
				return m, nil
			case "k", "up":
				m.moveCursor(-1)
				return m, nil
			case "K", "shift+up", "+", "=":
				return m.nudgeSelectedPriority(-1)
			case "J", "shift+down", "-", "_":
				return m.nudgeSelectedPriority(1)
			case "1", "2", "3", "4", "5", "6", "7", "8", "9":
				if m.modelIdx < len(m.snap.PriorityModels) {
					rank := int(key[0] - '0')
					g := m.snap.PriorityModels[m.modelIdx]
					m.busyText = fmt.Sprintf("Setting %s to P%d...", g.DisplayName, rank)
					m.modelIdx = maxInt(0, rank-1)
					return m, m.setPriorityRankCmd(g.Key, g.DisplayName, rank)
				}
			case "0", "x", "backspace":
				if m.modelIdx < len(m.snap.PriorityModels) {
					g := m.snap.PriorityModels[m.modelIdx]
					m.busyText = fmt.Sprintf("Unprioritizing %s...", g.DisplayName)
					return m, m.setPriorityRankCmd(g.Key, g.DisplayName, 0)
				}
			case "b":
				m.busyText = "Resetting priorities to coding benchmark defaults..."
				m.modelIdx = 0
				return m, m.resetBenchmarkPriorityCmd()
			}
			return m, nil
		}

		switch key {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "tab":
			m.tab = (m.tab + 1) % 3
			m.focus = focusLeft
			return m, nil

		case "t":
			if m.tab == tabTips {
				m.tab = tabByPriority
			} else {
				m.tab = tabTips
			}
			m.focus = focusLeft
			return m, nil

		case "e":
			m.tab = tabByPriority
			m.focus = focusLeft
			m.editPriority = true
			return m, nil

		case "b":
			if m.tab == tabByPriority {
				m.busyText = "Resetting priorities to coding benchmark defaults..."
				m.modelIdx = 0
				return m, m.resetBenchmarkPriorityCmd()
			}

		case "h", "left":
			m.focus = focusLeft
			return m, nil

		case "l", "right":
			if m.tab != tabTips {
				m.focus = focusRight
			}
			return m, nil

		case "j", "down":
			m.moveCursor(1)
			return m, nil

		case "k", "up":
			m.moveCursor(-1)
			return m, nil

		case "r":
			m.busyText = "Polling live tool quotas..."
			return m, m.refreshCmd("")

		case "+", "=":
			if m.tab == tabByPriority {
				return m.nudgeSelectedPriority(-1)
			}

		case "-", "_":
			if m.tab == tabByPriority {
				return m.nudgeSelectedPriority(1)
			}

		case "p":
			if prov := m.selectedProvider(); prov != nil {
				m.busyText = fmt.Sprintf("Probing %s on %s...", prov.DisplayName, prov.AgentName)
				return m, m.probeCmd(prov.AgentID, prov.ModelID)
			}

		case "c":
			if m.tab == tabTips && m.tipIdx < len(m.snap.Tips) {
				cmdStr := m.snap.Tips[m.tipIdx].Command
				if copyToClipboard(cmdStr) == nil {
					m.noticeText = "Copied to clipboard: " + cmdStr
				} else {
					m.noticeText = "Command: " + cmdStr
				}
				return m, nil
			}

		case "i":
			if m.tab == tabTips && m.tipIdx < len(m.snap.Tips) {
				tip := m.snap.Tips[m.tipIdx]
				if tip.Command != "" {
					return m, runInteractiveShellCmd("", tip.Command)
				}
			}

		case "L":
			if agID, loginCmd := m.selectedLoginTarget(); len(loginCmd) > 0 {
				return m, runInteractiveArgsCmd(agID, loginCmd)
			}

		case "enter":
			if m.tab == tabTips {
				if m.tipIdx < len(m.snap.Tips) && m.snap.Tips[m.tipIdx].Command != "" {
					return m, runInteractiveShellCmd("", m.snap.Tips[m.tipIdx].Command)
				}
				return m, nil
			}

			if prov := m.selectedProvider(); prov != nil {
				if prov.Status == core.StatusNotLoggedIn && len(prov.LoginCommand) > 0 {
					return m, runInteractiveArgsCmd(prov.AgentID, prov.LoginCommand)
				}
				if len(prov.LaunchCommand) > 0 {
					m.result = Result{ExecArgs: prov.LaunchCommand}
					return m, tea.Quit
				}
			}
			if m.tab == tabByTool {
				installed := m.installedAgents()
				if m.toolIdx < len(installed) {
					ag := installed[m.toolIdx]
					if ag.Status == core.StatusNotLoggedIn && len(ag.LoginCommand) > 0 {
						return m, runInteractiveArgsCmd(ag.AgentID, ag.LoginCommand)
					}
					if len(ag.LaunchCommand) > 0 {
						m.result = Result{ExecArgs: ag.LaunchCommand}
						return m, tea.Quit
					}
				}
			}
		}
	}
	return m, nil
}

func (m Model) nudgeSelectedPriority(delta int) (tea.Model, tea.Cmd) {
	if m.modelIdx >= len(m.snap.PriorityModels) {
		return m, nil
	}
	g := m.snap.PriorityModels[m.modelIdx]
	if delta < 0 {
		m.busyText = fmt.Sprintf("Moving %s up...", g.DisplayName)
		if m.modelIdx > 0 && g.Priority > 1 {
			m.modelIdx--
		}
	} else {
		m.busyText = fmt.Sprintf("Moving %s down...", g.DisplayName)
		if g.Priority > 0 && m.modelIdx+1 < len(m.snap.PriorityModels) {
			m.modelIdx++
		}
	}
	return m, m.movePriorityCmd(g.Key, g.DisplayName, delta)
}

func runInteractiveArgsCmd(agentID string, args []string) tea.Cmd {
	c := exec.Command(args[0], args[1:]...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return shellFinishedMsg{agentID: agentID, err: err}
	})
}

func runInteractiveShellCmd(agentID, shellCmd string) tea.Cmd {
	c := exec.Command("sh", "-c", shellCmd)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return shellFinishedMsg{agentID: agentID, err: err}
	})
}

func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "linux":
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command("wl-copy")
		} else {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		}
	default:
		return fmt.Errorf("unsupported clipboard platform")
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func (m *Model) applySnapshot(s core.DashboardSnapshot) {
	m.snap = s
	m.hasSnap = true
	if m.modelIdx >= len(s.PriorityModels) {
		m.modelIdx = maxInt(0, len(s.PriorityModels)-1)
	}
	if m.modelIdx < len(s.PriorityModels) {
		if m.providerIdx >= len(s.PriorityModels[m.modelIdx].Providers) {
			m.providerIdx = 0
		}
	}
	installed := m.installedAgents()
	if m.toolIdx >= len(installed) {
		m.toolIdx = maxInt(0, len(installed)-1)
	}
	if m.toolIdx < len(installed) && m.toolModIdx >= len(installed[m.toolIdx].Models) {
		m.toolModIdx = 0
	}
	if m.tipIdx >= len(s.Tips) {
		m.tipIdx = maxInt(0, len(s.Tips)-1)
	}
}

func (m *Model) moveCursor(delta int) {
	switch m.tab {
	case tabByPriority:
		if m.focus == focusLeft || m.editPriority {
			n := len(m.snap.PriorityModels)
			if n == 0 {
				return
			}
			m.modelIdx = clampInt(m.modelIdx+delta, 0, n-1)
			m.providerIdx = 0
		} else if m.modelIdx < len(m.snap.PriorityModels) {
			n := len(m.snap.PriorityModels[m.modelIdx].Providers)
			if n == 0 {
				return
			}
			m.providerIdx = clampInt(m.providerIdx+delta, 0, n-1)
		}

	case tabByTool:
		installed := m.installedAgents()
		if m.focus == focusLeft {
			if len(installed) == 0 {
				return
			}
			m.toolIdx = clampInt(m.toolIdx+delta, 0, len(installed)-1)
			m.toolModIdx = 0
		} else if m.toolIdx < len(installed) {
			n := len(installed[m.toolIdx].Models)
			if n == 0 {
				return
			}
			m.toolModIdx = clampInt(m.toolModIdx+delta, 0, n-1)
		}

	case tabTips:
		n := len(m.snap.Tips)
		if n == 0 {
			return
		}
		m.tipIdx = clampInt(m.tipIdx+delta, 0, n-1)
	}
}

func (m Model) installedAgents() []core.AgentSnapshot {
	var out []core.AgentSnapshot
	for _, a := range m.snap.Agents {
		if a.Installed {
			out = append(out, a)
		}
	}
	return out
}

func (m Model) selectedProvider() *core.ModelQuota {
	if m.tab == tabByPriority {
		if m.modelIdx >= len(m.snap.PriorityModels) {
			return nil
		}
		provs := m.snap.PriorityModels[m.modelIdx].Providers
		if len(provs) == 0 {
			return nil
		}
		idx := clampInt(m.providerIdx, 0, len(provs)-1)
		cp := provs[idx]
		return &cp
	}
	if m.tab == tabByTool {
		installed := m.installedAgents()
		if m.toolIdx >= len(installed) {
			return nil
		}
		mods := installed[m.toolIdx].Models
		if len(mods) == 0 {
			return nil
		}
		idx := clampInt(m.toolModIdx, 0, len(mods)-1)
		cp := mods[idx]
		return &cp
	}
	return nil
}

func (m Model) selectedLoginTarget() (string, []string) {
	if p := m.selectedProvider(); p != nil && p.Status == core.StatusNotLoggedIn && len(p.LoginCommand) > 0 {
		return p.AgentID, p.LoginCommand
	}
	if len(m.snap.LoginRequiredAgents) > 0 {
		ag := m.snap.LoginRequiredAgents[0]
		return ag.AgentID, ag.LoginCommand
	}
	return "", nil
}

// Styles
var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	boldStyle  = lipgloss.NewStyle().Bold(true)
	editBanner = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color("214")).Padding(0, 1)

	availBadge   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("22")).Background(lipgloss.Color("120")).Padding(0, 1)
	exhBadge     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("196")).Padding(0, 1)
	nliBadge     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color("214")).Padding(0, 1)
	freeTipBadge = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color("86")).Padding(0, 1)
	tierTipBadge = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Background(lipgloss.Color("33")).Padding(0, 1)
	prioBadge    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))

	activeTabStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57")).Padding(0, 2)
	inactiveTabStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Padding(0, 2)

	selectedRowStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229"))
	barGreenStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("82"))
	barAmberStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	barRedStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	barTrackStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("239"))
	cmdStyle         = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	warnCmdStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
)

func renderStatusBadge(st core.Status) string {
	switch st {
	case core.StatusAvailable:
		return availBadge.Render("AVAILABLE")
	case core.StatusExhausted:
		return exhBadge.Render("EXHAUSTED")
	default:
		return nliBadge.Render("NOT_LOGGED_IN")
	}
}

func renderTipBadge(tip core.Tip) string {
	switch tip.Action {
	case core.TipActionLogin:
		return nliBadge.Render(tip.Badge)
	case core.TipActionFreeNoLogin, core.TipActionOfflineFree:
		return freeTipBadge.Render(tip.Badge)
	default:
		return tierTipBadge.Render(tip.Badge)
	}
}

func (m Model) View() string {
	w := maxInt(84, m.width)
	h := maxInt(24, m.height)

	header := m.renderHeader(w)
	footer := m.renderFooter(w)

	var tipsStrip string
	if m.hasSnap && m.tab != tabTips && len(m.snap.Tips) > 0 && h >= 26 {
		tipsStrip = m.renderTipsBottomStrip(w)
	}

	reserved := lipgloss.Height(header) + lipgloss.Height(footer) + 1
	if tipsStrip != "" {
		reserved += lipgloss.Height(tipsStrip)
	}
	bodyHeight := maxInt(10, h-reserved)
	leftW := maxInt(38, (w*46)/100)
	rightW := maxInt(38, w-leftW-3)

	var leftContent, rightContent string
	if !m.hasSnap {
		leftContent = "\n  " + m.busyText
		if m.errText != "" {
			leftContent += "\n  Error: " + m.errText
		}
	} else {
		switch m.tab {
		case tabByPriority:
			leftContent = m.renderPriorityModelsLeft(leftW-4, bodyHeight-2)
			rightContent = m.renderPriorityProvidersRight(rightW-4, bodyHeight-2)
		case tabByTool:
			leftContent = m.renderToolsLeft(leftW-4, bodyHeight-2)
			rightContent = m.renderToolModelsRight(rightW-4, bodyHeight-2)
		case tabTips:
			leftContent = m.renderTipsListLeft(leftW-4, bodyHeight-2)
			rightContent = m.renderTipDetailRight(rightW-4, bodyHeight-2)
		}
	}

	leftBorderColor := lipgloss.Color("240")
	rightBorderColor := lipgloss.Color("240")
	if m.editPriority {
		leftBorderColor = lipgloss.Color("214")
	} else if m.focus == focusLeft {
		leftBorderColor = lipgloss.Color("63")
	} else {
		rightBorderColor = lipgloss.Color("63")
	}

	leftBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(leftBorderColor).
		Width(leftW).
		Height(bodyHeight).
		Padding(0, 1).
		Render(leftContent)

	rightBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(rightBorderColor).
		Width(rightW).
		Height(bodyHeight).
		Padding(0, 1).
		Render(rightContent)

	body := lipgloss.JoinHorizontal(lipgloss.Top, leftBox, " ", rightBox)
	if tipsStrip != "" {
		return lipgloss.JoinVertical(lipgloss.Left, header, body, tipsStrip, footer)
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader(w int) string {
	pollMin := maxInt(1, m.snap.PollIntervalSec/60)
	checkedText := "polling..."
	if m.hasSnap && !m.snap.GeneratedAt.IsZero() {
		ago := time.Since(m.snap.GeneratedAt).Round(time.Second)
		checkedText = fmt.Sprintf("checked %s ago", ago)
	}
	if m.busyText != "" {
		checkedText = m.busyText
	} else if m.noticeText != "" {
		checkedText = m.noticeText
	} else if m.errText != "" {
		checkedText = "error: " + m.errText
	}

	topLeft := titleStyle.Render("aiq · ai-quota-tracker")
	tabStyle := func(active bool) lipgloss.Style {
		if active {
			return activeTabStyle
		}
		return inactiveTabStyle
	}
	tab1 := tabStyle(m.tab == tabByPriority).Render("1: Top Models (Priority)")
	tab2 := tabStyle(m.tab == tabByTool).Render("2: By Tool")
	tipsTitle := "3: Tips & Free Tools"
	if len(m.snap.Tips) > 0 {
		tipsTitle = fmt.Sprintf("3: Tips & Free Tools (%d)", len(m.snap.Tips))
	}
	tab3 := tabStyle(m.tab == tabTips).Render(tipsTitle)

	statusMeta := dimStyle.Render(fmt.Sprintf("Daemon: ● %dm · %s", pollMin, checkedText))
	row1 := lipgloss.JoinHorizontal(lipgloss.Center, topLeft, " ", tab1, tab2, tab3, "  ", statusMeta)

	bestLine := dimStyle.Render("Best Now: checking live tools...")
	if m.hasSnap {
		if rec := m.snap.Recommended; rec != nil {
			pTag := ""
			if m.snap.RecommendedPriority > 0 {
				pTag = fmt.Sprintf("[P%d] ", m.snap.RecommendedPriority)
			}
			pctStr := ""
			if rec.RemainingPct != nil {
				pctStr = fmt.Sprintf(" (%.0f%% left)", *rec.RemainingPct)
			}
			bestLine = boldStyle.Render("Best Now: ") +
				prioBadge.Render(pTag+rec.FamilyName) +
				" via " + boldStyle.Render(rec.AgentName) +
				dimStyle.Render(" · "+rec.DisplayName+pctStr)
		} else {
			bestLine = exhBadge.Render("EXHAUSTED") + " No AVAILABLE coding models detected - check [t] Tips for free no-login tools!"
		}

		if len(m.snap.LoginRequiredAgents) > 0 {
			var names []string
			for _, a := range m.snap.LoginRequiredAgents {
				names = append(names, a.AgentName)
			}
			bestLine += "   " + nliBadge.Render("NOT_LOGGED_IN") + " " + strings.Join(names, ", ") + dimStyle.Render(" ([L] login)")
		}
	}

	_ = w
	return row1 + "\n" + bestLine
}

func (m Model) renderPriorityModelsLeft(w, maxRows int) string {
	var lines []string
	if m.editPriority {
		lines = append(lines, editBanner.Render("✎ EDIT PRIORITY")+" "+dimStyle.Render("[J/K] Move · [1-9] Set P# · [0] Clear · [b] Bench · [Esc]"))
	} else {
		lines = append(lines, boldStyle.Render("TOP MODELS BY PRIORITY")+"  "+dimStyle.Render("([e] Edit Priority)"))
	}
	lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))

	groups := m.snap.PriorityModels
	if len(groups) == 0 {
		lines = append(lines, dimStyle.Render("No installed coding tools found."))
		return strings.Join(lines, "\n")
	}

	itemsCap := maxInt(3, (maxRows-2)/2)
	start := 0
	if m.modelIdx >= itemsCap {
		start = m.modelIdx - itemsCap + 1
	}
	end := minInt(len(groups), start+itemsCap)

	for i := start; i < end; i++ {
		g := groups[i]
		cursor := "  "
		if i == m.modelIdx {
			if m.editPriority {
				cursor = "⇅ "
			} else {
				cursor = "▸ "
			}
		}
		pLabel := "[--]"
		if g.Priority > 0 {
			pLabel = fmt.Sprintf("[P%d]", g.Priority)
		}
		nameWidth := maxInt(12, w-23)
		name := truncate(g.DisplayName, nameWidth)
		rowTitle := fmt.Sprintf("%s%s %-*s %s", cursor, prioBadge.Render(pLabel), nameWidth, name, renderStatusBadge(g.Status))
		if i == m.modelIdx {
			rowTitle = selectedRowStyle.Render(cursor) + prioBadge.Render(pLabel) + " " +
				selectedRowStyle.Render(fmt.Sprintf("%-*s", nameWidth, name)) + " " + renderStatusBadge(g.Status)
		}

		sub := m.summarizeProviders(g, maxInt(14, w-7))
		lines = append(lines, rowTitle)
		lines = append(lines, "       "+sub)
	}
	return strings.Join(lines, "\n")
}

func (m Model) summarizeProviders(g core.PriorityModelGroup, maxWidth int) string {
	var parts []string
	used := 0
	for _, p := range g.Providers {
		var plain, styled string
		switch p.Status {
		case core.StatusAvailable:
			if p.RemainingPct != nil {
				plain = fmt.Sprintf("%s %.0f%%", p.AgentName, *p.RemainingPct)
				st := barGreenStyle
				if *p.RemainingPct < 25 {
					st = barAmberStyle
				}
				styled = dimStyle.Render(p.AgentName+" ") + st.Render(fmt.Sprintf("%.0f%%", *p.RemainingPct))
			} else {
				plain = p.AgentName
				styled = barGreenStyle.Render(p.AgentName)
			}
		case core.StatusExhausted:
			plain = p.AgentName + " 0%"
			styled = dimStyle.Render(p.AgentName+" ") + barRedStyle.Render("0%")
		case core.StatusNotLoggedIn:
			plain = p.AgentName + " (login)"
			styled = warnCmdStyle.Render(p.AgentName + " (login)")
		}
		sep := 0
		if len(parts) > 0 {
			sep = 3
		}
		if used+sep+len([]rune(plain)) > maxWidth && len(parts) > 0 {
			break
		}
		used += sep + len([]rune(plain))
		parts = append(parts, styled)
	}
	return strings.Join(parts, dimStyle.Render(" · "))
}

func (m Model) renderPriorityProvidersRight(w, maxRows int) string {
	var lines []string
	if m.modelIdx >= len(m.snap.PriorityModels) {
		return ""
	}
	g := m.snap.PriorityModels[m.modelIdx]
	pTag := ""
	if g.Priority > 0 {
		pTag = fmt.Sprintf("[P%d] ", g.Priority)
	}
	lines = append(lines, boldStyle.Render("TOOLS PROVIDING: "+pTag+strings.ToUpper(g.DisplayName)))
	if g.BenchmarkNote != "" {
		lines = append(lines, dimStyle.Render("Benchmark: "+truncate(g.BenchmarkNote, maxInt(16, w-11))))
	}
	lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))

	for i, p := range g.Providers {
		cursor := "  "
		if i == m.providerIdx {
			if m.focus == focusRight {
				cursor = "▸ "
			} else {
				cursor = "• "
			}
		}
		head := fmt.Sprintf("%s%-14s %s", cursor, p.AgentName, renderStatusBadge(p.Status))
		if i == m.providerIdx {
			head = selectedRowStyle.Render(fmt.Sprintf("%s%-14s", cursor, p.AgentName)) + " " + renderStatusBadge(p.Status)
		}
		lines = append(lines, head)
		lines = append(lines, "    Model : "+truncate(p.DisplayName+" ("+p.ModelID+")", maxInt(16, w-12)))

		if p.Status == core.StatusNotLoggedIn {
			lines = append(lines, "    Action: Press [L] or [Enter] to log in ("+warnCmdStyle.Render("$ "+strings.Join(p.LoginCommand, " "))+")")
		} else if len(p.Windows) > 0 {
			for _, win := range p.Windows {
				lines = append(lines, "    "+formatWindowBar(win, maxInt(10, w-34)))
			}
		} else if p.ProbeNote != "" {
			lines = append(lines, "    Check : "+dimStyle.Render(truncate(p.ProbeNote, maxInt(16, w-12))))
		}

		if p.BurnRatePctPerHr != nil && *p.BurnRatePctPerHr > 0.1 {
			lines = append(lines, "    Burn  : "+barAmberStyle.Render(fmt.Sprintf("~%.1f%%/hr", *p.BurnRatePctPerHr)))
		}
		lines = append(lines, "")
		if len(lines) > maxRows-4 {
			break
		}
	}

	if sel := m.selectedProvider(); sel != nil {
		lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))
		if sel.Status == core.StatusNotLoggedIn && len(sel.LoginCommand) > 0 {
			lines = append(lines, boldStyle.Render("LOGIN ([Enter] / [L]): ")+warnCmdStyle.Render("$ "+strings.Join(sel.LoginCommand, " ")))
		} else if len(sel.LaunchCommand) > 0 {
			lines = append(lines, boldStyle.Render("LAUNCH ([Enter]): ")+cmdStyle.Render("$ "+strings.Join(sel.LaunchCommand, " ")))
		}
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderToolsLeft(w, _ int) string {
	var lines []string
	lines = append(lines, boldStyle.Render("INSTALLED CODING TOOLS"))
	lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))

	installed := m.installedAgents()
	for i, ag := range installed {
		cursor := "  "
		if i == m.toolIdx {
			cursor = "▸ "
		}
		row := fmt.Sprintf("%s%-14s %s", cursor, ag.AgentName, renderStatusBadge(ag.Status))
		if i == m.toolIdx {
			row = selectedRowStyle.Render(fmt.Sprintf("%s%-14s", cursor, ag.AgentName)) + " " + renderStatusBadge(ag.Status)
		}
		lines = append(lines, row)
		sub := fmt.Sprintf("%d models", len(ag.Models))
		if ag.Account != "" {
			sub = ag.Account
		} else if ag.Status == core.StatusNotLoggedIn {
			sub = "Press [L] or [Enter] to log in"
		}
		lines = append(lines, "    "+dimStyle.Render(truncate(sub, maxInt(14, w-5))))
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderToolModelsRight(w, maxRows int) string {
	installed := m.installedAgents()
	if m.toolIdx >= len(installed) {
		return dimStyle.Render("No installed tools.")
	}
	ag := installed[m.toolIdx]

	var lines []string
	lines = append(lines, boldStyle.Render(strings.ToUpper(ag.AgentName)+" - LIVE MODELS & QUOTA"))
	if ag.Account != "" {
		lines = append(lines, dimStyle.Render("Account: "+ag.Account+" · Source: "+ag.Source))
	}
	lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))

	if ag.Status == core.StatusNotLoggedIn {
		lines = append(lines, nliBadge.Render("NOT_LOGGED_IN"))
		lines = append(lines, "")
		lines = append(lines, "Press [L] or [Enter] to log in interactively:")
		lines = append(lines, "  $ "+strings.Join(ag.LoginCommand, " "))
		return strings.Join(lines, "\n")
	}

	capRows := maxInt(5, maxRows-6)
	start := 0
	if m.toolModIdx >= capRows {
		start = m.toolModIdx - capRows + 1
	}
	end := minInt(len(ag.Models), start+capRows)
	for i := start; i < end; i++ {
		mod := ag.Models[i]
		cursor := "  "
		if i == m.toolModIdx {
			cursor = "▸ "
		}
		pct := ""
		if mod.RemainingPct != nil {
			pct = fmt.Sprintf(" %5.1f%%", *mod.RemainingPct)
		}
		name := truncate(mod.DisplayName, maxInt(14, w-26))
		lines = append(lines, fmt.Sprintf("%s%-*s%s %s", cursor, maxInt(14, w-26), name, pct, renderStatusBadge(mod.Status)))
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderTipsBottomStrip(w int) string {
	maxTips := minInt(2, len(m.snap.Tips))
	var rows []string
	rows = append(rows, boldStyle.Render("TIPS - GET MORE FREE & TOP BENCHMARK MODELS")+"  "+dimStyle.Render("([t] Open Full Tips & One-Key Install)"))
	for i := 0; i < maxTips; i++ {
		tip := m.snap.Tips[i]
		line := fmt.Sprintf(" %s  %s  %s",
			renderTipBadge(tip),
			truncate(tip.Headline, maxInt(24, (w-28)/2)),
			prioBadge.Render("$ "+truncate(tip.Command, maxInt(20, (w-24)/2))),
		)
		rows = append(rows, line)
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("60")).
		Width(w-2).
		Padding(0, 1).
		Render(strings.Join(rows, "\n"))
}

func (m Model) renderTipsListLeft(w, maxRows int) string {
	var lines []string
	lines = append(lines, boldStyle.Render("TIPS: FREE & TOP CODING TOOLS"))
	lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))

	if len(m.snap.Tips) == 0 {
		lines = append(lines, availBadge.Render("ALL SET")+" Every known coding tool is installed & logged in!")
		return strings.Join(lines, "\n")
	}

	itemsCap := maxInt(3, (maxRows-2)/2)
	start := 0
	if m.tipIdx >= itemsCap {
		start = m.tipIdx - itemsCap + 1
	}
	end := minInt(len(m.snap.Tips), start+itemsCap)

	for i := start; i < end; i++ {
		tip := m.snap.Tips[i]
		cursor := "  "
		if i == m.tipIdx {
			cursor = "▸ "
		}
		nameW := maxInt(12, w-22)
		title := truncate(tip.ToolName, nameW)
		row := fmt.Sprintf("%s%-*s %s", cursor, nameW, title, renderTipBadge(tip))
		if i == m.tipIdx {
			row = selectedRowStyle.Render(fmt.Sprintf("%s%-*s", cursor, nameW, title)) + " " + renderTipBadge(tip)
		}
		lines = append(lines, row)
		lines = append(lines, "    "+dimStyle.Render(truncate("Unlocks: "+strings.Join(tip.UnlocksModels, ", "), maxInt(14, w-5))))
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderTipDetailRight(w, _ int) string {
	if len(m.snap.Tips) == 0 || m.tipIdx >= len(m.snap.Tips) {
		return ""
	}
	tip := m.snap.Tips[m.tipIdx]
	var lines []string
	lines = append(lines, boldStyle.Render(strings.ToUpper(tip.ToolName))+"  "+renderTipBadge(tip))
	lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))
	lines = append(lines, boldStyle.Render(tip.Headline))
	lines = append(lines, "")

	loginReq := "Account sign-in required (free or paid tier)"
	if tip.NoLoginFree {
		loginReq = "NO LOGIN REQUIRED - Free usage works immediately after install!"
	}
	lines = append(lines, boldStyle.Render("Access : ")+loginReq)
	lines = append(lines, boldStyle.Render("Models : ")+strings.Join(tip.UnlocksModels, ", "))
	lines = append(lines, "")
	lines = append(lines, dimStyle.Render(tip.Detail))
	lines = append(lines, "")
	lines = append(lines, dimStyle.Render(strings.Repeat("─", maxInt(10, w))))

	verb := "INSTALL COMMAND"
	if tip.Action == core.TipActionLogin {
		verb = "LOGIN COMMAND"
	}
	lines = append(lines, boldStyle.Render(verb+":"))
	lines = append(lines, "  "+prioBadge.Render("$ "+tip.Command))
	lines = append(lines, "")
	lines = append(lines, dimStyle.Render("[Enter / i] Run command now in terminal   [c] Copy command to clipboard"))
	return strings.Join(lines, "\n")
}

func formatWindowBar(win core.QuotaWindow, barWidth int) string {
	if win.RemainingPct == nil {
		return win.Label
	}
	bw := clampInt(barWidth, 8, 18)
	pct := *win.RemainingPct
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int((pct / 100.0) * float64(bw))
	if pct > 0 && filled == 0 {
		filled = 1
	}

	fillStyle := barGreenStyle
	switch {
	case pct <= 10:
		fillStyle = barRedStyle
	case pct < 35:
		fillStyle = barAmberStyle
	}

	bar := fillStyle.Render(strings.Repeat("█", filled)) + barTrackStyle.Render(strings.Repeat("░", bw-filled))
	pctStr := fillStyle.Render(fmt.Sprintf("%5.1f%%", pct))
	reset := ""
	if win.ResetsInText != "" {
		reset = dimStyle.Render(" · resets " + win.ResetsInText)
	}
	return fmt.Sprintf("%-11s [%s] %s%s", truncate(win.Label, 11), bar, pctStr, reset)
}

func (m Model) renderFooter(_ int) string {
	if m.editPriority {
		return editBanner.Render("PRIORITY EDITOR") + " " +
			dimStyle.Render("[j/k] Select  [J/K or +/-] Move Up/Down  [1-9] Set Exact P#  [0/x] Unprioritize  [b] Benchmark Defaults  [Esc/e] Done")
	}
	if m.tab == tabTips {
		return dimStyle.Render("[j/k] Select Tip  [Enter/i] Install or Login Now  [c] Copy Command  [t/Tab] Back to Models  [r] Refresh  [q] Quit")
	}
	return dimStyle.Render("[j/k] Select  [h/l] Pane  [Enter] Launch/Login  [e] Edit Priority  [t] Tips & Free Tools  [p] Probe  [L] Login  [Tab] View  [r] Refresh  [q] Quit")
}

func truncate(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-1]) + "…"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

package ui

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"planb/internal/ai"
	"planb/internal/config"
	"planb/internal/monitor"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// AIParser is the minimal interface for the optional, on-demand AI client.
type AIParser interface {
	IsEnabled() bool
	SetEnabled(bool)
	ParseCommand(ctx context.Context, input string) (ai.CommandRequest, error)
}

// AIAction matches the structured JSON returned by the AI parser.
type AIAction struct {
	Action string
	ID     string
	Port   int
}

type logEntry struct {
	text    string
	isEcho  bool
	isError bool
}

type tickMsg time.Time
type statsTickMsg time.Time
type portTickMsg time.Time
type tableRow struct {
	tier     string
	id       string
	name     string
	port     int
	pid      int
	status   string
	editable bool
}

type model struct {
	db             *sql.DB
	settings       config.AppSettings
	savedProcesses []config.ManagedProcess
	aiClient       AIParser
	aiRuntime      *ai.Runtime // nil if not yet wired
	appPorts       []monitor.DetectedPort
	osPorts        []monitor.DetectedPort

	currentView  string // "main" | "logs" | "settings"
	focusedPanel string // "table" | "terminal" | "settings_menu" | "settings_content"
	cursor       int
	tableScroll  int

	settingsOptionCursor int
	selectedProcessID    string
	termScroll           int
	cmdHistory           []string
	cmdHistoryIdx        int

	width   int
	height  int
	cpuLoad string
	ramUsed string

	input   textinput.Model
	history []logEntry
	//settings screen ints :
	settingsScroll int
	editingField   string
	editBuffer     string
}

func InitialModel() model {
	ti := textinput.New()
	ti.Placeholder = "Type a command (e.g. settings, logs LH01, start LH01, port LH01 8080)..."
	ti.Focus()
	ti.CharLimit = 0
	ti.Width = 60

	m := model{
		currentView:  "main",
		focusedPanel: "terminal",
		aiRuntime:    ai.NewRuntime(11434),
		input:        ti,
		settings:     config.DefaultSettings(),
		width:        100,
		height:       30,
	}

	if db, err := config.OpenStore(""); err == nil {
		m.db = db
		if s, err := config.LoadSettingsSQL(db); err == nil {
			m.settings = s
		}
		if procs, err := config.ListProcesses(db); err == nil {
			m.savedProcesses = procs
		}
	} else {
		m.addLog("SQLite init warning: "+err.Error(), false, true)
	}

	m.cpuLoad, m.ramUsed = monitor.GetSystemStats()
	m.refreshProcessesAndPorts()

	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, statsTick(), portTick())
}

func statsTick() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return statsTickMsg(t)
	})
}

func portTick() tea.Cmd {
	return tea.Tick(1*time.Second, func(t time.Time) tea.Msg {
		return portTickMsg(t)
	})
}

func (m *model) refreshProcessesAndPorts() {
	if m.db != nil {
		if procs, err := config.ListProcesses(m.db); err == nil {
			m.savedProcesses = procs
		}
	}

	managed := make(map[int32]bool)
	for _, p := range m.savedProcesses {
		if p.PID > 0 {
			managed[int32(p.PID)] = true
		}
	}
	m.appPorts, m.osPorts = monitor.ListListeningPorts(managed)
}

func (m *model) addLog(text string, isEcho, isError bool) {
	m.history = append(m.history, logEntry{
		text:    text,
		isEcho:  isEcho,
		isError: isError,
	})
	if len(m.history) > 100 {
		m.history = m.history[len(m.history)-100:]
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width > 16 {
			m.input.Width = m.width - 16
		}
		return m, nil

	case statsTickMsg:
		m.cpuLoad, m.ramUsed = monitor.GetSystemStats()
		return m, statsTick()

	case portTickMsg:
		m.refreshProcessesAndPorts()
		return m, portTick()

	case tea.KeyMsg:
		// Global exit works from any screen or focus state.
		if msg.String() == "ctrl+c" {
			if m.db != nil {
				_ = m.db.Close()
			}
			return m, tea.Quit
		}

		switch m.currentView {
		case "logs":
			return m.updateLogsView(msg)
		case "settings":
			return m.updateSettingsView(msg)
		default:
			return m.updateMainView(msg)
		}
	}

	if m.focusedPanel == "terminal" {
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

func (m model) updateMainView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	allRows := m.allTableRows()
	total := len(allRows)

	switch msg.String() {
	case "esc":
		if m.db != nil {
			_ = m.db.Close()
		}
		return m, tea.Quit

	case "tab":
		m.focusedPanel = CycleFocus(m.focusedPanel, MainPanels)
		if m.focusedPanel == "terminal" {
			return m, m.input.Focus()
		}
		m.input.Blur()
		return m, nil

	case "up":
		if m.focusedPanel == "table" {
			if total > 0 && m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		}
		if m.focusedPanel == "terminal" {
			if len(m.history) > 0 && m.termScroll < len(m.history)-1 {
				m.termScroll++
			}
			return m, nil
		}

	case "down":
		if m.focusedPanel == "table" {
			if total > 0 && m.cursor < total-1 {
				m.cursor++
			}
			return m, nil
		}
		if m.focusedPanel == "terminal" {
			if m.termScroll > 0 {
				m.termScroll--
			}
			return m, nil
		}

	case "enter":
		if m.focusedPanel == "terminal" {
			val := m.input.Value()
			m.input.SetValue("")
			m.termScroll = 0
			m.processCommand(val)
			return m, nil
		}
		if m.focusedPanel == "table" && total > 0 && m.cursor < total {
			sel := allRows[m.cursor]
			if sel.editable {
				m.selectedProcessID = sel.id
				m.currentView = "logs"
			} else {
				// Read-only inspection for APPS and OS — never touches m.savedProcesses
				m.addLog(fmt.Sprintf("[READ-ONLY %s] %s | PORT:%d | PID:%d (cannot modify unmanaged process)",
					strings.ToUpper(sel.tier), sel.name, sel.port, sel.pid), false, false)
			}
			return m, nil
		}
	}

	// Pass ALL other keys (letters, numbers, space, backspace, arrows) to textinput
	if m.focusedPanel == "terminal" {
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

func (m model) View() string {
	switch m.currentView {
	case "logs":
		return m.LogsView()
	case "settings":
		return m.SettingsView()
	default:
		return m.MainView()
	}
}

func (m model) allTableRows() []tableRow {
	var list []tableRow

	for _, p := range m.savedProcesses {
		status := "OFF"
		if p.PID > 0 {
			status = "ON "
		}
		list = append(list, tableRow{
			tier:     "managed",
			id:       p.ID,
			name:     p.Name,
			port:     p.Port,
			pid:      p.PID,
			status:   status,
			editable: true,
		})
	}

	for _, a := range m.appPorts {
		list = append(list, tableRow{
			tier:     "app",
			id:       "-",
			name:     a.Name,
			port:     a.Port,
			pid:      int(a.PID),
			status:   "LIVE",
			editable: false,
		})
	}

	for _, o := range m.osPorts {
		list = append(list, tableRow{
			tier:     "os",
			id:       "-",
			name:     o.Name,
			port:     o.Port,
			pid:      int(o.PID),
			status:   "SYS",
			editable: false,
		})
	}

	return list
}

func (m model) MainView() string {
	totalWidth := m.width
	if totalWidth < 60 {
		totalWidth = 60
	}
	innerWidth := totalWidth - 4

	// 1. Fixed Header
	header := HeaderStyle.Render(fmt.Sprintf(
		"%s %s | %s  |  CPU: %s  RAM: %s",
		AppName, AppVersion, AppTagline, m.cpuLoad, m.ramUsed,
	))

	// 2. Fixed 50/50 vertical split
	usable := m.height - 6
	if usable < 10 {
		usable = 10
	}
	tableHeight := usable / 2
	termHeight := usable - tableHeight

	// Build rendered lines while tracking which visual line matches m.cursor
	allRows := m.allTableRows()
	cursor := m.cursor
	if cursor >= len(allRows) && len(allRows) > 0 {
		cursor = len(allRows) - 1
	}

	var bodyLines []string
	cursorLine := 0
	lastTier := ""

	for i, r := range allRows {
		if r.tier != lastTier {
			if lastTier != "" {
				bodyLines = append(bodyLines, "")
			}
			switch r.tier {
			case "managed":
				bodyLines = append(bodyLines, TextStyle.Bold(true).Render("[ MANAGED — editable ]"))
			case "app":
				bodyLines = append(bodyLines, TextStyle.Bold(true).Render("[ APPS — read-only ]"))
			case "os":
				bodyLines = append(bodyLines, DimTextStyle.Render("[ OS — read-only ]"))
			}
			lastTier = r.tier
		}

		var statusStyled string
		switch r.status {
		case "ON ":
			statusStyled = SuccessStyle.Render("ON ")
		case "OFF":
			statusStyled = ErrorStyle.Render("OFF")
		default:
			statusStyled = r.status
		}

		lineText := fmt.Sprintf("%-6s %-22s %-8d %-8s %d", r.id, r.name, r.port, statusStyled, r.pid)
		if m.focusedPanel == "table" && i == m.cursor {
			cursorLine = len(bodyLines)
			bodyLines = append(bodyLines, SuccessStyle.Bold(true).Render("➔ ")+lineText)
		} else if r.tier == "os" {
			bodyLines = append(bodyLines, DimTextStyle.Render("  "+lineText))
		} else {
			bodyLines = append(bodyLines, TextStyle.Render("  "+lineText))
		}
	}

	if len(allRows) == 0 {
		bodyLines = append(bodyLines, DimTextStyle.Render("  (no listening processes detected yet)"))
	}

	// Reserve 2 lines at top of table for column header + divider
	colHeader := DimTextStyle.Render(fmt.Sprintf("  %-6s %-22s %-8s %-8s %s", "ID", "NAME", "PORT", "STATUS", "PID"))
	divider := DimTextStyle.Render(strings.Repeat("─", innerWidth-2))

	visibleBody := tableHeight - 2
	if visibleBody < 1 {
		visibleBody = 1
	}

	// Auto-scroll window to keep the selected cursor always visible
	startRow := m.tableScroll
	if cursorLine < startRow {
		startRow = cursorLine
	}
	if cursorLine >= startRow+visibleBody {
		startRow = cursorLine - visibleBody + 1
	}
	if startRow < 0 {
		startRow = 0
	}
	endRow := startRow + visibleBody
	if endRow > len(bodyLines) {
		endRow = len(bodyLines)
	}

	var tableLines []string
	tableLines = append(tableLines, colHeader, divider)
	tableLines = append(tableLines, bodyLines[startRow:endRow]...)
	for len(tableLines) < tableHeight {
		tableLines = append(tableLines, "")
	}

	tableBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(BorderColor(m.focusedPanel == "table")).
		Padding(0, 1).
		Width(totalWidth - 2).
		Height(tableHeight).
		Render(strings.Join(tableLines, "\n"))

	// 3. Fixed 50% Scrollable Terminal
	visibleHistory := termHeight - 1
	if visibleHistory < 1 {
		visibleHistory = 1
	}
	end := len(m.history) - m.termScroll
	if end < 0 {
		end = 0
	}
	start := end - visibleHistory
	if start < 0 {
		start = 0
	}

	var termLines []string
	for _, h := range m.history[start:end] {
		if h.isError {
			termLines = append(termLines, ErrorStyle.Render("! "+h.text))
		} else if h.isEcho {
			termLines = append(termLines, EchoStyle.Render("> "+h.text))
		} else {
			termLines = append(termLines, TextStyle.Render("  "+h.text))
		}
	}
	for len(termLines) < visibleHistory {
		termLines = append([]string{""}, termLines...)
	}
	termLines = append(termLines, "> "+m.input.View())

	termBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(BorderColor(m.focusedPanel == "terminal")).
		Padding(0, 1).
		Width(totalWidth - 2).
		Height(termHeight).
		Render(strings.Join(termLines, "\n"))

	// 4. Fixed Footer
	footer := FooterStyle.Render("[Tab] Switch Pane | [Up/Down] Move/Scroll | [Enter] Inspect/Logs/Run | [Esc] Exit")

	return lipgloss.JoinVertical(lipgloss.Left, header, tableBox, termBox, footer)
}

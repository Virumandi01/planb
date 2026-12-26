package ui

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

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
	ParseCommand(ctx interface{}, input string) (AIAction, error)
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
type model struct {
	db             *sql.DB
	settings       config.AppSettings
	savedProcesses []config.ManagedProcess
	aiClient       AIParser // nil if not yet wired
	appPorts       []monitor.DetectedPort
	osPorts        []monitor.DetectedPort

	currentView          string // "main" | "logs" | "settings"
	focusedPanel         string // "table" | "terminal" | "settings_menu" | "settings_content"
	cursor               int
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

func (m model) updateLogsView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "esc" {
		m.currentView = "main"
		m.focusedPanel = "table"
	}
	return m, nil
}

func (m model) updateMainView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	total := len(m.savedProcesses)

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
			m.cursor = MoveCursor(m.cursor, -1, total)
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
			m.cursor = MoveCursor(m.cursor, 1, total)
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
			m.selectedProcessID = m.savedProcesses[m.cursor].ID
			m.currentView = "logs"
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

func (m model) MainView() string {
	totalWidth := m.width
	if totalWidth < 60 {
		totalWidth = 60
	}
	innerWidth := totalWidth - 4

	// 1. Fixed Header (always pinned at the very top)
	header := HeaderStyle.Render(fmt.Sprintf(
		"%s %s | %s  |  CPU: %s  RAM: %s",
		AppName, AppVersion, AppTagline, m.cpuLoad, m.ramUsed,
	))

	// 2. Fixed 50/50 vertical split (no jumping when pressing Tab)
	// Reserve: 1 header + 1 footer + 4 border lines = 6 lines
	usable := m.height - 6
	if usable < 10 {
		usable = 10
	}
	tableHeight := usable / 2
	termHeight := usable - tableHeight

	// Build all process rows (MANAGED -> APPS -> OS)
	var rows []string
	rows = append(rows, DimTextStyle.Render(fmt.Sprintf("  %-6s %-22s %-8s %-8s %s", "ID", "NAME", "PORT", "STATUS", "PID")))
	rows = append(rows, DimTextStyle.Render(strings.Repeat("─", innerWidth-2)))

	rows = append(rows, TextStyle.Bold(true).Render("[ MANAGED ]"))
	if len(m.savedProcesses) == 0 {
		rows = append(rows, DimTextStyle.Render("  (none saved in SQLite yet)"))
	} else {
		for i, p := range m.savedProcesses {
			status := ErrorStyle.Render("OFF")
			if p.PID > 0 {
				status = SuccessStyle.Render("ON ")
			}
			line := fmt.Sprintf("%-6s %-22s %-8d %-8s %d", p.ID, p.Name, p.Port, status, p.PID)
			if m.focusedPanel == "table" && i == m.cursor {
				rows = append(rows, EchoStyle.Render("➔ "+line))
			} else {
				rows = append(rows, "  "+line)
			}
		}
	}

	rows = append(rows, "", TextStyle.Bold(true).Render("[ APPS ]"))
	if len(m.appPorts) == 0 {
		rows = append(rows, DimTextStyle.Render("  (no listening apps detected)"))
	} else {
		for _, a := range m.appPorts {
			rows = append(rows, TextStyle.Render(fmt.Sprintf("  %-6s %-22s %-8d %-8s %d", "-", a.Name, a.Port, "LIVE", a.PID)))
		}
	}

	if len(m.osPorts) > 0 {
		rows = append(rows, "", DimTextStyle.Render("[ OS ]"))
		for _, o := range m.osPorts {
			rows = append(rows, DimTextStyle.Render(fmt.Sprintf("  %-6s %-22s %-8d %-8s %d", "-", o.Name, o.Port, "SYS", o.PID)))
		}
	}

	// Clamp/slice rows so the Processes box NEVER overflows its 50% height
	if len(rows) > tableHeight {
		rows = rows[:tableHeight]
	}
	for len(rows) < tableHeight {
		rows = append(rows, "")
	}

	tableBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(BorderColor(m.focusedPanel == "table")).
		Padding(0, 1).
		Width(totalWidth - 2).
		Height(tableHeight).
		Render(strings.Join(rows, "\n"))

	// 3. Fixed 50% Terminal Box (scrollable history + prompt pinned at bottom)
	visibleHistory := termHeight - 1 // reserve 1 line for the active prompt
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
	footer := FooterStyle.Render("[Tab] Switch Panel | [Esc] Back | config (settings)")

	return lipgloss.JoinVertical(lipgloss.Left, header, tableBox, termBox, footer)
}

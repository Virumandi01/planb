package ui

import (
	"fmt"
	"strings"

	"planb/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var settingsMenuItems = []string{
	"General & AI",
	"Error Logging",
	"Directories",
	"Help & Commands",
}

var helpCommandsList = []string{
	"home / back             Return to Main Dashboard",
	"settings / config       Open this Settings screen",
	"start <id|name>         Start a saved managed process",
	"stop <id|name>          Stop a saved managed process",
	"port <id|name> <port>   Update port atomically in SQLite",
	"logs <id|name>          Open Process Info & Logs screen",
	"delete <id|name>        Remove process from SQLite",
	"ai on | ai off          Toggle on-demand AI Mode",
	"clear                   Clear terminal history",
}

// updateSettingsView handles all keyboard input for the 70/30 Settings screen.
func (m model) updateSettingsView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	// If editing a URL or directory inline, capture typing directly.
	if m.editingField != "" {
		switch msg.String() {
		case "esc":
			m.editingField = ""
			m.editBuffer = ""
			m.addLog("Edit cancelled.", false, false)
			return m, nil
		case "enter":
			val := strings.TrimSpace(m.editBuffer)
			switch m.editingField {
			case "report_url":
				m.settings.ErrorReportURL = val
				m.saveSettingsMsg("Report URL updated.")
			case "log_dir":
				if val != "" {
					m.settings.LogDir = val
					m.saveSettingsMsg("Log Directory updated.")
				}
			}
			m.editingField = ""
			m.editBuffer = ""
			return m, nil
		case "backspace":
			if len(m.editBuffer) > 0 {
				m.editBuffer = m.editBuffer[:len(m.editBuffer)-1]
			}
			return m, nil
		default:
			if msg.Type == tea.KeyRunes {
				m.editBuffer += string(msg.Runes)
			}
			return m, nil
		}
	}

	switch msg.String() {
	case "esc":
		if m.focusedPanel == "settings_content" {
			m.focusedPanel = "settings_menu"
			return m, nil
		}
		m.currentView = "main"
		m.cursor = 0
		m.settingsOptionCursor = 0
		m.settingsScroll = 0
		m.focusedPanel = "terminal"
		m.addLog("Returned to Main Dashboard.", false, false)
		return m, m.input.Focus()

	case "tab":
		m.focusedPanel = CycleFocus(m.focusedPanel, SettingsPanels)
		if m.focusedPanel == "terminal" {
			return m, m.input.Focus()
		}
		m.input.Blur()
		return m, nil

	case "up":
		switch m.focusedPanel {
		case "settings_menu":
			m.cursor = MoveCursor(m.cursor, -1, len(settingsMenuItems))
			m.settingsOptionCursor = 0
			m.settingsScroll = 0
		case "settings_content":
			m.settingsOptionCursor = MoveCursor(m.settingsOptionCursor, -1, m.settingsOptionCount())
			if m.settingsOptionCursor < m.settingsScroll {
				m.settingsScroll = m.settingsOptionCursor
			}
		case "terminal":
			if len(m.history) > 0 && m.termScroll < len(m.history)-1 {
				m.termScroll++
			}
		}
		return m, nil

	case "down":
		switch m.focusedPanel {
		case "settings_menu":
			m.cursor = MoveCursor(m.cursor, 1, len(settingsMenuItems))
			m.settingsOptionCursor = 0
			m.settingsScroll = 0
		case "settings_content":
			m.settingsOptionCursor = MoveCursor(m.settingsOptionCursor, 1, m.settingsOptionCount())
		case "terminal":
			if m.termScroll > 0 {
				m.termScroll--
			}
		}
		return m, nil

	case "enter", " ":
		if m.focusedPanel == "terminal" {
			val := m.input.Value()
			m.input.SetValue("")
			m.termScroll = 0
			m.processCommand(val)
			return m, nil
		}
		if m.focusedPanel == "settings_menu" {
			m.focusedPanel = "settings_content"
			m.settingsOptionCursor = 0
			m.settingsScroll = 0
			return m, nil
		}
		if m.focusedPanel == "settings_content" {
			m.activateSelectedSetting()
			return m, nil
		}
	}

	if m.focusedPanel == "terminal" {
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

func (m model) settingsOptionCount() int {
	switch m.cursor {
	case 0: // General & AI
		return 1
	case 1: // Error Logging
		return 4 // Error Log toggle, Log Dir edit, HTTP Report toggle, Report URL edit
	case 2: // Directories
		return 1 // Log Directory edit
	case 3: // Help & Commands
		return len(helpCommandsList)
	default:
		return 0
	}
}

func (m *model) activateSelectedSetting() {
	switch m.cursor {
	case 0: // General & AI
		if m.settingsOptionCursor == 0 {
			m.settings.AIEnabled = !m.settings.AIEnabled
			if m.aiClient != nil {
				m.aiClient.SetEnabled(m.settings.AIEnabled)
			}
			m.saveSettingsAndLog("AI Mode", m.settings.AIEnabled)
		}

	case 1: // Error Logging
		switch m.settingsOptionCursor {
		case 0:
			m.settings.ErrorLogEnabled = !m.settings.ErrorLogEnabled
			m.saveSettingsAndLog("Error Log", m.settings.ErrorLogEnabled)
		case 1:
			m.editingField = "log_dir"
			m.editBuffer = m.settings.LogDir
		case 2:
			m.settings.ErrorReportEnabled = !m.settings.ErrorReportEnabled
			m.saveSettingsAndLog("HTTP JSON Report", m.settings.ErrorReportEnabled)
		case 3:
			m.editingField = "report_url"
			m.editBuffer = m.settings.ErrorReportURL
		}

	case 2: // Directories
		if m.settingsOptionCursor == 0 {
			m.editingField = "log_dir"
			m.editBuffer = m.settings.LogDir
		}
	}
}

func (m *model) saveSettingsAndLog(label string, enabled bool) {
	if m.db != nil {
		if err := config.SaveSettingsSQL(m.db, m.settings); err != nil {
			m.addLog("Save failed: "+err.Error(), false, true)
			return
		}
	}
	state := "OFF"
	if enabled {
		state = "ON"
	}
	m.addLog(fmt.Sprintf("%s set to %s.", label, state), false, false)
}

func (m *model) saveSettingsMsg(msg string) {
	if m.db != nil {
		if err := config.SaveSettingsSQL(m.db, m.settings); err != nil {
			m.addLog("Save failed: "+err.Error(), false, true)
			return
		}
	}
	m.addLog(msg, false, false)
}

// SettingsView renders the fixed 70% Settings / 30% Terminal layout.
func (m model) SettingsView() string {
	totalWidth := m.width
	if totalWidth < 60 {
		totalWidth = 60
	}

	header := HeaderStyle.Render(fmt.Sprintf("%s %s | Settings", AppName, AppVersion))

	// Fixed 70/30 split (Header 1 + Footer 1 + 4 border lines = 6)
	usable := m.height - 6
	if usable < 12 {
		usable = 12
	}
	settingsHeight := (usable * 70) / 100
	termHeight := usable - settingsHeight

	menuWidth := 24
	contentWidth := totalWidth - menuWidth - 4

	// Left Sidebar Menu with green pointer
	var menuLines []string
	menuLines = append(menuLines, TextStyle.Bold(true).Render("[ SECTIONS ]"), "")
	for i, item := range settingsMenuItems {
		if i == m.cursor {
			menuLines = append(menuLines, SuccessStyle.Bold(true).Render("➔ "+item))
		} else {
			menuLines = append(menuLines, TextStyle.Render("  "+item))
		}
	}
	for len(menuLines) < settingsHeight {
		menuLines = append(menuLines, "")
	}
	if len(menuLines) > settingsHeight {
		menuLines = menuLines[:settingsHeight]
	}

	menuBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(BorderColor(m.focusedPanel == "settings_menu")).
		Padding(0, 1).
		Width(menuWidth).
		Height(settingsHeight).
		Render(strings.Join(menuLines, "\n"))

	// Right Content Pane
	contentLines := m.renderSettingsContentLines(settingsHeight)
	if len(contentLines) > settingsHeight {
		contentLines = contentLines[:settingsHeight]
	}
	for len(contentLines) < settingsHeight {
		contentLines = append(contentLines, "")
	}

	contentBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(BorderColor(m.focusedPanel == "settings_content")).
		Padding(0, 1).
		Width(contentWidth).
		Height(settingsHeight).
		Render(strings.Join(contentLines, "\n"))

	middle := lipgloss.JoinHorizontal(lipgloss.Top, menuBox, contentBox)

	// Bottom 30% Scrollable Terminal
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

	footer := FooterStyle.Render("[Tab] Switch Pane | [Up/Down] Move | [Enter] Toggle/Edit | [Esc] Back")

	return lipgloss.JoinVertical(lipgloss.Left, header, middle, termBox, footer)
}

func (m model) renderSettingsContentLines(maxHeight int) []string {
	switch m.cursor {
	case 0: // General & AI
		return []string{
			TextStyle.Bold(true).Render("[ GENERAL & AI ]"),
			"",
			m.renderGreenOption(0, fmt.Sprintf("AI Mode (On-Demand)   %s", RenderToggleBox(m.settings.AIEnabled, "ON", "OFF"))),
			"",
			DimTextStyle.Render("When ON, plain English commands run via the AI parser."),
			DimTextStyle.Render("When OFF, AI uses 0 MB RAM."),
		}

	case 1: // Error Logging & HTTP JSON Forwarder
		logDirVal := m.settings.LogDir
		if m.editingField == "log_dir" {
			logDirVal = m.editBuffer + "_"
		}
		urlVal := m.settings.ErrorReportURL
		if m.editingField == "report_url" {
			urlVal = m.editBuffer + "_"
		} else if strings.TrimSpace(urlVal) == "" {
			urlVal = "(press Enter to set URL)"
		}

		return []string{
			TextStyle.Bold(true).Render("[ ERROR LOGGING & HTTP REPORT ]"),
			"",
			m.renderGreenOption(0, fmt.Sprintf("Save Errors to Disk   %s", RenderToggleBox(m.settings.ErrorLogEnabled, "ON", "OFF"))),
			m.renderGreenOption(1, fmt.Sprintf("Log Directory       : %s", logDirVal)),
			"",
			m.renderGreenOption(2, fmt.Sprintf("HTTP JSON Report      %s", RenderToggleBox(m.settings.ErrorReportEnabled, "ON", "OFF"))),
			m.renderGreenOption(3, fmt.Sprintf("Report URL (POST)   : %s", urlVal)),
			"",
			DimTextStyle.Render("Receiving Server JSON Format (POST application/json):"),
			DimTextStyle.Render(`  { "process": "<name>", "port": 8080, "error": "<msg>" }`),
		}

	case 2: // Directories
		logDirVal := m.settings.LogDir
		if m.editingField == "log_dir" {
			logDirVal = m.editBuffer + "_"
		}
		return []string{
			TextStyle.Bold(true).Render("[ DIRECTORIES ]"),
			"",
			m.renderGreenOption(0, fmt.Sprintf("Log Directory       : %s", logDirVal)),
			"",
			DimTextStyle.Render("SQLite DB : ~/.planb/planb.db (WAL, ~256 KB cache)"),
		}

	default: // Help & Commands (scrollable)
		lines := []string{
			TextStyle.Bold(true).Render("[ HELP & COMMANDS ]"),
			"",
		}
		visible := maxHeight - 2
		if visible < 1 {
			visible = 1
		}
		start := m.settingsScroll
		if m.settingsOptionCursor >= start+visible {
			start = m.settingsOptionCursor - visible + 1
		}
		end := start + visible
		if end > len(helpCommandsList) {
			end = len(helpCommandsList)
		}
		for i := start; i < end; i++ {
			lines = append(lines, m.renderGreenOption(i, helpCommandsList[i]))
		}
		return lines
	}
}

func (m model) renderGreenOption(index int, text string) string {
	if m.focusedPanel == "settings_content" && m.settingsOptionCursor == index {
		return SuccessStyle.Bold(true).Render("➔ " + text)
	}
	return TextStyle.Render("  " + text)
}

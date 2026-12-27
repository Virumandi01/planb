package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"planb/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// updateLogsView handles keys on the 50/20/30 Process Info & Logs screen
// and the separate full-screen timestamped Logs / Errors view.
func (m model) updateLogsView(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	// Separate Full Timestamped Logs sub-view
	if m.focusedPanel == "full_logs" {
		switch msg.String() {
		case "esc", "b", "q":
			m.focusedPanel = "terminal"
			return m, m.input.Focus()
		}
		return m, nil
	}

	switch msg.String() {
	case "esc":
		m.currentView = "main"
		m.focusedPanel = "terminal"
		m.addLog("Returned to Main Dashboard.", false, false)
		return m, m.input.Focus()

	case "tab":
		switch m.focusedPanel {
		case "terminal":
			m.focusedPanel = "logs_tab"
			m.input.Blur()
			return m, nil
		default:
			m.focusedPanel = "terminal"
			return m, m.input.Focus()
		}

	case "f":
		// Quick shortcut to open full timestamped logs when not typing
		if m.focusedPanel != "terminal" {
			m.focusedPanel = "full_logs"
			m.input.Blur()
			return m, nil
		}

	case "up":
		if m.focusedPanel == "terminal" {
			if len(m.history) > 0 && m.termScroll < len(m.history)-1 {
				m.termScroll++
			}
			return m, nil
		}

	case "down":
		if m.focusedPanel == "terminal" {
			if m.termScroll > 0 {
				m.termScroll--
			}
			return m, nil
		}

	case "enter":
		if m.focusedPanel == "logs_tab" {
			m.focusedPanel = "full_logs"
			m.input.Blur()
			return m, nil
		}
		if m.focusedPanel == "terminal" {
			val := strings.TrimSpace(m.input.Value())
			m.input.SetValue("")
			m.termScroll = 0
			if strings.ToLower(val) == "full" || strings.ToLower(val) == "fulllogs" {
				m.focusedPanel = "full_logs"
				m.input.Blur()
				return m, nil
			}
			m.processCommand(val)
			return m, nil
		}
	}

	if m.focusedPanel == "terminal" {
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

// LogsView renders either the 50/20/30 Info+Logs+Terminal screen
// or the separate Full Timestamped Logs / Errors view.
func (m model) LogsView() string {
	totalWidth := m.width
	if totalWidth < 60 {
		totalWidth = 60
	}

	logDir := m.settings.LogDir
	if logDir == "" {
		home, _ := os.UserHomeDir()
		logDir = filepath.Join(home, ".planb", "logs")
	}

	var proc config.ManagedProcess
	found := false
	if m.db != nil && m.selectedProcessID != "" {
		if p, err := config.GetProcess(m.db, m.selectedProcessID); err == nil {
			proc = p
			found = true
		}
	}

	logPath := filepath.Join(logDir, proc.ID+"_logs.log")
	errPath := filepath.Join(logDir, proc.ID+"_err.log")

	// Separate Full Timestamped Logs & Errors screen
	if m.focusedPanel == "full_logs" {
		header := HeaderStyle.Render(fmt.Sprintf("%s %s | Full Logs & Errors: %s", AppName, AppVersion, m.selectedProcessID))
		usable := m.height - 4
		if usable < 10 {
			usable = 10
		}
		sectionMax := (usable / 2) - 2
		if sectionMax < 2 {
			sectionMax = 2
		}

		var fullLines []string
		fullLines = append(fullLines, TextStyle.Bold(true).Render("LOGS — "+logPath))
		if entries := tailFileLines(logPath, sectionMax); len(entries) > 0 {
			for _, l := range entries {
				fullLines = append(fullLines, TextStyle.Render("  "+l))
			}
		} else {
			fullLines = append(fullLines, DimTextStyle.Render("  (no logs recorded yet)"))
		}

		fullLines = append(fullLines, "", ErrorStyle.Bold(true).Render("ERRORS — "+errPath))
		if entries := tailFileLines(errPath, sectionMax); len(entries) > 0 {
			for _, l := range entries {
				fullLines = append(fullLines, ErrorStyle.Render("  "+l))
			}
		} else {
			fullLines = append(fullLines, DimTextStyle.Render("  (no errors recorded)"))
		}

		if len(fullLines) > usable {
			fullLines = fullLines[len(fullLines)-usable:]
		}
		for len(fullLines) < usable {
			fullLines = append(fullLines, "")
		}

		box := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(BorderColor(true)).
			Padding(0, 1).
			Width(totalWidth - 2).
			Height(usable).
			Render(strings.Join(fullLines, "\n"))

		footer := FooterStyle.Render("[Esc / b / q] Back to Process Info & Logs")
		return lipgloss.JoinVertical(lipgloss.Left, header, box, footer)
	}

	// Standard 50% Info / 20% Latest Logs / 30% Terminal split
	// Reserve 1 header + 1 footer + 6 border lines = 8
	usable := m.height - 8
	if usable < 15 {
		usable = 15
	}
	infoHeight := (usable * 50) / 100
	logsHeight := (usable * 20) / 100
	if logsHeight < 4 {
		logsHeight = 4
	}
	termHeight := usable - infoHeight - logsHeight
	if termHeight < 4 {
		termHeight = 4
	}

	header := HeaderStyle.Render(fmt.Sprintf("%s %s | Managed Process: %s", AppName, AppVersion, m.selectedProcessID))

	// --- Top 50%: Complete Process Info Box ---
	var infoLines []string
	if !found {
		infoLines = append(infoLines, ErrorStyle.Render("Process not found in SQLite: "+m.selectedProcessID))
	} else {
		status := ErrorStyle.Render("OFF")
		if proc.PID > 0 {
			status = SuccessStyle.Render("ON")
		}
		autoStart := "NO (manual)"
		if proc.AutoStart {
			autoStart = "YES (system default)"
		}
		startedAt := proc.StartedAt
		if startedAt == "" {
			startedAt = "-"
		}
		updatedAt := proc.UpdatedAt
		if updatedAt == "" {
			updatedAt = "-"
		}
		infoLines = append(infoLines,
			TextStyle.Bold(true).Render("Process Info"),
			DimTextStyle.Render(strings.Repeat("─", totalWidth-6)),
			fmt.Sprintf("  ID            : %s", proc.ID),
			fmt.Sprintf("  Name          : %s", proc.Name),
			fmt.Sprintf("  Status        : %s", status),
			fmt.Sprintf("  PID           : %d", proc.PID),
			fmt.Sprintf("  Port          : %d", proc.Port),
			fmt.Sprintf("  Location      : %s", proc.Location),
			fmt.Sprintf("  Command       : %s", proc.Command),
			fmt.Sprintf("  Startup Delay : %ds", proc.StartupDelay),
			fmt.Sprintf("  Auto-Start    : %s", autoStart),
			fmt.Sprintf("  Started At    : %s", startedAt),
			fmt.Sprintf("  Updated At    : %s", updatedAt),
		)
	}
	if len(infoLines) > infoHeight {
		infoLines = infoLines[:infoHeight]
	}
	for len(infoLines) < infoHeight {
		infoLines = append(infoLines, "")
	}
	infoBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(BorderColor(false)).
		Padding(0, 1).
		Width(totalWidth - 2).
		Height(infoHeight).
		Render(strings.Join(infoLines, "\n"))

	// --- Middle 20%: Latest Logs + [ Full Logs ] Tab ---
	tabLabel := "[ Full Logs (Tab -> Enter) ]"
	if m.focusedPanel == "logs_tab" {
		tabLabel = SuccessStyle.Bold(true).Render("➔ [ Full Logs — Press Enter ]")
	}

	maxPreview := logsHeight - 2
	if maxPreview < 1 {
		maxPreview = 1
	}
	var logLines []string
	logLines = append(logLines, TextStyle.Bold(true).Render("Latest Logs  ")+"  "+tabLabel)

	entries := tailFileLines(logPath, maxPreview)
	if len(entries) == 0 {
		logLines = append(logLines, DimTextStyle.Render("  (no logs yet)"))
	} else {
		for _, l := range entries {
			logLines = append(logLines, TextStyle.Render("  "+l))
		}
	}
	for len(logLines) < logsHeight {
		logLines = append(logLines, "")
	}
	logsBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(BorderColor(m.focusedPanel == "logs_tab")).
		Padding(0, 1).
		Width(totalWidth - 2).
		Height(logsHeight).
		Render(strings.Join(logLines, "\n"))

	// --- Bottom 30%: Fixed Terminal ---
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

	footer := FooterStyle.Render("[Tab] Focus Full Logs Tab | [Enter] Run / Open | Type 'full' for Full Logs | [Esc] Back")
	return lipgloss.JoinVertical(lipgloss.Left, header, infoBox, logsBox, termBox, footer)
}

func tailFileLines(path string, maxLines int) []string {
	if maxLines <= 0 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	raw := strings.TrimRight(string(data), "\r\n")
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, "\n")
	if len(parts) > maxLines {
		parts = parts[len(parts)-maxLines:]
	}
	return parts
}

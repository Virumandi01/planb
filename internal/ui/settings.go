package ui

import (
	"fmt"
	"strings"

	"planb/internal/config"

	"github.com/charmbracelet/lipgloss"
)

var settingsMenuItems = []string{
	"General Settings",
	"Cloudflare Network",
	"System Directories",
	"Help & Commands",
}

func (m model) SettingsView() string {
	totalWidth := m.width - 4
	if totalWidth < 88 {
		totalWidth = 88
	}
	leftWidth := 26
	rightWidth := totalWidth - leftWidth - 2
	if rightWidth < 50 {
		rightWidth = 50
	}

	menuBorder := lipgloss.Color("240")
	termBorder := lipgloss.Color("240")
	if m.focusedPanel == "settings_menu" {
		menuBorder = lipgloss.Color("39") // Highlighted Cyan
	} else {
		termBorder = lipgloss.Color("39")
	}

	menuBoxStyle := lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(menuBorder).
		Padding(0, 1).
		Width(leftWidth)

	contentBoxStyle := lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("69")).
		Padding(0, 1).
		Width(rightWidth)

	header := titleStyle.Render("PLAN-B MANAGEMENT SYSTEM | Settings & Configuration")
	s, _ := config.LoadSettings()

	// 1. Dynamic Navigation Menu (Left Pane)
	var menuLines []string
	menuLines = append(menuLines, "[ NAVIGATION ]", "")
	for i, item := range settingsMenuItems {
		if i == m.cursor {
			if m.focusedPanel == "settings_menu" {
				menuLines = append(menuLines, lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true).Render("➔ "+item))
			} else {
				menuLines = append(menuLines, "➔ "+item)
			}
		} else {
			menuLines = append(menuLines, "  "+item)
		}
	}
	menuBox := menuBoxStyle.Render(textStyle.Render(strings.Join(menuLines, "\n")))

	// 2. Dynamic Details (Right Pane)
	var contentBody string
	switch m.cursor {
	case 0: // General Settings
		healthStatus := "OFF (Manual Only)"
		if s.AutoHealthCheck {
			healthStatus = "ON (Active RAM Usage)"
		}
		contentBody = "[ GENERAL SETTINGS ]\n\n" +
			fmt.Sprintf("Auto-Health Checker  : %s\n", healthStatus) +
			fmt.Sprintf("AI Mode              : OFF (Toggle with 'ai on' / 'ai off')\n")
	case 1: // Cloudflare Network
		contentBody = "[ CLOUDFLARE NETWORK ]\n\n" +
			fmt.Sprintf("Cloudflare Tunnel ID : %s\n", s.CloudflareTunnelID) +
			"Status               : Configured in local settings\n"
	case 2: // System Directories
		contentBody = "[ SYSTEM DIRECTORIES ]\n\n" +
			fmt.Sprintf("Logs Directory       : %s\n", s.LogsLocation) +
			fmt.Sprintf("Host Book Location   : %s\n", s.HostBookLocation)
	case 3: // Help & Commands
		contentBody = "[ HELP & COMMANDS ]\n\n" +
			"start <Name> <Cmd>   : Launch background process\n" +
			"stop <ID>            : Stop running instance\n" +
			"delete <ID>          : Remove instance from registry\n" +
			"logs <ID> / info <ID>: Inspect logs or metadata\n" +
			"home / back          : Return to main dashboard"
	default:
		contentBody = "[ SETTINGS ]\n\nSelect an option from the left menu."
	}
	contentBox := contentBoxStyle.Render(textStyle.Render(contentBody))

	settingsArea := lipgloss.JoinHorizontal(lipgloss.Top, menuBox, contentBox)

	// 3. Embedded Terminal
	terminalTitle := "╭──── TERMINAL ──● SETTINGS OVERRIDE ─"
	fillCount := totalWidth - len([]rune(terminalTitle)) + 1
	if fillCount < 0 {
		fillCount = 0
	}
	topLine := lipgloss.NewStyle().Foreground(termBorder).Render(terminalTitle + strings.Repeat("─", fillCount) + "╮")

	historyLines := ""
	emptyLinesNeeded := 4 - len(m.history)
	for i := 0; i < emptyLinesNeeded; i++ {
		historyLines += "\n"
	}
	for _, msg := range m.history {
		if msg.isCmd {
			historyLines += echoStyle.Render("PLAN-B > "+msg.text) + "\n"
		} else if msg.isErr {
			historyLines += errorStyle.Render(">> "+msg.text) + "\n"
		} else {
			historyLines += successStyle.Render(">> "+msg.text) + "\n"
		}
	}

	finalInputBox := topLine + "\n" + lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, true, true, true).
		BorderForeground(termBorder).
		Width(totalWidth-1).
		Render(historyLines+m.input.View())

	footer := textStyle.Render("Controls: [Tab] Menu/Terminal | [Up/Down] Navigate | [Esc] Home | [Ctrl+C] Exit")
	footerBox := baseStyle.Width(totalWidth - 1).Render(footer)

	return lipgloss.JoinVertical(lipgloss.Left, header, settingsArea, finalInputBox, footerBox)
}

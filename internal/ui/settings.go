package ui

import (
	"fmt"
	"strings"

	"planb/internal/config"

	"github.com/charmbracelet/lipgloss"
)

var (
	menuBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("240")).
			PaddingRight(2).
			Width(25)

	contentBoxStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("69")).
			PaddingRight(2).
			Width(62)
)

func (m model) SettingsView() string {
	header := titleStyle.Render("PLAN-B MANAGEMENT SYSTEM | Settings & Configuration")

	s, _ := config.LoadSettings()

	// 1. Navigation Menu (Left Pane)
	menuText := textStyle.Render(
		"[ NAVIGATION ]\n\n" +
			"➔  General Settings\n" +
			"   Cloudflare Network\n" +
			"   System Directories\n" +
			"   Help & Commands\n",
	)
	menuBox := menuBoxStyle.Render(menuText)

	// 2. Details (Right Pane)
	healthStatus := "OFF (Manual Only)"
	if s.AutoHealthCheck {
		healthStatus = "ON (Active Ram Usage)"
	}

	contentText := textStyle.Render(
		"[ GENERAL SETTINGS ]\n\n" +
			fmt.Sprintf("Auto-Health Checker  : %s\n", healthStatus) +
			fmt.Sprintf("Cloudflare Tunnel ID : %s\n\n", s.CloudflareTunnelID) +
			"[ SYSTEM DIRECTORIES ]\n\n" +
			fmt.Sprintf("Logs Directory       : %s\n", s.LogsLocation) +
			fmt.Sprintf("Host Book Location   : %s\n", s.HostBookLocation),
	)
	contentBox := contentBoxStyle.Render(contentText)

	settingsArea := lipgloss.JoinHorizontal(lipgloss.Top, menuBox, contentBox)

	// Embedded Terminal
	terminalTitle := "╭──── TERMINAL ──● SETTINGS OVERRIDE ─"
	targetTotalWidth := 89
	fillCount := targetTotalWidth - len([]rune(terminalTitle)) - 1
	if fillCount < 0 {
		fillCount = 0
	}
	topLine := terminalTitle + strings.Repeat("─", fillCount) + "╮"
	topLine = lipgloss.NewStyle().Foreground(lipgloss.Color("69")).Render(topLine)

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
		BorderForeground(lipgloss.Color("69")).Width(87).Render(historyLines+m.input.View())

	footer := textStyle.Render("Controls: Type 'home' to return | [Esc/Ctrl+C] Exit.")
	footerBox := baseStyle.Render(footer)

	return lipgloss.JoinVertical(lipgloss.Left, header, settingsArea, finalInputBox, footerBox)
}

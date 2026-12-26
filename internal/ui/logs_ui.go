package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"planb/internal/config"

	"github.com/charmbracelet/lipgloss"
)

// LogsView renders the dedicated Process Logs & Info screen.
func (m model) LogsView() string {
	totalWidth := m.width - 4
	if totalWidth < 80 {
		totalWidth = 80
	}

	header := HeaderStyle.Render(fmt.Sprintf("%s %s | Process Info & Logs (%s)", AppName, AppVersion, m.selectedProcessID))

	// Look up the selected process in SQLite details (loaded in memory).
	var found *config.ManagedProcess
	for i := range m.savedProcesses {
		p := &m.savedProcesses[i]
		if p.ID == m.selectedProcessID || p.Name == m.selectedProcessID {
			found = p
			break
		}
	}

	var infoLines []string
	if found != nil {
		autoStr := "OFF"
		if found.AutoStart {
			autoStr = "ON"
		}
		infoLines = []string{
			fmt.Sprintf("ID            : %s", found.ID),
			fmt.Sprintf("Name          : %s", found.Name),
			fmt.Sprintf("Location      : %s", found.Location),
			fmt.Sprintf("Command       : %s", found.Command),
			fmt.Sprintf("Port          : %d", found.Port),
			fmt.Sprintf("Startup Delay : %ds", found.StartupDelay),
			fmt.Sprintf("Auto-Start    : %s", autoStr),
			fmt.Sprintf("PID           : %d", found.PID),
			fmt.Sprintf("Started At    : %s", valueOrDash(found.StartedAt)),
		}
	} else {
		infoLines = []string{
			fmt.Sprintf("Target : %s", m.selectedProcessID),
			"Type   : Detected App (no SQLite record)",
		}
	}

	infoBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(ColorCyan).
		Padding(0, 1).
		Width(totalWidth - 2).
		Render(TextStyle.Render("[ PROCESS DETAILS ]\n\n" + strings.Join(infoLines, "\n")))

	logContent := readProcessLogTail(m.settings.LogDir, m.selectedProcessID, 15)
	logBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(ColorBlue).
		Padding(0, 1).
		Width(totalWidth - 2).
		Render(TextStyle.Render("[ LOG OUTPUT ]\n\n" + logContent))

	footer := FooterStyle.Render("Controls: [Esc] Back to Dashboard | [Ctrl+C] Exit")

	return lipgloss.JoinVertical(lipgloss.Left, header, infoBox, logBox, footer)
}

func valueOrDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func readProcessLogTail(logDir, target string, maxLines int) string {
	if logDir == "" || target == "" {
		return "(no log directory configured)"
	}

	// Check process-specific log first, fall back to errors.log filtered by target name.
	candidates := []string{
		filepath.Join(logDir, target+".log"),
		filepath.Join(logDir, "errors.log"),
	}

	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
			continue
		}
		if len(lines) > maxLines {
			lines = lines[len(lines)-maxLines:]
		}
		return strings.Join(lines, "\n")
	}

	return "(no logs found yet for " + target + ")"
}

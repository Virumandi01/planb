package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"planb/internal/config"
	"planb/internal/logs"
)

// processCommand is the single command router for the embedded terminal
// across both the Main and Settings screens.
func (m *model) processCommand(raw string) {
	input := strings.TrimSpace(raw)
	if input == "" {
		return
	}

	m.addLog(input, true, false)
	parts := strings.Fields(input)
	cmd := strings.ToLower(parts[0])

	switch cmd {
	case "home", "back":
		m.currentView = "main"
		m.focusedPanel = "terminal"
		m.input.Focus()
		m.addLog("Returned to Main Dashboard.", false, false)

	case "settings", "config":
		m.currentView = "settings"
		m.cursor = 0
		m.settingsOptionCursor = 0
		m.focusedPanel = "settings_menu"
		m.input.Blur()
		m.addLog("Opened Settings.", false, false)

	case "clear":
		m.history = nil

	case "ai":
		m.handleAICommand(parts[1:])

	case "start":
		m.handleStartCommand(parts[1:])

	case "stop":
		m.handleStopCommand(parts[1:])

	case "delete", "rm":
		m.handleDeleteCommand(parts[1:])

	case "port":
		m.handlePortUpdateCommand(parts[1:])

	case "logs", "info":
		m.handleOpenLogsCommand(parts[1:])

	default:
		// If AI Mode is ON, treat unknown input as a natural-language command.
		if m.settings.AIEnabled && m.aiClient != nil && m.aiClient.IsEnabled() {
			m.handleNaturalLanguage(input)
			return
		}
		m.addLog("Unknown command. Type 'settings', 'start', 'stop', 'port', 'logs', or 'ai on'.", false, true)
	}
}

func (m *model) handleAICommand(args []string) {
	if len(args) == 0 {
		state := "OFF"
		if m.settings.AIEnabled {
			state = "ON"
		}
		m.addLog("AI Mode is "+state+". Use 'ai on' or 'ai off'.", false, false)
		return
	}

	switch strings.ToLower(args[0]) {
	case "on":
		m.settings.AIEnabled = true
		if m.aiClient != nil {
			m.aiClient.SetEnabled(true)
		}
		_ = config.SaveSettingsSQL(m.db, m.settings)
		m.addLog("AI Mode enabled.", false, false)
	case "off":
		m.settings.AIEnabled = false
		if m.aiClient != nil {
			m.aiClient.SetEnabled(false)
		}
		_ = config.SaveSettingsSQL(m.db, m.settings)
		m.addLog("AI Mode disabled (0 MB overhead).", false, false)
	default:
		m.addLog("Usage: ai on | ai off", false, true)
	}
}

func (m *model) handleStartCommand(args []string) {
	if len(args) < 1 {
		m.addLog("Usage: start <id|name>", false, true)
		return
	}
	target := args[0]
	// Wire to engine.StartDetached here once store/daemon step is connected.
	m.addLog(fmt.Sprintf("Queued start for %s.", target), false, false)
}

func (m *model) handleStopCommand(args []string) {
	if len(args) < 1 {
		m.addLog("Usage: stop <id|name>", false, true)
		return
	}
	target := args[0]
	// Wire to engine.StopInstance here once store/daemon step is connected.
	m.addLog(fmt.Sprintf("Queued stop for %s.", target), false, false)
}

func (m *model) handleDeleteCommand(args []string) {
	if len(args) < 1 {
		m.addLog("Usage: delete <id|name>", false, true)
		return
	}
	target := args[0]
	if err := config.DeleteProcess(m.db, target); err != nil {
		logs.ReportError(m.settings, target, 0, err.Error())
		m.addLog("Delete failed: "+err.Error(), false, true)
		return
	}
	m.addLog(fmt.Sprintf("Deleted %s from database.", target), false, false)
}

func (m *model) handlePortUpdateCommand(args []string) {
	if len(args) < 2 {
		m.addLog("Usage: port <id|name> <port_number>", false, true)
		return
	}
	target := args[0]
	port, err := strconv.Atoi(args[1])
	if err != nil || port <= 0 || port > 65535 {
		m.addLog("Invalid port number.", false, true)
		return
	}
	if err := config.UpdatePort(m.db, target, port); err != nil {
		logs.ReportError(m.settings, target, port, err.Error())
		m.addLog("Port update failed: "+err.Error(), false, true)
		return
	}
	m.addLog(fmt.Sprintf("Updated %s to port %d.", target, port), false, false)
}

func (m *model) handleOpenLogsCommand(args []string) {
	if len(args) < 1 {
		m.addLog("Usage: logs <id|name>", false, true)
		return
	}
	m.selectedProcessID = args[0]
	m.currentView = "logs"
	m.addLog(fmt.Sprintf("Viewing logs for %s.", args[0]), false, false)
}

func (m *model) handleNaturalLanguage(input string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	req, err := m.aiClient.ParseCommand(ctx, input)
	if err != nil {
		logs.ReportError(m.settings, "ai", 0, err.Error())
		m.addLog("AI error: "+err.Error(), false, true)
		return
	}

	switch req.Action {
	case "start":
		m.handleStartCommand([]string{req.ID})
	case "stop":
		m.handleStopCommand([]string{req.ID})
	case "delete":
		m.handleDeleteCommand([]string{req.ID})
	case "port":
		if req.Port > 0 {
			m.handlePortUpdateCommand([]string{req.ID, strconv.Itoa(req.Port)})
		}
	case "info":
		m.handleOpenLogsCommand([]string{req.ID})
	default:
		m.addLog(fmt.Sprintf("AI parsed unsupported action: %s", req.Action), false, true)
	}
}

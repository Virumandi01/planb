package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"planb/internal/ai"
	"planb/internal/config"
	"planb/internal/engine"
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
		if len(parts) < 2 {
			m.addLog("Usage: ai on | ai off", false, true)
			return
		}
		switch strings.ToLower(parts[1]) {
		case "on":
			m.addLog("Starting bundled local AI (llama-server)...", false, false)
			if err := m.aiRuntime.Start(); err != nil {
				m.addLog("AI start failed: "+err.Error(), false, true)
				return
			}
			m.settings.AIEnabled = true
			if m.aiClient != nil {
				m.aiClient.SetEnabled(true)
			}
			m.addLog("Local AI is ON (127.0.0.1:11434).", false, false)

		case "off":
			_ = m.aiRuntime.Stop()
			m.settings.AIEnabled = false
			if m.aiClient != nil {
				m.aiClient.SetEnabled(false)
			}
			m.addLog("Local AI stopped (0 MB RAM).", false, false)

		default:
			m.addLog("Usage: ai on | ai off", false, true)
		}

	case "add":
		m.handleAddCommand(parts[1:])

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
		// Always try fast local rules first (0 MB extra RAM).
		if req, ok := ai.ParseFast(input); ok {
			m.handleNaturalLanguage(input)
			_ = req
			return
		}
		// Fall back to the local 300–500 MB LLM only when AI Mode is ON.
		if m.settings.AIEnabled && m.aiClient != nil && m.aiClient.IsEnabled() {
			m.handleNaturalLanguage(input)
			return
		}
		m.addLog("Unknown command. Type 'add', 'start', 'stop', 'port', 'delete', 'logs', 'settings', or 'ai on'.", false, true)
	}

}

func (m *model) handleAddCommand(args []string) {
	if m.db == nil {
		m.addLog("SQLite database is not initialized.", false, true)
		return
	}
	if len(args) < 3 {
		m.addLog("Usage: add <id> <name> <command...>", false, true)
		return
	}

	id := strings.ToUpper(strings.TrimSpace(args[0]))
	name := strings.TrimSpace(args[1])
	command := strings.Join(args[2:], " ")
	cwd, _ := os.Getwd()

	p := config.ManagedProcess{
		ID:       id,
		Name:     name,
		Location: cwd,
		Command:  command,
		Port:     0,
		PID:      0,
	}

	if err := config.SaveProcess(m.db, p); err != nil {
		logs.ReportError(m.settings, id, 0, err.Error())
		m.addLog("Add failed: "+err.Error(), false, true)
		return
	}

	m.refreshProcessesAndPorts()
	m.addLog(fmt.Sprintf("Saved %s (%s) in SQLite.", id, name), false, false)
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
	if m.db == nil {
		m.addLog("SQLite database is not initialized.", false, true)
		return
	}
	target := args[0]
	p, err := config.GetProcess(m.db, target)
	if err != nil {
		m.addLog(fmt.Sprintf("Managed process %q not found (APPS/OS are read-only).", target), false, true)
		return
	}
	if p.PID > 0 {
		m.addLog(fmt.Sprintf("%s (%s) is already running (PID %d).", p.ID, p.Name, p.PID), false, false)
		return
	}

	logDir := m.settings.LogDir
	if logDir == "" {
		home, _ := os.UserHomeDir()
		logDir = filepath.Join(home, ".planb", "logs")
	}
	_ = os.MkdirAll(logDir, 0755)
	outLog := filepath.Join(logDir, p.ID+"_logs.log")
	errLog := filepath.Join(logDir, p.ID+"_err.log")

	pid, err := engine.StartDetached(p.Command, p.Location, outLog, errLog)

	if err := config.UpdatePID(m.db, p.ID, pid); err != nil {
		logs.ReportError(m.settings, p.ID, p.Port, err.Error())
		m.addLog("Started PID "+strconv.Itoa(pid)+" but DB update failed: "+err.Error(), false, true)
		return
	}

	m.refreshProcessesAndPorts()
	m.addLog(fmt.Sprintf("Started %s (%s) -> PID %d | logs: %s", p.ID, p.Name, pid, outLog), false, false)
}

func (m *model) handleStopCommand(args []string) {
	if len(args) < 1 {
		m.addLog("Usage: stop <id|name>", false, true)
		return
	}
	if m.db == nil {
		m.addLog("SQLite database is not initialized.", false, true)
		return
	}
	target := args[0]
	p, err := config.GetProcess(m.db, target)
	if err != nil {
		m.addLog(fmt.Sprintf("Managed process %q not found (APPS/OS are read-only).", target), false, true)
		return
	}
	if p.PID == 0 {
		m.addLog(fmt.Sprintf("%s (%s) is already stopped.", p.ID, p.Name), false, false)
		return
	}

	if err := engine.StopInstance(p.PID); err != nil {
		logs.ReportError(m.settings, p.ID, p.Port, err.Error())
		m.addLog(fmt.Sprintf("Stop warning for PID %d: %s (resetting PID to 0)", p.PID, err.Error()), false, true)
	}

	_ = config.UpdatePID(m.db, p.ID, 0)
	m.refreshProcessesAndPorts()
	m.addLog(fmt.Sprintf("Stopped %s (%s).", p.ID, p.Name), false, false)
}

func (m *model) handleDeleteCommand(args []string) {
	if len(args) < 1 {
		m.addLog("Usage: delete <id|name>", false, true)
		return
	}
	if m.db == nil {
		m.addLog("SQLite database is not initialized.", false, true)
		return
	}
	target := args[0]
	p, err := config.GetProcess(m.db, target)
	if err != nil {
		m.addLog(fmt.Sprintf("Managed process %q not found (cannot delete APPS/OS).", target), false, true)
		return
	}

	if p.PID > 0 {
		_ = engine.StopInstance(p.PID)
	}

	if err := config.DeleteProcess(m.db, p.ID); err != nil {
		logs.ReportError(m.settings, p.ID, p.Port, err.Error())
		m.addLog("Delete failed: "+err.Error(), false, true)
		return
	}
	m.refreshProcessesAndPorts()
	m.addLog(fmt.Sprintf("Deleted %s (%s) from database.", p.ID, p.Name), false, false)
}

func (m *model) handlePortUpdateCommand(args []string) {
	if len(args) < 2 {
		m.addLog("Usage: port <id|name> <port_number>", false, true)
		return
	}
	if m.db == nil {
		m.addLog("SQLite database is not initialized.", false, true)
		return
	}
	target := args[0]
	port, err := strconv.Atoi(args[1])
	if err != nil || port <= 0 || port > 65535 {
		m.addLog("Invalid port number (must be 1-65535).", false, true)
		return
	}

	p, err := config.GetProcess(m.db, target)
	if err != nil {
		m.addLog(fmt.Sprintf("Managed process %q not found (APPS/OS are read-only).", target), false, true)
		return
	}

	// Check live port conflicts across APPS, OS, and other MANAGED rows
	for _, r := range m.allTableRows() {
		if r.port == port && r.id != p.ID {
			m.addLog(fmt.Sprintf("Port %d is already in use by [%s] %s (PID %d).", port, strings.ToUpper(r.tier), r.name, r.pid), false, true)
			return
		}
	}

	if err := config.UpdatePort(m.db, p.ID, port); err != nil {
		logs.ReportError(m.settings, p.ID, port, err.Error())
		m.addLog("Port update failed: "+err.Error(), false, true)
		return
	}
	m.refreshProcessesAndPorts()
	m.addLog(fmt.Sprintf("Updated %s (%s) to port %d.", p.ID, p.Name, port), false, false)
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
	// Fast path: 0 MB overhead for common phrases
	req, ok := ai.ParseFast(input)
	if !ok {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		var err error
		req, err = m.aiClient.ParseCommand(ctx, input)
		if err != nil {
			logs.ReportError(m.settings, "ai", 0, err.Error())
			m.addLog("AI error: "+err.Error(), false, true)
			return
		}
	}

	switch req.Action {
	case "add":
		cmdStr := req.Command
		if cmdStr == "" {
			m.addLog(fmt.Sprintf("Parsed ADD for %s at %s — add 'cmd <command>' at the end to save.", req.Name, req.Location), false, true)
			return
		}
		p := config.ManagedProcess{
			ID:           req.ID,
			Name:         req.Name,
			Location:     req.Location,
			Command:      cmdStr,
			Port:         req.Port,
			StartupDelay: req.DelaySec,
			AutoStart:    req.AutoStart,
		}
		if err := config.SaveProcess(m.db, p); err != nil {
			logs.ReportError(m.settings, p.ID, p.Port, err.Error())
			m.addLog("AI add failed: "+err.Error(), false, true)
			return
		}
		m.refreshProcessesAndPorts()
		m.addLog(fmt.Sprintf("AI added %s (%s) at %s.", p.ID, p.Name, p.Location), false, false)

	case "start":
		m.handleStartCommand([]string{req.ID})

	case "stop":
		m.handleStopCommand([]string{req.ID})

	case "restart":
		m.handleStopCommand([]string{req.ID})
		m.handleStartCommand([]string{req.ID})
		m.addLog(fmt.Sprintf("Refreshed %s.", req.ID), false, false)

	case "delete":
		m.handleDeleteCommand([]string{req.ID})

	case "port":
		if req.Port > 0 {
			m.handlePortUpdateCommand([]string{req.ID, strconv.Itoa(req.Port)})
		}

	case "delay":
		if err := config.UpdateStartupDelay(m.db, req.ID, req.DelaySec); err != nil {
			logs.ReportError(m.settings, req.ID, 0, err.Error())
			m.addLog("Delay update failed: "+err.Error(), false, true)
			return
		}
		m.refreshProcessesAndPorts()
		m.addLog(fmt.Sprintf("Set startup delay for %s to %ds.", req.ID, req.DelaySec), false, false)

	case "autostart":
		if err := config.UpdateAutoStart(m.db, req.ID, req.AutoStart); err != nil {
			logs.ReportError(m.settings, req.ID, 0, err.Error())
			m.addLog("Auto-start update failed: "+err.Error(), false, true)
			return
		}
		m.refreshProcessesAndPorts()
		state := "OFF"
		if req.AutoStart {
			state = "ON"
		}
		m.addLog(fmt.Sprintf("System auto-start for %s turned %s.", req.ID, state), false, false)

	case "info":
		m.handleOpenLogsCommand([]string{req.ID})

	default:
		m.addLog(fmt.Sprintf("AI parsed unsupported action: %s", req.Action), false, true)
	}
}

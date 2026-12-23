package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"planb/internal/config"
	"planb/internal/engine"
	"planb/internal/monitor"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	// Default border style
	baseStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("240"))

	// High-contrast border style for the focused panel
	focusedStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("69")) // Planet VE Active Blue

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("69")).
			PaddingLeft(1).
			PaddingRight(1)

	textStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

	promptStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("46"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	echoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
)

type logLine struct {
	text  string
	isErr bool
	isCmd bool
}

type model struct {
	cpuLoad   string
	ramUsed   string
	width     int
	height    int
	instances map[string]config.Instance

	input   textinput.Model
	history []logLine

	// Navigation States
	focusedPanel string // "terminal" or "table"
	cursor       int    // Which row is highlighted in the table
	scrollOffset int    // Viewport window tracking pointer
	currentView  string // "main" or "settings"
}

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// reconcileInstances combines persistent config instances with ephemeral radar-discovered ports
func reconcileInstances() map[string]config.Instance {
	cfg, _ := config.LoadConfig()
	activeMap := make(map[string]config.Instance)

	registeredPorts := make(map[int]bool)

	// 1. Process explicitly saved user instances
	for id, inst := range cfg.Instances {
		if inst.Status == "LIVE" && !engine.IsPIDAlive(inst.LastPID) {
			inst.Status = "STOPPED"
			cfg.Instances[id] = inst
		}
		if inst.TargetPort > 0 && inst.Status == "LIVE" {
			registeredPorts[inst.TargetPort] = true
		}
		activeMap[id] = inst
	}

	// 2. Discover active network listeners in real-time (Ephemeral only, never saved to disk)
	discovered := monitor.ScanGlobalNetwork()
	radarCount := 0
	seenRadarPorts := make(map[int]bool)
	for _, app := range discovered {
		if registeredPorts[app.Port] || seenRadarPorts[app.Port] {
			continue // Skip already managed service
		}

		seenRadarPorts[app.Port] = true

		radarCount++
		radarID := fmt.Sprintf("R%02d", radarCount)
		activeMap[radarID] = config.Instance{
			ID:           radarID,
			Name:         fmt.Sprintf("%s_%d", app.Name, app.Port),
			Path:         app.Path,
			StartCommand: "External Process",
			TargetPort:   app.Port,
			Status:       "LIVE",
			LastPID:      app.PID,
		}
	}

	return activeMap
}

func InitialModel() model {
	cpu, ram := monitor.GetSystemStats()
	allInstances := reconcileInstances()

	ti := textinput.New()
	ti.Placeholder = "Type command... (Press 'Tab' to switch focus to table navigation)"
	ti.Prompt = "PLAN-B > "
	ti.PromptStyle = promptStyle
	ti.Focus()
	ti.CharLimit = 200
	ti.Width = 80

	return model{
		cpuLoad:      cpu,
		ramUsed:      ram,
		instances:    allInstances,
		input:        ti,
		history:      []logLine{{text: "System Boot: Global Radar Scan Complete.", isErr: false, isCmd: false}},
		focusedPanel: "terminal",
		cursor:       0,
		scrollOffset: 0,
		currentView:  "main",
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tea.ClearScreen, textinput.Blink, tick())
}

func (m *model) addLog(text string, isErr bool, isCmd bool) {
	m.history = append(m.history, logLine{text: text, isErr: isErr, isCmd: isCmd})
	if len(m.history) > 4 {
		m.history = m.history[len(m.history)-4:]
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	totalInstances := len(m.instances)

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = m.width - 15
		return m, nil
		// Update () starts from here blow down |~ _ ~|
	case tea.KeyMsg:
		// 1. Global Exit — always works from anywhere
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

		// 2. Settings View
		if m.currentView == "settings" {
			switch msg.String() {
			case "esc":
				m.currentView = "main"
				m.cursor = 0
				m.focusedPanel = "terminal"
				m.input.Focus()
				m.addLog("Returned to Main Dashboard.", false, false)
				return m, nil

			case "tab":
				if m.focusedPanel == "settings_menu" {
					m.focusedPanel = "terminal"
					m.input.Focus()
				} else {
					m.focusedPanel = "settings_menu"
					m.input.Blur()
				}
				return m, nil

			case "enter":
				if m.focusedPanel == "terminal" {
					val := m.input.Value()
					m.input.SetValue("")
					m.processCommand(val)
				}
				if m.focusedPanel == "settings_menu" {
					switch m.cursor {

					case 0:
						s, _ := config.LoadSettings()
						s.AutoHealthCheck = !s.AutoHealthCheck
						_ = config.SaveSettings(s)
						if s.AutoHealthCheck {
							m.addLog("Auto Health Check Enabled.", false, false)
						} else {
							m.addLog("Auto Health Check Disabled.", false, false)
						}
					}
				}
				return m, nil

			case "up":
				if m.focusedPanel == "settings_menu" && m.cursor > 0 {
					m.cursor--
				}
				return m, nil

			case "down":
				if m.focusedPanel == "settings_menu" && m.cursor < len(settingsMenuItems)-1 {
					m.cursor++
				}
				return m, nil
			}

			if m.focusedPanel == "terminal" {
				m.input, cmd = m.input.Update(msg)
			}
			return m, cmd
		}

		// 3. Main View
		switch msg.String() {
		case "esc":
			return m, tea.Quit

		case "tab":
			if m.focusedPanel == "terminal" {
				m.focusedPanel = "table"
				m.input.Blur()
			} else {
				m.focusedPanel = "terminal"
				m.input.Focus()
			}
			return m, nil

		case "enter":
			if m.focusedPanel == "terminal" {
				val := m.input.Value()
				m.input.SetValue("")
				m.processCommand(val)
			}
			return m, nil

		case "up":
			if m.focusedPanel == "table" && m.cursor > 0 {
				m.cursor--
			}
			return m, nil

		case "down":
			if m.focusedPanel == "table" && totalInstances > 0 && m.cursor < totalInstances-1 {
				m.cursor++
			}
			return m, nil
		}

		if m.focusedPanel == "terminal" {
			m.input, cmd = m.input.Update(msg)
		}
		return m, cmd

	case tickMsg:
		m.cpuLoad, m.ramUsed = monitor.GetSystemStats()
		m.instances = reconcileInstances()
		return m, tick()
	}

	// 4. Fallback — only clamp cursor on Main view
	if m.currentView == "main" {
		if totalInstances == 0 {
			m.cursor = 0
		} else if m.cursor >= totalInstances {
			m.cursor = totalInstances - 1
		}
	}

	// Keep textinput blink and non-key messages working
	if m.focusedPanel == "terminal" {
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

func (m *model) processCommand(inputStr string) {
	inputStr = strings.TrimSpace(inputStr)
	if inputStr == "" {
		return
	}

	m.addLog(inputStr, false, true)
	parts := strings.SplitN(inputStr, " ", 3)
	action := strings.ToLower(parts[0])

	switch action {
	case "clear":
		m.history = []logLine{}
		return

	case "nchange":
		if len(parts) < 3 {
			m.addLog("Usage: nchange [ID] [NewName]", true, false)
			return
		}
		targetID := strings.ToUpper(parts[1])
		newName := parts[2]

		cfg, _ := config.LoadConfig()
		inst, exists := cfg.Instances[targetID]
		if !exists {
			m.addLog(fmt.Sprintf("Error: No instance found with ID '%s'", targetID), true, false)
			return
		}

		inst.Name = newName
		cfg.Instances[targetID] = inst
		_ = config.SaveConfig(cfg)
		m.instances = reconcileInstances()
		m.addLog(fmt.Sprintf("Successfully renamed %s to '%s'", targetID, newName), false, false)

	case "info":
		if len(parts) < 2 {
			m.addLog("Usage: info [ID]", true, false)
			return
		}
		targetID := strings.ToUpper(parts[1])
		inst, exists := m.instances[targetID]

		if !exists {
			m.addLog(fmt.Sprintf("Error: No instance found with ID '%s'", targetID), true, false)
			return
		}

		m.addLog(fmt.Sprintf("--- INFO: %s (%s) ---", targetID, inst.Name), false, false)
		m.addLog(fmt.Sprintf("State: %s | Port: %d | PID: %d", inst.Status, inst.TargetPort, inst.LastPID), false, false)
		m.addLog(fmt.Sprintf("Path: %s", inst.Path), false, false)
		m.addLog(fmt.Sprintf("Cmd:  %s", inst.StartCommand), false, false)

	case "settings":
		m.currentView = "settings"
		m.cursor = 0
		m.focusedPanel = "settings_menu"
		m.input.Blur()
		m.addLog("Switched to Settings Matrix.", false, false)
		return

	case "home", "back", "exit":
		if m.currentView == "settings" {
			m.currentView = "main"
			m.addLog("Returned to Main Dashboard.", false, false)
			return
		}

	case "logs":
		if len(parts) < 2 {
			m.addLog("Usage: logs [ID]", true, false)
			return
		}
		targetID := strings.ToUpper(parts[1])
		homeDir, _ := os.UserHomeDir()
		logPath := filepath.Join(homeDir, ".planb", "logs", fmt.Sprintf("%s_stdout.log", targetID))

		content, err := os.ReadFile(logPath)
		if err != nil {
			m.addLog(fmt.Sprintf("No logs found for %s", targetID), true, false)
			return
		}

		lines := strings.Split(strings.TrimSpace(string(content)), "\n")
		startIdx := len(lines) - 3
		if startIdx < 0 {
			startIdx = 0
		}

		m.addLog(fmt.Sprintf("--- Last logs for %s ---", targetID), false, false)
		for i := startIdx; i < len(lines); i++ {
			if lines[i] != "" {
				m.addLog(lines[i], false, false)
			}
		}

	case "stop":
		if len(parts) < 2 {
			m.addLog("Usage: stop [ID]", true, false)
			return
		}
		targetID := strings.ToUpper(parts[1])
		inst, exists := m.instances[targetID]

		if !exists {
			m.addLog(fmt.Sprintf("Error: No instance found with ID '%s'", targetID), true, false)
			return
		}

		// Cross-platform safety check for system paths
		isUserPath := strings.HasPrefix(inst.Path, "/Users/") || strings.HasPrefix(inst.Path, "/home/")
		if inst.StartCommand == "External Process" && !isUserPath {
			m.addLog(fmt.Sprintf("SAFETY LOCK: '%s' is an OS-level process. Access Denied.", targetID), true, false)
			return
		}

		_ = engine.StopInstance(inst.LastPID)
		cfg, _ := config.LoadConfig()
		if saved, ok := cfg.Instances[targetID]; ok {
			saved.Status = "STOPPED"
			cfg.Instances[targetID] = saved
			_ = config.SaveConfig(cfg)
		}
		m.instances = reconcileInstances()
		m.addLog(fmt.Sprintf("Successfully stopped %s.", targetID), false, false)

	case "delete", "rm":
		if len(parts) < 2 {
			m.addLog("Usage: delete [ID]", true, false)
			return
		}
		targetID := strings.ToUpper(parts[1])
		cfg, _ := config.LoadConfig()

		if _, exists := cfg.Instances[targetID]; !exists {
			m.addLog(fmt.Sprintf("Error: No instance found with ID '%s'", targetID), true, false)
			return
		}

		// Remove from map and save back to disk
		delete(cfg.Instances, targetID)
		_ = config.SaveConfig(cfg)
		m.instances = reconcileInstances()
		m.addLog(fmt.Sprintf("Purged instance %s from registry.", targetID), false, false)

	case "start":
		if len(parts) < 3 {
			m.addLog("Usage: start [Name] [Command]", true, false)
			return
		}
		name := parts[1]
		runScript := parts[2]

		currentDir, _ := os.Getwd()
		homeDir, _ := os.UserHomeDir()
		logsDir := filepath.Join(homeDir, ".planb", "logs")
		_ = os.MkdirAll(logsDir, 0755)

		cfg, _ := config.LoadConfig()

		nextNum := len(cfg.Instances) + 1
		nextID := fmt.Sprintf("LH%02d", nextNum)

		stdoutLog := filepath.Join(logsDir, fmt.Sprintf("%s_stdout.log", nextID))
		stderrLog := filepath.Join(logsDir, fmt.Sprintf("%s_stderr.log", nextID))

		pid, err := engine.StartDetached(runScript, currentDir, stdoutLog, stderrLog)
		if err != nil {
			m.addLog(fmt.Sprintf("Failed to launch: %v", err), true, false)
			return
		}

		cfg.Instances[nextID] = config.Instance{
			ID:           nextID,
			Name:         name,
			Path:         currentDir,
			StartCommand: runScript,
			TargetPort:   0,
			Status:       "LIVE",
			LastPID:      pid,
		}
		_ = config.SaveConfig(cfg)
		m.instances = reconcileInstances()
		m.addLog(fmt.Sprintf("Started %s [%s] on PID: %d", name, nextID, pid), false, false)

	default:
		m.addLog(fmt.Sprintf("Unknown command: %s", action), true, false)
	}
}

func (m model) MainView() string {
	header := titleStyle.Render("Plan-B | Planet ve v0.1")

	activeCount := 0
	for _, inst := range m.instances {
		if inst.Status == "LIVE" {
			activeCount++
		}
	}

	systemState := textStyle.Render(
		fmt.Sprintf("System\n"+
			"Core Engine: Active (Live)  | Active Instances: %-5d   | Ports Bound: %-5d\n"+
			"Host CPU   : %-14s  | Host Memory     : %-14s", activeCount, activeCount, m.cpuLoad, m.ramUsed),
	)
	systemBox := baseStyle.Render(systemState)

	// Sort Dev Apps vs System Apps
	var devKeys []string
	var systemKeys []string

	for k, inst := range m.instances {
		isUserPath := strings.HasPrefix(inst.Path, "/Users/") || strings.HasPrefix(inst.Path, "/home/")
		isSystem := inst.StartCommand == "External Process" && !isUserPath

		if isSystem {
			systemKeys = append(systemKeys, k)
		} else {
			devKeys = append(devKeys, k)
		}
	}
	sort.Slice(devKeys, func(i, j int) bool {
		return devKeys[i] < devKeys[j]
	})
	sort.Slice(systemKeys, func(i, j int) bool {
		return systemKeys[i] < systemKeys[j]
	})
	allKeys := append(devKeys, systemKeys...)

	// Viewport slicing (Max 6 rows shown)
	maxRowsShown := 6
	totalRows := len(allKeys)

	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	} else if m.cursor >= m.scrollOffset+maxRowsShown {
		m.scrollOffset = m.cursor - maxRowsShown + 1
	}

	var rows []string
	if totalRows == 0 {
		rows = append(rows, textStyle.Render("No instances tracked inside system registry."))
	} else {
		endIdx := m.scrollOffset + maxRowsShown
		if endIdx > totalRows {
			endIdx = totalRows
		}

		for i := m.scrollOffset; i < endIdx; i++ {
			id := allKeys[i]
			inst := m.instances[id]

			stateStr := fmt.Sprintf("[%s]", inst.Status)
			portStr := fmt.Sprintf("%d", inst.TargetPort)
			if inst.TargetPort == 0 {
				portStr = "N/A"
			}

			path := inst.Path
			if len(path) > 28 {
				path = "..." + path[len(path)-25:]
			}

			runtime := "Custom"
			cmdLower := strings.ToLower(inst.StartCommand)
			nameLower := strings.ToLower(inst.Name)
			if strings.Contains(cmdLower, "python") || strings.Contains(nameLower, "python") {
				runtime = "Python"
			} else if strings.Contains(cmdLower, "node") || strings.Contains(nameLower, "node") {
				runtime = "Node.js"
			} else if inst.StartCommand == "External Process" {
				runtime = "System"
			}

			rowText := fmt.Sprintf("%-6s | %-18s | %-8s | %-6s | %-8s | %-30s", id, inst.Name, stateStr, portStr, runtime, path)

			if m.focusedPanel == "table" && i == m.cursor {
				rows = append(rows, lipgloss.NewStyle().Background(lipgloss.Color("238")).Foreground(lipgloss.Color("255")).Bold(true).Render("➔ "+rowText))
			} else {
				rows = append(rows, textStyle.Render("  "+rowText))
			}
		}
	}

	tableHeader := textStyle.Bold(true).Render(
		fmt.Sprintf("  %-6s | %-18s | %-8s | %-6s | %-8s | %-30s", "ID", "Name", "State", "Port", "Runtime", "Deployment Path"),
	)

	tableTitle := "Instance "
	if m.focusedPanel == "table" {
		tableTitle = "Instance | (Use Up/Down Arrows)"
	}
	tableArea := textStyle.Render(tableTitle + "\n" + tableHeader + "\n" + strings.Repeat("-", 88) + "\n" + strings.Join(rows, "\n"))

	var finalTableBox string
	if m.focusedPanel == "table" {
		finalTableBox = focusedStyle.Render(tableArea)
	} else {
		finalTableBox = baseStyle.Render(tableArea)
	}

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

	terminalTitle := "╭──── TERMINAL ─"
	if m.focusedPanel == "terminal" {
		terminalTitle = "╭──── Terminal ──"
	}

	targetTotalWidth := 89
	fillCount := targetTotalWidth - len([]rune(terminalTitle)) - 1
	if fillCount < 0 {
		fillCount = 0
	}
	topLine := terminalTitle + strings.Repeat("─", fillCount) + "╮"

	if m.focusedPanel == "terminal" {
		topLine = lipgloss.NewStyle().Foreground(lipgloss.Color("69")).Render(topLine)
	} else {
		topLine = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render(topLine)
	}

	inputArea := historyLines + m.input.View()

	var finalInputBox string
	if m.focusedPanel == "terminal" {
		finalInputBox = topLine + "\n" + lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, true, true, true).
			BorderForeground(lipgloss.Color("69")).
			Width(87).
			Render(inputArea)
	} else {
		finalInputBox = topLine + "\n" + lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, true, true, true).
			BorderForeground(lipgloss.Color("240")).
			Width(87).
			Render(inputArea)
	}

	footer := textStyle.Render("Controls: [Tab] Switch Panels | [Esc/Ctrl+C] Exit back to OS terminal.")
	footerBox := baseStyle.Render(footer)

	return lipgloss.JoinVertical(lipgloss.Left, header, systemBox, finalTableBox, finalInputBox, footerBox)
}

// Router
func (m model) View() string {
	if m.currentView == "settings" {

		return m.SettingsView()
	}
	return m.MainView()
}

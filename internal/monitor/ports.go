package monitor

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/shirou/gopsutil/v3/net"
	"github.com/shirou/gopsutil/v3/process"
)

// DetectedPort represents a live listening TCP socket split into App or OS tier.
type DetectedPort struct {
	PID      int32
	Name     string // Clean executable name (e.g., Code.exe, node.exe, svchost.exe)
	Port     int
	Category string // "app" | "os"
}

// DetectPort finds which TCP port a background process (or its child) is listening on.
func DetectPort(parentPID int) int {
	conns, err := net.Connections("tcp")
	if err != nil {
		return 0
	}

	validPIDs := make(map[int32]bool)
	validPIDs[int32(parentPID)] = true

	p, err := process.NewProcess(int32(parentPID))
	if err == nil {
		children, _ := p.Children()
		for _, child := range children {
			validPIDs[child.Pid] = true
		}
	}

	for _, c := range conns {
		if c.Status == "LISTEN" && validPIDs[c.Pid] {
			return int(c.Laddr.Port)
		}
	}

	return 0
}

// ListListeningPorts returns all active LISTEN TCP ports sorted by port
// and grouped into "app" vs "os", excluding any PIDs already managed in SQLite.
func ListListeningPorts(managedPIDs map[int32]bool) (apps []DetectedPort, osProcs []DetectedPort) {
	conns, err := net.Connections("tcp")
	if err != nil {
		return nil, nil
	}

	nameCache := make(map[int32]string)
	seen := make(map[string]bool)

	for _, c := range conns {
		if c.Status != "LISTEN" || c.Laddr.Port == 0 || managedPIDs[c.Pid] {
			continue
		}

		name, ok := nameCache[c.Pid]
		if !ok {
			name = resolveProcessName(c.Pid)
			nameCache[c.Pid] = name
		}

		key := fmt.Sprintf("%s:%d", strings.ToLower(name), c.Laddr.Port)
		if seen[key] {
			continue
		}
		seen[key] = true

		entry := DetectedPort{
			PID:  c.Pid,
			Name: name,
			Port: int(c.Laddr.Port),
		}
		if isOSProcess(name) {
			entry.Category = "os"
			osProcs = append(osProcs, entry)
		} else {
			entry.Category = "app"
			apps = append(apps, entry)
		}
	}

	sort.Slice(apps, func(i, j int) bool {
		if apps[i].Port == apps[j].Port {
			return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
		}
		return apps[i].Port < apps[j].Port
	})
	sort.Slice(osProcs, func(i, j int) bool {
		return osProcs[i].Port < osProcs[j].Port
	})

	return apps, osProcs
}

func resolveProcessName(pid int32) string {
	p, err := process.NewProcess(pid)
	if err != nil {
		return "unknown"
	}
	if name, err := p.Name(); err == nil && name != "" {
		return filepath.Base(name)
	}
	if exe, err := p.Exe(); err == nil && exe != "" {
		return filepath.Base(exe)
	}
	return "unknown"
}

func isOSProcess(name string) bool {
	n := strings.ToLower(name)
	switch n {
	case "system", "svchost.exe", "services.exe", "lsass.exe", "wininit.exe",
		"spoolsv.exe", "csrss.exe", "smss.exe", "searchhost.exe",
		"systemd", "launchd", "mdnsresponder", "cupsd", "sshd",
		"avahi-daemon", "resolved", "systemd-resolved", "unknown":
		return true
	}
	return false
}

package ai

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var (
	reRefresh  = regexp.MustCompile(`(?i)\b(?:refresh|restart|reload)\s+(?:the\s+)?([a-zA-Z0-9_-]+)(?:\s+process)?\b`)
	reDelaySet = regexp.MustCompile(`(?i)\b(?:make|set)?\s*(?:the\s+)?([a-zA-Z0-9_-]+)(?:\s+process)?\s+delay(?:\s+(?:by|to))?\s+(\d+)\s*(?:s|sec|secs|seconds)?\b`)
	reDelay0   = regexp.MustCompile(`(?i)\b(?:make|set|reset)?\s*(?:the\s+)?([a-zA-Z0-9_-]+)(?:\s+process)?\s+delay\s+(?:back\s+to\s+zero|to\s+0|to\s+zero|0|off|none)\b`)
	reAutoOn   = regexp.MustCompile(`(?i)\b(?:turn\s+on|enable|start)\s+(?:auto[\s-]?start|startup|system\s+startup)\s+(?:for\s+)?([a-zA-Z0-9_-]+)\b`)
	reAutoOff  = regexp.MustCompile(`(?i)\b(?:turn\s+off|disable|stop)\s+(?:auto[\s-]?start|startup|system\s+startup)\s+(?:for\s+)?([a-zA-Z0-9_-]+)\b`)
	reAddLoc   = regexp.MustCompile(`(?i)\badd\s+(?:this\s+)?process\s+located\s+(?:at\s+|in\s+)?["']?([^"']+?)["']?\s+(?:and\s+)?(?:name\s+it\s+(?:as\s+)?|named\s+)["']?([a-zA-Z0-9_-]+)["']?(?:\s+(?:cmd|command|run)\s+(.+))?$`)
)

// ParseFast attempts instant rule-based parsing for common natural commands.
// Returns (req, true) if matched, or (zero, false) to fall back to the small AI model.
func ParseFast(input string) (CommandRequest, bool) {
	s := strings.TrimSpace(input)
	if s == "" {
		return CommandRequest{}, false
	}

	// 1. "make the HI process delay back to zero"
	if m := reDelay0.FindStringSubmatch(s); len(m) == 2 {
		return CommandRequest{Action: "delay", ID: m[1], DelaySec: 0}, true
	}

	// 2. "make the HI process delay by 10 sec"
	if m := reDelaySet.FindStringSubmatch(s); len(m) == 3 {
		sec, err := strconv.Atoi(m[2])
		if err == nil {
			return CommandRequest{Action: "delay", ID: m[1], DelaySec: sec}, true
		}
	}

	// 3. "refresh HI process" / "restart HI"
	if m := reRefresh.FindStringSubmatch(s); len(m) == 2 {
		return CommandRequest{Action: "restart", ID: m[1]}, true
	}

	// 4. "turn on autostart for HI" / "turn off autostart for HI"
	if m := reAutoOn.FindStringSubmatch(s); len(m) == 2 {
		return CommandRequest{Action: "autostart", ID: m[1], AutoStart: true}, true
	}
	if m := reAutoOff.FindStringSubmatch(s); len(m) == 2 {
		return CommandRequest{Action: "autostart", ID: m[1], AutoStart: false}, true
	}

	// 5. "add this process located E:\temp-server and name it as web01"
	if m := reAddLoc.FindStringSubmatch(s); len(m) >= 3 {
		loc := strings.TrimSpace(m[1])
		name := strings.TrimSpace(m[2])
		cmd := ""
		if len(m) == 4 {
			cmd = strings.TrimSpace(m[3])
		}
		return CommandRequest{
			Action:   "add",
			ID:       strings.ToUpper(name),
			Name:     name,
			Location: loc,
			Command:  cmd,
		}, true
	}

	return CommandRequest{}, false
}

func cleanJSONBlock(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

const commandSystemPrompt = `You parse terminal commands into ONLY valid JSON matching:
{"action":"add|start|stop|restart|delete|port|delay|autostart|info","id":"...","name":"...","location":"...","command":"...","port":0,"delay_sec":0,"auto_start":false}`

// ParseCommand sends free-form text to the configured AI endpoint and parses it into a CommandRequest.
func (c *Client) ParseCommand(ctx context.Context, input string) (CommandRequest, error) {
	raw, err := c.Chat(ctx, commandSystemPrompt, input)
	if err != nil {
		return CommandRequest{}, err
	}
	raw = cleanJSONBlock(raw)

	var req CommandRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		return CommandRequest{}, err
	}
	return req, nil
}

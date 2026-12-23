package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const triageSystemPrompt = `You analyze process crash logs and output ONLY valid JSON:
{"id":"...","error_code":"...","severity":"INFO|WARN|HIGH|CRITICAL","summary":"one sentence","suggested_action":"short safe fix","logs_excerpt":"key error line"}`

func (c *Client) AnalyzeError(ctx context.Context, id string, exitCode int, stderrTail string) (ErrorReport, error) {
	prompt := fmt.Sprintf("Instance ID: %s\nExit Code: %d\nLogs:\n%s", id, exitCode, stderrTail)
	raw, err := c.Chat(ctx, triageSystemPrompt, prompt)
	if err != nil {
		return ErrorReport{}, err
	}
	raw = cleanJSONBlock(raw)

	var report ErrorReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		return ErrorReport{}, err
	}
	if report.ID == "" {
		report.ID = id
	}
	return report, nil
}

// AppendErrorReport writes the JSON report as a single line to ~/.planb/logs/errors.jsonl.
func AppendErrorReport(report ErrorReport) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	logDir := filepath.Join(home, ".planb", "logs")
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(logDir, "errors.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	line, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

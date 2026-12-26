package logs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"planb/internal/config"
)

// ErrorPayload is the JSON forwarded to the custom HTTP address when enabled.
type ErrorPayload struct {
	Process string `json:"process"`
	Port    int    `json:"port"`
	Error   string `json:"error"`
}

var reportClient = &http.Client{
	Timeout: 5 * time.Second,
}

// ReportError logs a single clean error line to disk (if enabled)
// and forwards the JSON payload to the custom URL (if enabled).
func ReportError(s config.AppSettings, processName string, port int, errMsg string) {
	if s.ErrorLogEnabled {
		_ = appendErrorLine(s.LogDir, processName, port, errMsg)
	}

	if s.ErrorReportEnabled && s.ErrorReportURL != "" {
		payload := ErrorPayload{
			Process: processName,
			Port:    port,
			Error:   errMsg,
		}
		go sendJSONReport(s.ErrorReportURL, payload)
	}
}

func appendErrorLine(logDir, processName string, port int, errMsg string) error {
	if logDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		logDir = filepath.Join(home, ".planb", "logs")
	}
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return err
	}

	f, err := os.OpenFile(filepath.Join(logDir, "errors.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	line := fmt.Sprintf("[%s] %s (port %d) | %s\n", time.Now().Format("2006-01-02 15:04:05"), processName, port, errMsg)
	_, err = f.WriteString(line)
	return err
}

func sendJSONReport(url string, payload ErrorPayload) {
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	resp, err := reportClient.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

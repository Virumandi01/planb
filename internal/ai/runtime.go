package ai

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

type Runtime struct {
	cmd  *exec.Cmd
	port int
}

// NewRuntime creates a manager for the bundled llama-server binary.
func NewRuntime(port int) *Runtime {
	if port <= 0 {
		port = 11434
	}
	return &Runtime{port: port}
}

// DefaultAIDir returns ~/.planb/ai.
func DefaultAIDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".planb", "ai"), nil
}

// Start launches the bundled llama-server in the background and waits until it responds.
func (r *Runtime) Start() error {
	if r.IsRunning() {
		return nil
	}

	aiDir, err := DefaultAIDir()
	if err != nil {
		return err
	}

	binName := "llama-server"
	if runtime.GOOS == "windows" {
		binName = "llama-server.exe"
	}
	binPath := filepath.Join(aiDir, binName)
	modelPath := filepath.Join(aiDir, "model.gguf")

	if _, err := os.Stat(binPath); err != nil {
		return fmt.Errorf("missing bundled binary at %s", binPath)
	}
	if _, err := os.Stat(modelPath); err != nil {
		return fmt.Errorf("missing model file at %s", modelPath)
	}

	cmd := exec.Command(
		binPath,
		"-m", modelPath,
		"--host", "127.0.0.1",
		"--port", fmt.Sprintf("%d", r.port),
		"--ctx-size", "2048",
	)
	cmd.Dir = aiDir

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start llama-server: %w", err)
	}
	r.cmd = cmd

	// Wait up to 15s for the local HTTP server to become ready
	healthURL := fmt.Sprintf("http://127.0.0.1:%d/health", r.port)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(healthURL)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}

	_ = r.Stop()
	return fmt.Errorf("llama-server did not become ready on port %d", r.port)
}

// IsRunning returns true if the bundled server process is currently active.
func (r *Runtime) IsRunning() bool {
	return r != nil && r.cmd != nil && r.cmd.Process != nil && r.cmd.ProcessState == nil
}

// Stop terminates the bundled llama-server process cleanly.
func (r *Runtime) Stop() error {
	if r == nil || r.cmd == nil || r.cmd.Process == nil {
		return nil
	}
	if runtime.GOOS == "windows" {
		err := exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", r.cmd.Process.Pid)).Run()
		r.cmd = nil
		return err
	}
	err := r.cmd.Process.Kill()
	r.cmd = nil
	return err
}

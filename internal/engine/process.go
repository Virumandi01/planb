package engine

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// StartDetached launches a backend command and stamps every stdout/stderr line
// with a permanent timestamp into logPath and errLogPath.
func StartDetached(command string, dir string, logPath string, errLogPath string) (int, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	cmd.Dir = dir

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return 0, fmt.Errorf("stderr pipe: %w", err)
	}

	setDetachedAttr(cmd)

	if err := cmd.Start(); err != nil {
		return 0, err
	}

	go streamToFile(stdout, logPath, "LOG", nil)
	go streamToFile(stderr, errLogPath, "ERR", nil)

	return cmd.Process.Pid, nil
}

func streamToFile(pipe io.Reader, path string, tag string, onLine func(string)) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(pipe)
	for scanner.Scan() {
		ts := time.Now().Format("2006-01-02 15:04:05")
		text := scanner.Text()
		line := fmt.Sprintf("[%s] [%s] %s\n", ts, tag, text)
		_, _ = f.WriteString(line)
		if onLine != nil {
			onLine(text)
		}
	}
	if err := scanner.Err(); err != nil {
		ts := time.Now().Format("2006-01-02 15:04:05")
		_, _ = f.WriteString(fmt.Sprintf("[%s] [%s] scanner error: %v\n", ts, tag, err))
	}
}

func StopInstance(pid int) error {
	if pid <= 0 {
		return nil
	}
	if runtime.GOOS == "windows" {
		return exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", pid)).Run()
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Signal(syscall.SIGTERM)
}

func IsPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil
}

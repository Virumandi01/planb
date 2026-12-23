//go:build !windows

package engine

import (
	"os/exec"
	"syscall"
)

func setDetachedAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
}

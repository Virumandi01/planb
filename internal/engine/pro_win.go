//go:build windows

package engine

import (
	"os/exec"
	"syscall"
)

const createNewProcessGroup = 0x00000200

func setDetachedAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | createNewProcessGroup,
	}
}

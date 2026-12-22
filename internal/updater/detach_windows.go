//go:build windows

package updater

import (
	"os/exec"
	"syscall"
)

func applyDetachAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

func platformIsAlive(pid int) bool {
	return false
}

func isCrossDevice(err error) bool {
	return false
}

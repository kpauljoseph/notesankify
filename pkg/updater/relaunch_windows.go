//go:build windows

package updater

import (
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// Relaunch starts the new executable detached from this process, so it
// survives this process exiting.
func Relaunch(target InstallTarget) error {
	cmd := exec.Command(target.Path)
	cmd.Dir = filepath.Dir(target.Path)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd.Start()
}

//go:build darwin

package updater

import "os/exec"

// Relaunch starts a new instance of the bundle via LaunchServices.
func Relaunch(target InstallTarget) error {
	return exec.Command("/usr/bin/open", "-n", target.Path).Run()
}

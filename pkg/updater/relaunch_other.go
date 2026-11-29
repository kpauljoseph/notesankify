//go:build !darwin && !windows

package updater

// Relaunch is not available where in-place updates do not exist.
func Relaunch(InstallTarget) error { return ErrUnsupportedPlatform }

package updater

import (
	"os"
	"path/filepath"
	"strings"
)

// RemoveLeftovers deletes what the previous build left behind after an
// update: NotesAnkify.app.old on macOS, the hidden .NotesAnkify.exe.old on
// Windows. It is safe to call on every start and never removes anything
// the running program lives in.
func RemoveLeftovers(goos string, probe Probe) error {
	target, err := FindTarget(goos, probe)
	if err != nil {
		return nil // not an installed layout; nothing to clean
	}
	var leftover string
	switch target.Kind {
	case KindBundle:
		leftover = target.Path + ".old"
	case KindExe:
		leftover = filepath.Join(filepath.Dir(target.Path), "."+filepath.Base(target.Path)+".old")
	default:
		return nil
	}
	if target.Path == leftover || strings.HasPrefix(target.Path, leftover+string(os.PathSeparator)) {
		return nil
	}
	if _, err := os.Lstat(leftover); err != nil {
		return nil
	}
	return os.RemoveAll(leftover)
}

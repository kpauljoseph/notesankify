package updater

import (
	"fmt"
	"os"
)

// SwapBundle replaces the installed bundle at current with the one at
// staged using two renames in the same directory. On failure it restores
// current and returns the error. It returns the path the previous bundle
// was moved to; the new build deletes it on its first successful start.
func SwapBundle(current, staged string) (backup string, err error) {
	backup = current + ".old"
	if err := os.RemoveAll(backup); err != nil {
		return "", fmt.Errorf("remove stale backup: %w", err)
	}
	if err := os.Rename(current, backup); err != nil {
		return "", fmt.Errorf("move current bundle aside: %w", err)
	}
	if err := os.Rename(staged, current); err != nil {
		if rb := os.Rename(backup, current); rb != nil {
			return "", fmt.Errorf("install new bundle: %v; rollback failed: %w", err, rb)
		}
		return "", fmt.Errorf("install new bundle: %w", err)
	}
	return backup, nil
}

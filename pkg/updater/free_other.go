//go:build !darwin && !linux && !windows

package updater

import "errors"

// FreeBytes is unknown on platforms without a probe; CheckInPlace treats
// an error as "do not block".
func (OSProbe) FreeBytes(string) (uint64, error) {
	return 0, errors.New("free space unknown on this platform")
}

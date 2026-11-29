//go:build darwin

package updater

import (
	"fmt"
	"os/exec"
	"strings"
)

// DittoExtractor shells out to /usr/bin/ditto, which restores bundle
// metadata, extended attributes and permissions exactly as zipped.
type DittoExtractor struct{}

// Extract runs ditto -x -k.
func (DittoExtractor) Extract(zipPath, destDir string) error {
	out, err := exec.Command("/usr/bin/ditto", "-x", "-k", zipPath, destDir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ditto: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// DefaultExtractor is ditto on macOS.
func DefaultExtractor() Extractor { return DittoExtractor{} }

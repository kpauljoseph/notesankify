package updater

import (
	"archive/zip"
	"errors"
	"fmt"
)

// ErrUnsupportedPlatform is returned where in-place updates do not exist.
var ErrUnsupportedPlatform = errors.New("in-place updates are not supported on this platform")

// expectedEntries is what a verified payload must contain per OS.
func expectedEntries(goos string) ([]string, error) {
	switch goos {
	case "darwin":
		return []string{
			"NotesAnkify.app/Contents/Info.plist",
			"NotesAnkify.app/Contents/MacOS/notesankify-gui",
		}, nil
	case "windows":
		return []string{"NotesAnkify.exe"}, nil
	default:
		return nil, ErrUnsupportedPlatform
	}
}

// CheckPayload confirms a verified zip has the layout the applier expects.
func CheckPayload(goos, payloadPath string) error {
	want, err := expectedEntries(goos)
	if err != nil {
		return err
	}
	zr, err := zip.OpenReader(payloadPath)
	if err != nil {
		return fmt.Errorf("open update payload: %w", err)
	}
	defer zr.Close()

	have := make(map[string]bool, len(zr.File))
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, name := range want {
		if !have[name] {
			return fmt.Errorf("update payload is missing %s", name)
		}
	}
	return nil
}

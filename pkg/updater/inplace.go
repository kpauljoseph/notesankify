package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TargetKind says what the updater replaces.
type TargetKind int

const (
	// KindBundle is a macOS .app directory.
	KindBundle TargetKind = iota + 1
	// KindExe is a single executable file, the Windows layout.
	KindExe
)

// InstallTarget is the installed thing an update replaces.
type InstallTarget struct {
	Kind TargetKind
	Path string // bundle directory or executable path
}

// Probe answers questions about the local machine. Tests substitute a fake.
type Probe interface {
	Executable() (string, error)
	Writable(dir string) bool
	FreeBytes(dir string) (uint64, error)
}

// OSProbe is the real Probe.
type OSProbe struct{}

// Executable returns the running program's path with symlinks resolved.
func (OSProbe) Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// Writable reports whether a file can be created in dir.
func (OSProbe) Writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".notesankify-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// MoveToApplicationsHint is shown when the app runs from a DMG or from
// macOS's translocation folder, where it cannot replace itself.
const MoveToApplicationsHint = "Move NotesAnkify to your Applications folder to enable automatic updates."

// FindTarget derives the install target from the running executable.
func FindTarget(goos string, probe Probe) (InstallTarget, error) {
	exe, err := probe.Executable()
	if err != nil {
		return InstallTarget{}, err
	}
	switch goos {
	case "darwin":
		// <bundle>.app/Contents/MacOS/<executable>
		macos := filepath.Dir(exe)
		contents := filepath.Dir(macos)
		bundle := filepath.Dir(contents)
		if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || !strings.HasSuffix(bundle, ".app") {
			return InstallTarget{}, fmt.Errorf("not running from an app bundle: %s", exe)
		}
		return InstallTarget{Kind: KindBundle, Path: bundle}, nil
	case "windows":
		return InstallTarget{Kind: KindExe, Path: exe}, nil
	default:
		return InstallTarget{}, ErrUnsupportedPlatform
	}
}

// CheckInPlace decides whether target can be replaced in place. On refusal
// it returns a one-line reason suitable for the user.
func CheckInPlace(goos string, target InstallTarget, probe Probe, stageDir string, payloadSize int64) (reason string, ok bool) {
	if goos == "darwin" {
		// ToSlash changes nothing on macOS; it keeps the check right when
		// the tests run on Windows.
		p := filepath.ToSlash(target.Path)
		if strings.HasPrefix(p, "/Volumes/") || strings.Contains(p, "/AppTranslocation/") {
			return MoveToApplicationsHint, false
		}
	}
	parent := filepath.Dir(target.Path)
	if !probe.Writable(parent) {
		return fmt.Sprintf("NotesAnkify cannot write to %s, so it cannot update itself.", parent), false
	}
	if payloadSize < 0 {
		payloadSize = 0
	}
	need := uint64(payloadSize) * 3
	for _, dir := range []string{parent, stageDir} {
		free, err := probe.FreeBytes(dir)
		if err != nil {
			continue // unknown is not a reason to refuse
		}
		if free < need {
			return fmt.Sprintf("Not enough free space in %s to update (%d MB needed).", dir, need>>20), false
		}
	}
	return "", true
}

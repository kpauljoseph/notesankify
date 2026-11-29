package updater

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/selfupdate"
)

// Applier installs a verified payload over the running program. It does
// not relaunch; see Relaunch.
type Applier struct {
	GOOS      string
	Extractor Extractor
	Log       Logger
}

// Apply installs payloadPath onto target.
func (a *Applier) Apply(target InstallTarget, payloadPath string) error {
	switch target.Kind {
	case KindBundle:
		return a.applyBundle(target, payloadPath)
	case KindExe:
		return a.applyExe(target, payloadPath)
	default:
		return fmt.Errorf("unknown install target kind %d", target.Kind)
	}
}

// applyBundle extracts next to the installed app, so the final renames
// stay on one volume, then swaps the bundles.
func (a *Applier) applyBundle(target InstallTarget, payloadPath string) error {
	parent := filepath.Dir(target.Path)
	tmp, err := os.MkdirTemp(parent, ".notesankify-update-")
	if err != nil {
		return fmt.Errorf("create staging folder next to the app: %w", err)
	}
	defer os.RemoveAll(tmp)

	if err := a.Extractor.Extract(payloadPath, tmp); err != nil {
		return fmt.Errorf("extract update: %w", err)
	}
	staged, err := findBundle(tmp)
	if err != nil {
		return err
	}
	if err := checkBundleLayout(staged); err != nil {
		return err
	}
	backup, err := SwapBundle(target.Path, staged)
	if err != nil {
		return err
	}
	a.log().Info("Installed update; previous version kept at %s until the next start", backup)
	return nil
}

// findBundle returns the single .app directory inside dir.
func findBundle(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".app") {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("update payload contains no .app bundle")
}

// checkBundleLayout confirms the extracted bundle is an app bundle.
func checkBundleLayout(bundle string) error {
	for _, rel := range []string{"Contents/Info.plist", "Contents/MacOS"} {
		if _, err := os.Stat(filepath.Join(bundle, filepath.FromSlash(rel))); err != nil {
			return fmt.Errorf("update payload is not an app bundle (missing %s)", rel)
		}
	}
	return nil
}

// applyExe streams the executable at the root of the zip into
// minio/selfupdate, which renames the running file aside, writes the new
// one, and rolls back if anything fails.
func (a *Applier) applyExe(target InstallTarget, payloadPath string) error {
	zr, err := zip.OpenReader(payloadPath)
	if err != nil {
		return fmt.Errorf("open update payload: %w", err)
	}
	defer zr.Close()

	want := filepath.Base(target.Path)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || f.Name != want {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		if err := selfupdate.Apply(rc, selfupdate.Options{TargetPath: target.Path}); err != nil {
			if rerr := selfupdate.RollbackError(err); rerr != nil {
				return fmt.Errorf("update failed and rollback failed, reinstall NotesAnkify: %v", rerr)
			}
			return fmt.Errorf("install update: %w", err)
		}
		return nil
	}
	return fmt.Errorf("update payload does not contain %s", want)
}

func (a *Applier) log() Logger {
	if a.Log == nil {
		return NopLogger{}
	}
	return a.Log
}

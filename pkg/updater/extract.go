package updater

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Extractor expands a zip payload into destDir.
type Extractor interface {
	Extract(zipPath, destDir string) error
}

// ZipExtractor uses Go's archive/zip. It is the extractor on Windows and
// in tests. On macOS DittoExtractor is preferred because ditto restores
// bundle metadata exactly.
type ZipExtractor struct{}

// Extract writes every entry under destDir, refusing paths that escape it.
func (ZipExtractor) Extract(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		// With GODEBUG=zipinsecurepath=0 Go flags names with ".." or a
		// leading "/" while still returning a usable reader; refuse the
		// whole archive instead.
		if zr != nil {
			zr.Close()
		}
		if errors.Is(err, zip.ErrInsecurePath) {
			return fmt.Errorf("zip contains an entry with an unsafe path: %w", err)
		}
		return err
	}
	defer zr.Close()

	// Check every entry before writing any, so a bad archive leaves
	// nothing behind.
	for _, f := range zr.File {
		if !safeEntryName(f.Name) {
			return fmt.Errorf("zip entry %q has an unsafe path", f.Name)
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("zip entry %q is a symlink, which update payloads never contain", f.Name)
		}
	}
	for _, f := range zr.File {
		dst := filepath.Join(destDir, filepath.FromSlash(f.Name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := extractFile(f, dst); err != nil {
			return err
		}
	}
	return nil
}

// safeEntryName accepts relative slash-separated names with no "..",
// no backslash, no drive letter and no leading slash.
func safeEntryName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, `\:`) {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if part == ".." {
			return false
		}
	}
	return filepath.IsLocal(filepath.FromSlash(strings.TrimSuffix(name, "/")))
}

func extractFile(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	mode := f.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

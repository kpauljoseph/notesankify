package updater_test

import (
	"archive/zip"
	"os"
	"sort"

	. "github.com/onsi/gomega"
)

// writeZip creates a zip at path with the given entries (name -> content).
// Names ending in "/" become directories.
func writeZip(path string, entries map[string]string) {
	f, err := os.Create(path)
	Expect(err).NotTo(HaveOccurred())
	defer f.Close()
	zw := zip.NewWriter(f)
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if name[len(name)-1] == '/' {
			hdr.SetMode(0o755 | os.ModeDir)
		} else if name == "NotesAnkify.app/Contents/MacOS/notesankify-gui" || name == "NotesAnkify.exe" {
			hdr.SetMode(0o755)
		} else {
			hdr.SetMode(0o644)
		}
		w, err := zw.CreateHeader(hdr)
		Expect(err).NotTo(HaveOccurred())
		_, err = w.Write([]byte(entries[name]))
		Expect(err).NotTo(HaveOccurred())
	}
	Expect(zw.Close()).To(Succeed())
}

// macAppEntries is a minimal NotesAnkify.app as the release zip lays it out.
func macAppEntries(binary string) map[string]string {
	return map[string]string{
		"NotesAnkify.app/":                               "",
		"NotesAnkify.app/Contents/":                      "",
		"NotesAnkify.app/Contents/Info.plist":            "<plist/>",
		"NotesAnkify.app/Contents/MacOS/":                "",
		"NotesAnkify.app/Contents/MacOS/notesankify-gui": binary,
		"NotesAnkify.app/Contents/Resources/icon.icns":   "icns",
	}
}

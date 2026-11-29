package updater_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

var _ = Describe("CheckPayload", func() {
	var dir string

	BeforeEach(func() { dir = GinkgoT().TempDir() })

	It("accepts a macOS bundle zip", func() {
		p := filepath.Join(dir, "mac.zip")
		writeZip(p, macAppEntries("binary"))
		Expect(updater.CheckPayload("darwin", p)).To(Succeed())
	})

	It("rejects a macOS zip without the executable", func() {
		p := filepath.Join(dir, "mac.zip")
		writeZip(p, map[string]string{"NotesAnkify.app/Contents/Info.plist": "<plist/>"})
		Expect(updater.CheckPayload("darwin", p)).To(MatchError(ContainSubstring("notesankify-gui")))
	})

	It("rejects a macOS zip without Info.plist", func() {
		p := filepath.Join(dir, "mac.zip")
		writeZip(p, map[string]string{"NotesAnkify.app/Contents/MacOS/notesankify-gui": "binary"})
		Expect(updater.CheckPayload("darwin", p)).To(MatchError(ContainSubstring("Info.plist")))
	})

	It("accepts a Windows zip with the exe at the root", func() {
		p := filepath.Join(dir, "win.zip")
		writeZip(p, map[string]string{"NotesAnkify.exe": "MZ"})
		Expect(updater.CheckPayload("windows", p)).To(Succeed())
	})

	It("rejects a Windows zip with the exe in a folder", func() {
		p := filepath.Join(dir, "win.zip")
		writeZip(p, map[string]string{"NotesAnkify/NotesAnkify.exe": "MZ"})
		Expect(updater.CheckPayload("windows", p)).To(MatchError(ContainSubstring("NotesAnkify.exe")))
	})

	It("rejects a file that is not a zip", func() {
		p := filepath.Join(dir, "win.zip")
		Expect(os.WriteFile(p, []byte("not a zip"), 0o644)).To(Succeed())
		Expect(updater.CheckPayload("windows", p)).To(MatchError(ContainSubstring("open update payload")))
	})

	It("refuses platforms without in-place updates", func() {
		p := filepath.Join(dir, "x.zip")
		writeZip(p, map[string]string{"a": "b"})
		Expect(updater.CheckPayload("linux", p)).To(MatchError(updater.ErrUnsupportedPlatform))
	})
})

package updater_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

var _ = Describe("Applier", func() {
	var dir string

	BeforeEach(func() { dir = GinkgoT().TempDir() })

	Describe("on a macOS bundle", func() {
		var installed, payload string

		BeforeEach(func() {
			installed = filepath.Join(dir, "Applications", "NotesAnkify.app")
			Expect(os.MkdirAll(filepath.Join(installed, "Contents", "MacOS"), 0o755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"), []byte("old"), 0o755)).To(Succeed())
			payload = filepath.Join(dir, "mac.zip")
			writeZip(payload, macAppEntries("new"))
		})

		It("installs the new bundle and keeps the old one as .old", func() {
			a := &updater.Applier{GOOS: "darwin", Extractor: updater.ZipExtractor{}, Log: updater.NopLogger{}}

			Expect(a.Apply(updater.InstallTarget{Kind: updater.KindBundle, Path: installed}, payload)).To(Succeed())

			Expect(os.ReadFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("new")))
			Expect(os.ReadFile(filepath.Join(installed+".old", "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("old")))
			Expect(filepath.Glob(filepath.Join(dir, "Applications", ".notesankify-update-*"))).To(BeEmpty(), "temporary folder removed")
		})

		It("leaves the installed bundle alone when the payload has no bundle", func() {
			writeZip(payload, map[string]string{"README.txt": "x"})
			a := &updater.Applier{GOOS: "darwin", Extractor: updater.ZipExtractor{}, Log: updater.NopLogger{}}

			Expect(a.Apply(updater.InstallTarget{Kind: updater.KindBundle, Path: installed}, payload)).To(MatchError(ContainSubstring("no .app bundle")))

			Expect(os.ReadFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("old")))
			Expect(filepath.Glob(filepath.Join(dir, "Applications", ".notesankify-update-*"))).To(BeEmpty(), "temporary folder removed")
		})

		It("leaves the installed bundle alone when the extracted bundle has no Info.plist", func() {
			writeZip(payload, map[string]string{"NotesAnkify.app/Contents/MacOS/notesankify-gui": "new"})
			a := &updater.Applier{GOOS: "darwin", Extractor: updater.ZipExtractor{}, Log: updater.NopLogger{}}

			Expect(a.Apply(updater.InstallTarget{Kind: updater.KindBundle, Path: installed}, payload)).To(MatchError(ContainSubstring("Info.plist")))

			Expect(os.ReadFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("old")))
		})
	})

	Describe("on a Windows executable", func() {
		It("replaces the executable's contents", func() {
			exe := filepath.Join(dir, "NotesAnkify.exe")
			Expect(os.WriteFile(exe, []byte("old"), 0o755)).To(Succeed())
			payload := filepath.Join(dir, "win.zip")
			writeZip(payload, map[string]string{"NotesAnkify.exe": "new"})
			a := &updater.Applier{GOOS: "windows", Extractor: updater.ZipExtractor{}, Log: updater.NopLogger{}}

			Expect(a.Apply(updater.InstallTarget{Kind: updater.KindExe, Path: exe}, payload)).To(Succeed())

			Expect(os.ReadFile(exe)).To(Equal([]byte("new")))
		})

		It("fails when the zip has no executable of that name", func() {
			exe := filepath.Join(dir, "NotesAnkify.exe")
			Expect(os.WriteFile(exe, []byte("old"), 0o755)).To(Succeed())
			payload := filepath.Join(dir, "win.zip")
			writeZip(payload, map[string]string{"Other.exe": "new"})
			a := &updater.Applier{GOOS: "windows", Extractor: updater.ZipExtractor{}, Log: updater.NopLogger{}}

			Expect(a.Apply(updater.InstallTarget{Kind: updater.KindExe, Path: exe}, payload)).To(MatchError(ContainSubstring("does not contain NotesAnkify.exe")))
			Expect(os.ReadFile(exe)).To(Equal([]byte("old")))
		})

		It("takes only the executable at the root of the zip", func() {
			exe := filepath.Join(dir, "NotesAnkify.exe")
			Expect(os.WriteFile(exe, []byte("old"), 0o755)).To(Succeed())
			payload := filepath.Join(dir, "win.zip")
			writeZip(payload, map[string]string{"extra/NotesAnkify.exe": "wrong"})
			a := &updater.Applier{GOOS: "windows", Extractor: updater.ZipExtractor{}, Log: updater.NopLogger{}}

			Expect(a.Apply(updater.InstallTarget{Kind: updater.KindExe, Path: exe}, payload)).To(HaveOccurred())
			Expect(os.ReadFile(exe)).To(Equal([]byte("old")))
		})
	})
})

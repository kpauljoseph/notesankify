package updater_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

var _ = Describe("ZipExtractor", func() {
	var dir string

	BeforeEach(func() { dir = GinkgoT().TempDir() })

	It("recreates directories, files and the executable bit", func() {
		zipPath := filepath.Join(dir, "mac.zip")
		writeZip(zipPath, macAppEntries("binary"))
		dest := filepath.Join(dir, "out")

		Expect(updater.ZipExtractor{}.Extract(zipPath, dest)).To(Succeed())

		bin := filepath.Join(dest, "NotesAnkify.app", "Contents", "MacOS", "notesankify-gui")
		Expect(os.ReadFile(bin)).To(Equal([]byte("binary")))
		Expect(os.ReadFile(filepath.Join(dest, "NotesAnkify.app", "Contents", "Info.plist"))).To(Equal([]byte("<plist/>")))
		if runtime.GOOS != "windows" {
			info, err := os.Stat(bin)
			Expect(err).NotTo(HaveOccurred())
			Expect(info.Mode().Perm() & 0o100).NotTo(BeZero(), "executable bit kept")
		}
	})

	DescribeTable("refuses entries that escape the destination",
		func(name string) {
			zipPath := filepath.Join(dir, "evil.zip")
			writeZip(zipPath, map[string]string{name: "x"})

			Expect(updater.ZipExtractor{}.Extract(zipPath, filepath.Join(dir, "out"))).To(MatchError(ContainSubstring("unsafe path")))
			Expect(filepath.Join(dir, "escape.txt")).NotTo(BeAnExistingFile())
		},
		Entry("parent folder", "../escape.txt"),
		Entry("parent folder inside a path", "NotesAnkify.app/../../escape.txt"),
		Entry("absolute path", "/escape.txt"),
		Entry("backslash parent folder", `..\escape.txt`),
		Entry("drive letter", `C:\escape.txt`),
	)

	It("refuses symlinks", func() {
		zipPath := filepath.Join(dir, "link.zip")
		f, err := os.Create(zipPath)
		Expect(err).NotTo(HaveOccurred())
		zw := zip.NewWriter(f)
		hdr := &zip.FileHeader{Name: "NotesAnkify.app/link"}
		hdr.SetMode(0o777 | os.ModeSymlink)
		w, err := zw.CreateHeader(hdr)
		Expect(err).NotTo(HaveOccurred())
		_, err = w.Write([]byte("/etc"))
		Expect(err).NotTo(HaveOccurred())
		Expect(zw.Close()).To(Succeed())
		Expect(f.Close()).To(Succeed())

		Expect(updater.ZipExtractor{}.Extract(zipPath, filepath.Join(dir, "out"))).To(MatchError(ContainSubstring("symlink")))
	})
})

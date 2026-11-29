package updater_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

func writeMarker(bundle, content string) {
	Expect(os.MkdirAll(filepath.Join(bundle, "Contents"), 0o755)).To(Succeed())
	Expect(os.WriteFile(filepath.Join(bundle, "Contents", "marker"), []byte(content), 0o644)).To(Succeed())
}

func readMarker(bundle string) string {
	b, err := os.ReadFile(filepath.Join(bundle, "Contents", "marker"))
	Expect(err).NotTo(HaveOccurred())
	return string(b)
}

var _ = Describe("SwapBundle", func() {
	var dir, current, staged string

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		current = filepath.Join(dir, "NotesAnkify.app")
		staged = filepath.Join(dir, ".tmp", "NotesAnkify.app")
		writeMarker(current, "old")
		writeMarker(staged, "new")
	})

	It("puts the staged bundle in place and keeps the old one aside", func() {
		backup, err := updater.SwapBundle(current, staged)

		Expect(err).NotTo(HaveOccurred())
		Expect(backup).To(Equal(current + ".old"))
		Expect(readMarker(current)).To(Equal("new"))
		Expect(readMarker(backup)).To(Equal("old"))
		Expect(staged).NotTo(BeADirectory())
	})

	It("replaces a stale backup from an earlier update", func() {
		writeMarker(current+".old", "stale")

		_, err := updater.SwapBundle(current, staged)

		Expect(err).NotTo(HaveOccurred())
		Expect(readMarker(current + ".old")).To(Equal("old"))
	})

	It("restores the current bundle when the staged one cannot be moved", func() {
		Expect(os.RemoveAll(staged)).To(Succeed())

		_, err := updater.SwapBundle(current, staged)

		Expect(err).To(HaveOccurred())
		Expect(readMarker(current)).To(Equal("old"))
		Expect(current + ".old").NotTo(BeADirectory())
	})

	It("leaves everything as it was when the current bundle is missing", func() {
		Expect(os.RemoveAll(current)).To(Succeed())

		_, err := updater.SwapBundle(current, staged)

		Expect(err).To(MatchError(ContainSubstring("move current bundle aside")))
		Expect(readMarker(staged)).To(Equal("new"))
	})
})

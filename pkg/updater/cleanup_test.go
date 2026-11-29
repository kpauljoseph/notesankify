package updater_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

var _ = Describe("RemoveLeftovers", func() {
	var dir string

	BeforeEach(func() { dir = GinkgoT().TempDir() })

	It("removes the previous macOS bundle after an update", func() {
		bundle := filepath.Join(dir, "NotesAnkify.app")
		exe := filepath.Join(bundle, "Contents", "MacOS", "notesankify-gui")
		Expect(os.MkdirAll(filepath.Dir(exe), 0o755)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(bundle+".old", "Contents"), 0o755)).To(Succeed())

		Expect(updater.RemoveLeftovers("darwin", fakeProbe{exe: exe})).To(Succeed())

		Expect(bundle + ".old").NotTo(BeADirectory())
		Expect(bundle).To(BeADirectory())
	})

	It("never removes the bundle it is running from", func() {
		// Started from the leftover itself: NotesAnkify.app.old is the
		// running bundle, and its own ".old" does not exist.
		running := filepath.Join(dir, "NotesAnkify.app.old")
		exe := filepath.Join(running, "Contents", "MacOS", "notesankify-gui")
		Expect(os.MkdirAll(filepath.Dir(exe), 0o755)).To(Succeed())

		Expect(updater.RemoveLeftovers("darwin", fakeProbe{exe: exe})).To(Succeed())

		Expect(running).To(BeADirectory())
	})

	It("removes the hidden old Windows executable", func() {
		exe := filepath.Join(dir, "NotesAnkify.exe")
		old := filepath.Join(dir, ".NotesAnkify.exe.old")
		Expect(os.WriteFile(exe, []byte("new"), 0o755)).To(Succeed())
		Expect(os.WriteFile(old, []byte("old"), 0o755)).To(Succeed())

		Expect(updater.RemoveLeftovers("windows", fakeProbe{exe: exe})).To(Succeed())

		Expect(old).NotTo(BeAnExistingFile())
		Expect(exe).To(BeAnExistingFile())
	})

	It("does nothing when there is nothing to remove or the layout is unknown", func() {
		Expect(updater.RemoveLeftovers("darwin", fakeProbe{exe: "/usr/local/bin/notesankify-gui"})).To(Succeed())
		Expect(updater.RemoveLeftovers("linux", fakeProbe{exe: "/usr/local/bin/notesankify-gui"})).To(Succeed())
	})
})

package updater_test

import (
	"errors"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

// fakeProbe answers the in-place checks from fixed values.
type fakeProbe struct {
	exe      string
	exeErr   error
	writable bool
	free     uint64
	freeErr  error
}

func (f fakeProbe) Executable() (string, error)      { return f.exe, f.exeErr }
func (f fakeProbe) Writable(string) bool             { return f.writable }
func (f fakeProbe) FreeBytes(string) (uint64, error) { return f.free, f.freeErr }

const macExe = "/Applications/NotesAnkify.app/Contents/MacOS/notesankify-gui"

// native turns a slash path into the separator of the OS running the
// tests, as filepath does with the paths the updater derives.
func native(p string) string { return filepath.FromSlash(p) }

var _ = Describe("FindTarget", func() {
	It("derives the bundle from the macOS executable path", func() {
		t, err := updater.FindTarget("darwin", fakeProbe{exe: macExe})
		Expect(err).NotTo(HaveOccurred())
		Expect(t.Kind).To(Equal(updater.KindBundle))
		Expect(t.Path).To(Equal(native("/Applications/NotesAnkify.app")))
	})

	It("refuses a macOS executable that is not inside a bundle", func() {
		_, err := updater.FindTarget("darwin", fakeProbe{exe: "/usr/local/bin/notesankify-gui"})
		Expect(err).To(MatchError(ContainSubstring("not running from an app bundle")))
	})

	It("uses the executable itself on Windows", func() {
		t, err := updater.FindTarget("windows", fakeProbe{exe: `C:\Users\me\NotesAnkify\NotesAnkify.exe`})
		Expect(err).NotTo(HaveOccurred())
		Expect(t.Kind).To(Equal(updater.KindExe))
		Expect(t.Path).To(Equal(`C:\Users\me\NotesAnkify\NotesAnkify.exe`))
	})

	It("reports other platforms as unsupported", func() {
		_, err := updater.FindTarget("linux", fakeProbe{exe: "/usr/local/bin/notesankify-gui"})
		Expect(err).To(MatchError(updater.ErrUnsupportedPlatform))
	})

	It("propagates executable lookup errors", func() {
		_, err := updater.FindTarget("darwin", fakeProbe{exeErr: errors.New("boom")})
		Expect(err).To(MatchError("boom"))
	})
})

var _ = Describe("CheckInPlace", func() {
	bundle := updater.InstallTarget{Kind: updater.KindBundle, Path: native("/Applications/NotesAnkify.app")}
	const size = int64(40 << 20)

	It("allows a writable install with enough space", func() {
		reason, ok := updater.CheckInPlace("darwin", bundle, fakeProbe{writable: true, free: 1 << 30}, "/tmp/stage", size)
		Expect(ok).To(BeTrue())
		Expect(reason).To(BeEmpty())
	})

	It("refuses an app running from a mounted DMG", func() {
		t := updater.InstallTarget{Kind: updater.KindBundle, Path: native("/Volumes/NotesAnkify/NotesAnkify.app")}
		reason, ok := updater.CheckInPlace("darwin", t, fakeProbe{writable: true, free: 1 << 30}, "/tmp/stage", size)
		Expect(ok).To(BeFalse())
		Expect(reason).To(Equal(updater.MoveToApplicationsHint))
	})

	It("refuses a translocated app", func() {
		t := updater.InstallTarget{Kind: updater.KindBundle, Path: native("/private/var/folders/xx/T/AppTranslocation/1234/d/NotesAnkify.app")}
		reason, ok := updater.CheckInPlace("darwin", t, fakeProbe{writable: true, free: 1 << 30}, "/tmp/stage", size)
		Expect(ok).To(BeFalse())
		Expect(reason).To(Equal(updater.MoveToApplicationsHint))
	})

	It("refuses when the install folder is not writable", func() {
		reason, ok := updater.CheckInPlace("darwin", bundle, fakeProbe{writable: false, free: 1 << 30}, "/tmp/stage", size)
		Expect(ok).To(BeFalse())
		Expect(reason).To(ContainSubstring("cannot write to " + native("/Applications")))
	})

	It("refuses when free space is under three times the payload", func() {
		reason, ok := updater.CheckInPlace("darwin", bundle, fakeProbe{writable: true, free: 100 << 20}, "/tmp/stage", size)
		Expect(ok).To(BeFalse())
		Expect(reason).To(ContainSubstring("free space"))
	})

	It("does not block when free space cannot be determined", func() {
		_, ok := updater.CheckInPlace("darwin", bundle, fakeProbe{writable: true, freeErr: errors.New("statfs")}, "/tmp/stage", size)
		Expect(ok).To(BeTrue())
	})

	It("checks a Windows executable's folder", func() {
		exe := updater.InstallTarget{Kind: updater.KindExe, Path: `C:\Users\me\NotesAnkify\NotesAnkify.exe`}
		_, ok := updater.CheckInPlace("windows", exe, fakeProbe{writable: false, free: 1 << 30}, `C:\stage`, size)
		Expect(ok).To(BeFalse())
	})
})

var _ = Describe("OSProbe", func() {
	It("finds a temporary folder writable and reports its free space", func() {
		dir := GinkgoT().TempDir()
		p := updater.OSProbe{}
		Expect(p.Writable(dir)).To(BeTrue())
		Expect(p.Writable(filepath.Join(dir, "missing"))).To(BeFalse())
		Expect(filepath.Glob(filepath.Join(dir, ".notesankify-write-test-*"))).To(BeEmpty(), "probe file removed")
		free, err := p.FreeBytes(dir)
		Expect(err).NotTo(HaveOccurred())
		Expect(free).To(BeNumerically(">", 0))
	})
})

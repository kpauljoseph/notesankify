package updater_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"time"

	"aead.dev/minisign"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

// updateServer serves a manifest, a payload and its signature from memory
// and records the first-check header of every manifest request.
type updateServer struct {
	srv          *httptest.Server
	manifest     string
	manifestCode int
	payload      []byte
	sig          []byte

	mu          sync.Mutex
	firstHeader []string // one entry per manifest request; "" when absent
	otherFirst  []string // the header on any other request
}

func newUpdateServer(priv minisign.PrivateKey, latest string, payloadPath string) *updateServer {
	us := &updateServer{manifestCode: http.StatusOK}
	var err error
	us.payload, err = os.ReadFile(payloadPath)
	Expect(err).NotTo(HaveOccurred())
	us.sig = hashedSignature(priv, us.payload)
	us.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		us.mu.Lock()
		if r.URL.Path == "/version.json" {
			us.firstHeader = append(us.firstHeader, r.Header.Get(updater.FirstCheckHeader))
		} else if h := r.Header.Get(updater.FirstCheckHeader); h != "" {
			us.otherFirst = append(us.otherFirst, r.URL.Path+": "+h)
		}
		code := us.manifestCode
		us.mu.Unlock()
		switch r.URL.Path {
		case "/version.json":
			w.WriteHeader(code)
			_, _ = w.Write([]byte(us.manifest))
		case "/NotesAnkify-macos-universal-" + latest + ".zip":
			w.Header().Set("Content-Length", fmt.Sprint(len(us.payload)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(us.payload)
			}
		case "/NotesAnkify-macos-universal-" + latest + ".zip.minisig":
			_, _ = w.Write(us.sig)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	us.manifest = fmt.Sprintf(`{
	  "latest_version": %q,
	  "update_message": "Bug fixes",
	  "force_update": false,
	  "platform_downloads": {"darwin/all": "%s/dmg", "linux/amd64": "%s/tar"},
	  "update_packages": {"darwin/all": {"url": "%s/NotesAnkify-macos-universal-%s.zip", "signature_url": "%s/NotesAnkify-macos-universal-%s.zip.minisig"}}
	}`, latest, us.srv.URL, us.srv.URL, us.srv.URL, latest, us.srv.URL, latest)
	return us
}

func (us *updateServer) manifestHeaders() []string {
	us.mu.Lock()
	defer us.mu.Unlock()
	return append([]string(nil), us.firstHeader...)
}

func (us *updateServer) headersElsewhere() []string {
	us.mu.Lock()
	defer us.mu.Unlock()
	return append([]string(nil), us.otherFirst...)
}

// eventLog collects manager events safely across goroutines.
type eventLog struct {
	mu     sync.Mutex
	events []updater.Event
}

func (l *eventLog) add(e updater.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, e)
}
func (l *eventLog) states() []updater.State {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]updater.State, len(l.events))
	for i, e := range l.events {
		out[i] = e.State
	}
	return out
}
func (l *eventLog) last() updater.Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.events[len(l.events)-1]
}

// dayStore keeps the last check day in memory, as the GUI keeps it in the
// app's preferences.
type dayStore struct {
	mu  sync.Mutex
	day string
	set int
}

func (d *dayStore) LastCheckDay() string { d.mu.Lock(); defer d.mu.Unlock(); return d.day }
func (d *dayStore) SetLastCheckDay(day string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.day = day
	d.set++
}

var _ = Describe("Manager", func() {
	var (
		dir, installed, payloadPath string
		priv                        minisign.PrivateKey
		pubText                     string
		us                          *updateServer
		events                      *eventLog
		relaunched                  []updater.InstallTarget
		relaunchErr                 error
		opts                        updater.Options
		ctx                         = context.Background()
	)

	BeforeEach(func() {
		_, priv, pubText = newKeyPair()
		dir = GinkgoT().TempDir()
		installed = filepath.Join(dir, "Applications", "NotesAnkify.app")
		exe := filepath.Join(installed, "Contents", "MacOS", "notesankify-gui")
		Expect(os.MkdirAll(filepath.Dir(exe), 0o755)).To(Succeed())
		Expect(os.WriteFile(exe, []byte("old"), 0o755)).To(Succeed())
		payloadPath = filepath.Join(dir, "payload.zip")
		writeZip(payloadPath, macAppEntries("new"))
		us = newUpdateServer(priv, "v1.1.0", payloadPath)
		DeferCleanup(us.srv.Close)
		events = &eventLog{}
		relaunched = nil
		relaunchErr = nil
		opts = updater.Options{
			ManifestURL:    us.srv.URL + "/version.json",
			GitHubURL:      us.srv.URL + "/nope",
			PublicKeys:     []string{pubText, ""},
			StageDir:       filepath.Join(dir, "stage"),
			Client:         us.srv.Client(),
			DownloadClient: us.srv.Client(),
			Probe:          fakeProbe{exe: exe, writable: true, free: 1 << 40},
			Extractor:      updater.ZipExtractor{},
			GOOS:           "darwin",
			GOARCH:         "arm64",
			CurrentVersion: "v1.0.0",
			AutoDownload:   func() bool { return true },
			Log:            updater.NopLogger{},
			OnEvent:        func(e updater.Event) { events.add(e) },
			Relaunch: func(t updater.InstallTarget) error {
				relaunched = append(relaunched, t)
				return relaunchErr
			},
		}
	})

	It("rejects an unparseable public key", func() {
		opts.PublicKeys = []string{"nonsense"}
		_, err := updater.NewManager(opts)
		Expect(err).To(HaveOccurred())
	})

	It("rejects an unparseable backup key", func() {
		opts.PublicKeys = []string{pubText, "nonsense"}
		_, err := updater.NewManager(opts)
		Expect(err).To(MatchError(ContainSubstring("key 2")))
	})

	It("stays idle when already up to date", func() {
		opts.CurrentVersion = "v1.1.0"
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.states()).To(Equal([]updater.State{updater.StateChecking, updater.StateIdle}))
		Expect(m.Ready()).To(BeNil())
	})

	It("downloads, verifies and reports a ready update", func() {
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.states()).To(Equal([]updater.State{
			updater.StateChecking, updater.StateDownloading, updater.StateVerifying, updater.StateReady,
		}))
		ready := m.Ready()
		Expect(ready).NotTo(BeNil())
		Expect(ready.Version).To(Equal("v1.1.0"))
		Expect(ready.Message).To(Equal("Bug fixes"))
		Expect(ready.Target.Path).To(Equal(installed))
		Expect(ready.Staged.PayloadPath).To(BeAnExistingFile())
		Expect(ready.Info.DownloadURL).To(Equal(us.srv.URL + "/dmg"))
	})

	It("accepts a payload signed with the backup key", func() {
		_, backupPriv, backupText := newKeyPair()
		us.sig = hashedSignature(backupPriv, us.payload)
		opts.PublicKeys = []string{pubText, backupText}
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.last().State).To(Equal(updater.StateReady))
		Expect(m.Apply(ctx)).To(Succeed())
		Expect(os.ReadFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("new")))
	})

	It("accepts the backup key alone when the main key is not set", func() {
		_, backupPriv, backupText := newKeyPair()
		us.sig = hashedSignature(backupPriv, us.payload)
		opts.PublicKeys = []string{"", backupText}
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.last().State).To(Equal(updater.StateReady))
	})

	It("offers only the link when the platform has no package", func() {
		opts.GOOS, opts.GOARCH = "linux", "amd64"
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		last := events.last()
		Expect(last.State).To(Equal(updater.StateLinkOnly))
		Expect(last.Info.DownloadURL).To(Equal(us.srv.URL + "/tar"))
		Expect(last.Info.LatestVersion).To(Equal("1.1.0"))
	})

	It("offers only the link when automatic downloads are off", func() {
		opts.AutoDownload = func() bool { return false }
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.last().State).To(Equal(updater.StateLinkOnly))
		Expect(filepath.Join(opts.StageDir, "v1.1.0")).NotTo(BeADirectory())
	})

	It("offers only the link for developer builds", func() {
		opts.CurrentVersion = "v1.0.0-2-gc638a67"
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.last().State).To(Equal(updater.StateLinkOnly))
		Expect(events.last().Reason).To(ContainSubstring("Developer builds"))
	})

	It("offers only the link with the hint when the app runs from a DMG", func() {
		opts.Probe = fakeProbe{exe: "/Volumes/NotesAnkify/NotesAnkify.app/Contents/MacOS/notesankify-gui", writable: true, free: 1 << 40}
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.last().State).To(Equal(updater.StateLinkOnly))
		Expect(events.last().Reason).To(Equal(updater.MoveToApplicationsHint))
	})

	It("offers only the link when no public key is compiled in", func() {
		opts.PublicKeys = []string{"", ""}
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.last().State).To(Equal(updater.StateLinkOnly))
		Expect(filepath.Join(opts.StageDir, "v1.1.0")).NotTo(BeADirectory())
	})

	It("discards a payload with a bad signature and falls back to the link", func() {
		_, other, _ := newKeyPair()
		us.sig = hashedSignature(other, us.payload)
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		last := events.last()
		Expect(last.State).To(Equal(updater.StateFailed))
		Expect(last.Err).To(MatchError(updater.ErrBadSignature))
		Expect(last.Info.DownloadURL).To(Equal(us.srv.URL + "/dmg"))
		Expect(filepath.Join(opts.StageDir, "v1.1.0")).NotTo(BeADirectory())
		Expect(m.Ready()).To(BeNil())
	})

	It("discards a signed payload that is not a NotesAnkify bundle", func() {
		writeZip(payloadPath, map[string]string{"README.txt": "x"})
		us.payload, _ = os.ReadFile(payloadPath)
		us.sig = hashedSignature(priv, us.payload)
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		Expect(events.last().State).To(Equal(updater.StateFailed))
		Expect(filepath.Join(opts.StageDir, "v1.1.0")).NotTo(BeADirectory())
	})

	It("throttles repeated checks", func() {
		opts.CheckInterval = time.Hour
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)
		n := len(events.states())
		m.Check(ctx)

		Expect(events.states()).To(HaveLen(n))
	})

	It("does not offer the same ready update twice in one session", func() {
		opts.CheckInterval = time.Nanosecond
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)
		Expect(events.last().State).To(Equal(updater.StateReady))
		m.Check(ctx)

		Expect(events.states()).To(Equal([]updater.State{
			updater.StateChecking, updater.StateDownloading, updater.StateVerifying, updater.StateReady,
			updater.StateChecking, updater.StateIdle,
		}))
		Expect(m.Ready()).NotTo(BeNil(), "still ready for Restart now")
	})

	It("falls back to GitHub when the manifest is unreachable", func() {
		gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"tag_name":"v1.1.0","body":"gh","html_url":"https://example.test/rel"}`))
		}))
		DeferCleanup(gh.Close)
		opts.ManifestURL = us.srv.URL + "/missing.json"
		opts.GitHubURL = gh.URL
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())

		m.Check(ctx)

		last := events.last()
		Expect(last.State).To(Equal(updater.StateLinkOnly))
		Expect(last.Info.DownloadURL).To(Equal("https://example.test/rel"))
	})

	It("applies a ready update, discards the staged files and relaunches", func() {
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())
		m.Check(ctx)
		Expect(m.Ready()).NotTo(BeNil())

		Expect(m.Apply(ctx)).To(Succeed())

		Expect(os.ReadFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("new")))
		Expect(filepath.Join(opts.StageDir, "v1.1.0")).NotTo(BeADirectory())
		Expect(relaunched).To(Equal([]updater.InstallTarget{{Kind: updater.KindBundle, Path: installed}}))
		Expect(events.last().State).To(Equal(updater.StateApplying))
		Expect(m.Ready()).To(BeNil())
	})

	It("reports relaunch trouble after a successful install", func() {
		relaunchErr = errors.New("open failed")
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())
		m.Check(ctx)

		err = m.Apply(ctx)

		Expect(errors.Is(err, updater.ErrRelaunch)).To(BeTrue())
		Expect(os.ReadFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("new")))
	})

	It("re-verifies before applying and refuses a payload changed on disk", func() {
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())
		m.Check(ctx)
		ready := m.Ready()
		Expect(ready).NotTo(BeNil())
		f, err := os.OpenFile(ready.Staged.PayloadPath, os.O_APPEND|os.O_WRONLY, 0)
		Expect(err).NotTo(HaveOccurred())
		_, _ = f.Write([]byte("x"))
		Expect(f.Close()).To(Succeed())

		Expect(m.Apply(ctx)).To(MatchError(updater.ErrBadSignature))

		Expect(os.ReadFile(filepath.Join(installed, "Contents", "MacOS", "notesankify-gui"))).To(Equal([]byte("old")))
		Expect(relaunched).To(BeEmpty())
		Expect(events.last().State).To(Equal(updater.StateFailed))
	})

	It("refuses to apply when nothing is ready", func() {
		m, err := updater.NewManager(opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Apply(ctx)).To(MatchError(ContainSubstring("no update is ready")))
	})

	Describe("first-check flags", func() {
		var store *dayStore
		var now time.Time

		BeforeEach(func() {
			store = &dayStore{}
			now = utc("2026-12-02 10:00") // a Wednesday
			opts.CheckDays = store
			opts.Now = func() time.Time { return now }
			opts.CheckInterval = time.Nanosecond
			opts.CurrentVersion = "v1.1.0" // up to date: only the check itself matters here
		})

		It("sends both flags on the first check ever and stores today's UTC day", func() {
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			m.Check(ctx)

			Expect(us.manifestHeaders()).To(Equal([]string{"week, month"}))
			Expect(store.LastCheckDay()).To(Equal("2026-12-02"))
		})

		It("sends no header on a later check the same day", func() {
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			m.Check(ctx)
			now = now.Add(5 * time.Hour)
			m.Check(ctx)

			Expect(us.manifestHeaders()).To(Equal([]string{"week, month", ""}))
		})

		It("sends week on the following Monday and month on the first of the month", func() {
			store.day = "2026-12-02"
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			now = utc("2026-12-07 08:00") // Monday
			m.Check(ctx)
			now = utc("2026-12-31 08:00") // Thursday, same month
			m.Check(ctx)
			now = utc("2027-01-01 08:00") // Friday of the same ISO week, new month
			m.Check(ctx)

			Expect(us.manifestHeaders()).To(Equal([]string{"week", "week", "month"}))
			Expect(store.LastCheckDay()).To(Equal("2027-01-01"))
		})

		It("keeps the stored day when the manifest request fails, so the flag is sent again", func() {
			store.day = "2026-11-25"
			us.manifestCode = http.StatusServiceUnavailable
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			m.Check(ctx)

			Expect(store.LastCheckDay()).To(Equal("2026-11-25"))
			Expect(store.set).To(BeZero())

			us.manifestCode = http.StatusOK
			m.Check(ctx)

			// 25 November is in another week and another month.
			Expect(us.manifestHeaders()).To(Equal([]string{"week, month", "week, month"}))
			Expect(store.LastCheckDay()).To(Equal("2026-12-02"))
		})

		It("keeps the stored day when the manifest cannot be read", func() {
			us.manifest = `{"latest_version": `
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			m.Check(ctx)

			Expect(store.set).To(BeZero())
		})

		It("never sends the header to the GitHub fallback or with downloads", func() {
			var ghHeader []string
			gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ghHeader = append(ghHeader, r.Header.Get(updater.FirstCheckHeader))
				_, _ = w.Write([]byte(`{"tag_name":"v1.2.0","body":"gh","html_url":"https://example.test/rel"}`))
			}))
			DeferCleanup(gh.Close)
			us.manifestCode = http.StatusNotFound
			opts.GitHubURL = gh.URL
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			m.Check(ctx)

			Expect(us.manifestHeaders()).To(Equal([]string{"week, month"}), "the manifest request carried the flags")
			Expect(ghHeader).To(Equal([]string{""}))
			Expect(store.set).To(BeZero(), "a GitHub answer is not a successful check of notesankify.com")
		})

		It("sends no flags with downloads during an update", func() {
			opts.CurrentVersion = "v1.0.0"
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			m.Check(ctx)

			Expect(events.last().State).To(Equal(updater.StateReady))
			Expect(us.headersElsewhere()).To(BeEmpty())
		})

		It("sends nothing and stores nothing without a store", func() {
			opts.CheckDays = nil
			m, err := updater.NewManager(opts)
			Expect(err).NotTo(HaveOccurred())

			m.Check(ctx)

			Expect(us.manifestHeaders()).To(Equal([]string{""}))
		})
	})

	It("sends first-check flags only to the production manifest", func() {
		Expect(updater.SendsFirstFlags(updater.DefaultManifestURL)).To(BeTrue())
		Expect(updater.SendsFirstFlags("http://localhost:8000/version.json")).To(BeFalse())
		Expect(updater.SendsFirstFlags("https://notesankify.com/version.json?x")).To(BeFalse())
	})
})

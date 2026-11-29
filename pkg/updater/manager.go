package updater

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"aead.dev/minisign"
)

// State is where the manager is in the update pipeline.
type State int

const (
	StateIdle State = iota
	StateChecking
	StateLinkOnly // a newer version exists but can only be offered as a link
	StateDownloading
	StateVerifying
	StateReady // a verified payload is staged; waiting for the user
	StateApplying
	StateFailed // download, verification or apply failed; link offered
)

func (s State) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateChecking:
		return "checking"
	case StateLinkOnly:
		return "link-only"
	case StateDownloading:
		return "downloading"
	case StateVerifying:
		return "verifying"
	case StateReady:
		return "ready"
	case StateApplying:
		return "applying"
	case StateFailed:
		return "failed"
	}
	return fmt.Sprintf("state(%d)", int(s))
}

// Event is what the GUI receives on every transition.
type Event struct {
	State  State
	Latest string       // latest version from the manifest, when known
	Info   *UpdateInfo  // what to show and where to send the user (LinkOnly, Failed, Ready)
	Ready  *ReadyUpdate // the staged update (Ready, Applying)
	Reason string       // one line for the user (LinkOnly, Failed)
	Err    error
}

// ReadyUpdate is a verified, staged update waiting for a restart.
type ReadyUpdate struct {
	Version     string
	Message     string
	ForceUpdate bool
	Staged      Staged
	Target      InstallTarget
	Info        *UpdateInfo
}

// CheckDayStore keeps the UTC day of the last successful check of the
// manifest, from which the first-check flags are worked out. The GUI keeps
// it in the app's preferences; it never leaves the machine.
type CheckDayStore interface {
	LastCheckDay() string
	SetLastCheckDay(day string)
}

// SendsFirstFlags reports whether checks against manifestURL carry the
// first-check flags. Only the production manifest does, so a rehearsal
// against a local manifest neither sends them nor moves the stored day.
func SendsFirstFlags(manifestURL string) bool {
	return manifestURL == DefaultManifestURL
}

// Options configures a Manager. Zero values get sensible defaults for the
// running program; tests set everything explicitly.
type Options struct {
	ManifestURL string
	GitHubURL   string
	// PublicKeys are the minisign public keys a payload may be signed
	// with: the main key and the backup key. Empty strings are skipped;
	// with no key at all in-place updates are disabled.
	PublicKeys     []string
	StageDir       string
	Client         *http.Client // manifest and HEAD requests
	DownloadClient *http.Client // payload downloads
	Probe          Probe
	Extractor      Extractor
	GOOS, GOARCH   string
	CurrentVersion string
	AutoDownload   func() bool
	Log            Logger
	OnEvent        func(Event)
	CheckInterval  time.Duration // minimum time between checks; default one hour
	// CheckDays, when set, turns on the first-check flags.
	CheckDays CheckDayStore
	// Now is the clock for the first-check flags; default time.Now.
	Now func() time.Time
	// Relaunch starts the installed build; default Relaunch.
	Relaunch func(InstallTarget) error
}

// Manager runs the update pipeline. One check or apply runs at a time.
type Manager struct {
	o      Options
	keys   []minisign.PublicKey
	stager *Stager

	mu    sync.Mutex
	busy  bool
	last  time.Time
	ready *ReadyUpdate
}

// NewManager applies defaults and parses the public keys.
func NewManager(o Options) (*Manager, error) {
	if o.ManifestURL == "" {
		o.ManifestURL = ManifestURL()
	}
	if o.GitHubURL == "" {
		o.GitHubURL = DefaultGitHubLatestURL
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 10 * time.Second}
	}
	if o.DownloadClient == nil {
		o.DownloadClient = NewDownloadClient()
	}
	if o.Probe == nil {
		o.Probe = OSProbe{}
	}
	if o.Extractor == nil {
		o.Extractor = DefaultExtractor()
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.GOARCH == "" {
		o.GOARCH = runtime.GOARCH
	}
	if o.AutoDownload == nil {
		o.AutoDownload = func() bool { return true }
	}
	if o.Log == nil {
		o.Log = NopLogger{}
	}
	if o.CheckInterval == 0 {
		o.CheckInterval = time.Hour
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Relaunch == nil {
		o.Relaunch = Relaunch
	}
	keys, err := ParsePublicKeys(o.PublicKeys...)
	if err != nil {
		return nil, err
	}
	m := &Manager{o: o, keys: keys}
	m.stager = &Stager{Dir: o.StageDir, Client: o.DownloadClient, MaxBytes: DefaultMaxPayloadBytes, Log: o.Log}
	return m, nil
}

// Ready returns the staged update awaiting a restart, if any.
func (m *Manager) Ready() *ReadyUpdate {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ready
}

// fetch gets the manifest, with the first-check flags when they are on,
// and falls back to the GitHub API. The stored day moves only after the
// manifest itself was fetched and read.
func (m *Manager) fetch(ctx context.Context) (*VersionResponse, error) {
	var first FirstFlags
	now := m.o.Now()
	if m.o.CheckDays != nil {
		first = FirstFlagsFor(m.o.CheckDays.LastCheckDay(), now)
	}
	manifest, err := FetchManifest(ctx, m.o.Client, m.o.ManifestURL, first)
	if err == nil {
		if m.o.CheckDays != nil {
			m.o.CheckDays.SetLastCheckDay(DayStamp(now))
		}
		return manifest, nil
	}
	m.o.Log.Debug("Manifest unavailable (%v); trying GitHub", err)
	return FetchGitHubLatest(ctx, m.o.Client, m.o.GitHubURL)
}

// Check runs one pass: fetch the manifest, and if a newer release exists,
// stage and verify its payload. It returns at once when a pass is already
// running or the previous one started less than CheckInterval ago.
func (m *Manager) Check(ctx context.Context) {
	if !m.begin(true) {
		return
	}
	defer m.end()

	m.emit(Event{State: StateChecking})
	manifest, err := m.fetch(ctx)
	if err != nil {
		m.o.Log.Debug("Update check failed: %v", err)
		m.emit(Event{State: StateIdle, Err: err})
		return
	}

	latest := Normalize(manifest.LatestVersion)
	if !IsNewer(m.o.CurrentVersion, latest) {
		m.emit(Event{State: StateIdle, Latest: latest})
		return
	}
	// The user has already been offered this version and chose Later.
	// The design asks for nothing more until the next launch.
	if r := m.Ready(); r != nil && r.Version == latest {
		m.emit(Event{State: StateIdle, Latest: latest})
		return
	}
	info := &UpdateInfo{
		CurrentVersion: strings.TrimPrefix(Normalize(m.o.CurrentVersion), "v"),
		LatestVersion:  strings.TrimPrefix(latest, "v"),
		UpdateMessage:  manifest.UpdateMessage,
		DownloadURL:    manifest.DownloadFor(m.o.GOOS, m.o.GOARCH),
		IsAvailable:    true,
		ForceUpdate:    manifest.ForceUpdate,
	}
	linkOnly := func(reason string) {
		m.emit(Event{State: StateLinkOnly, Latest: latest, Info: info, Reason: reason})
	}
	fail := func(reason string, err error) {
		m.o.Log.Info("Update %s: %s (%v)", latest, reason, err)
		m.emit(Event{State: StateFailed, Latest: latest, Info: info, Reason: reason, Err: err})
	}

	pkg, ok := manifest.PackageFor(m.o.GOOS, m.o.GOARCH)
	switch {
	case !ok, len(m.keys) == 0, m.o.StageDir == "":
		linkOnly("")
		return
	case !IsRelease(m.o.CurrentVersion):
		linkOnly("Developer builds do not update automatically.")
		return
	case !m.o.AutoDownload():
		linkOnly("")
		return
	}

	target, err := FindTarget(m.o.GOOS, m.o.Probe)
	if err != nil {
		m.o.Log.Debug("No in-place target: %v", err)
		linkOnly("")
		return
	}
	if err := os.MkdirAll(m.o.StageDir, 0o755); err != nil {
		m.o.Log.Debug("Cannot create staging folder: %v", err)
		linkOnly("")
		return
	}
	size, err := m.stager.Size(ctx, pkg.URL)
	if err != nil {
		size = DefaultMaxPayloadBytes
	}
	if reason, ok := CheckInPlace(m.o.GOOS, target, m.o.Probe, m.o.StageDir, size); !ok {
		linkOnly(reason)
		return
	}

	m.emit(Event{State: StateDownloading, Latest: latest})
	staged, err := m.stager.Stage(ctx, latest, pkg)
	if err != nil {
		fail("The update could not be downloaded. It will be retried later.", err)
		return
	}

	m.emit(Event{State: StateVerifying, Latest: latest})
	if err := VerifyFileAny(m.keys, staged.PayloadPath, staged.SigPath); err != nil {
		_ = m.stager.Discard(latest)
		fail("The downloaded update could not be verified.", err)
		return
	}
	if err := CheckPayload(m.o.GOOS, staged.PayloadPath); err != nil {
		_ = m.stager.Discard(latest)
		fail("The downloaded update is not a NotesAnkify package.", err)
		return
	}

	ready := &ReadyUpdate{
		Version:     latest,
		Message:     manifest.UpdateMessage,
		ForceUpdate: manifest.ForceUpdate,
		Staged:      staged,
		Target:      target,
		Info:        info,
	}
	m.mu.Lock()
	m.ready = ready
	m.mu.Unlock()
	m.emit(Event{State: StateReady, Latest: latest, Info: info, Ready: ready})
}

// Apply installs the ready update and starts the new build. When it
// returns nil, or an error wrapping ErrRelaunch, the caller must exit.
func (m *Manager) Apply(ctx context.Context) error {
	m.mu.Lock()
	ready := m.ready
	m.mu.Unlock()
	if ready == nil {
		return errors.New("no update is ready")
	}
	if !m.begin(false) {
		return errors.New("an update check is still running; try again in a moment")
	}
	defer m.end()

	m.emit(Event{State: StateApplying, Latest: ready.Version, Ready: ready, Info: ready.Info})

	// The staged file has sat on disk since it was verified; check it again.
	if err := VerifyFileAny(m.keys, ready.Staged.PayloadPath, ready.Staged.SigPath); err != nil {
		_ = m.stager.Discard(ready.Version)
		m.clearReady()
		m.emit(Event{State: StateFailed, Latest: ready.Version, Info: ready.Info, Reason: "The downloaded update could not be verified.", Err: err})
		return err
	}
	applier := &Applier{GOOS: m.o.GOOS, Extractor: m.o.Extractor, Log: m.o.Log}
	if err := applier.Apply(ready.Target, ready.Staged.PayloadPath); err != nil {
		m.emit(Event{State: StateFailed, Latest: ready.Version, Info: ready.Info, Reason: "The update could not be installed.", Err: err})
		return err
	}
	_ = m.stager.Discard(ready.Version)
	m.clearReady()
	if err := m.o.Relaunch(ready.Target); err != nil {
		m.o.Log.Info("Update installed but relaunch failed: %v", err)
		return fmt.Errorf("%w: %v", ErrRelaunch, err)
	}
	return nil
}

// begin claims the manager. With throttle set, it also refuses to start
// a check within CheckInterval of the previous one.
func (m *Manager) begin(throttle bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy {
		return false
	}
	now := time.Now()
	if throttle && !m.last.IsZero() && now.Sub(m.last) < m.o.CheckInterval {
		return false
	}
	if throttle {
		m.last = now
	}
	m.busy = true
	return true
}

func (m *Manager) end() {
	m.mu.Lock()
	m.busy = false
	m.mu.Unlock()
}

func (m *Manager) clearReady() {
	m.mu.Lock()
	m.ready = nil
	m.mu.Unlock()
}

func (m *Manager) emit(e Event) {
	m.o.Log.Debug("Updater: %s", e.State)
	if m.o.OnEvent != nil {
		m.o.OnEvent(e)
	}
}

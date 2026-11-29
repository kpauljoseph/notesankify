package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// DefaultMaxPayloadBytes caps a single update download.
const DefaultMaxPayloadBytes = 200 << 20

// maxSignatureBytes caps the download of a .minisig file.
const maxSignatureBytes = 64 << 10

// idleTimeout aborts a download that makes no progress for this long.
const idleTimeout = 60 * time.Second

// Logger is the subset of pkg/logger the updater uses.
type Logger interface {
	Info(format string, args ...interface{})
	Debug(format string, args ...interface{})
}

// NopLogger discards everything. Tests use it.
type NopLogger struct{}

func (NopLogger) Info(string, ...interface{})  {}
func (NopLogger) Debug(string, ...interface{}) {}

// Staged is a downloaded payload and its signature on disk.
type Staged struct {
	Version     string
	PayloadPath string
	SigPath     string
}

// Stager downloads update payloads into Dir/<version>/.
type Stager struct {
	Dir      string
	Client   *http.Client
	MaxBytes int64
	Log      Logger
}

// DefaultStageDir returns <user cache dir>/NotesAnkify/updates.
func DefaultStageDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "NotesAnkify", "updates"), nil
}

// NewDownloadClient returns a client suited to multi-megabyte downloads:
// bounded time to connect and to receive headers, no overall deadline.
// Progress is guarded per read by the idle timeout in download.
func NewDownloadClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}}
}

// Stage downloads the payload and signature for version unless both are
// already present. Staged folders for other versions are removed first.
// The manifest is not signed, so the version and the file name taken from
// the URL are checked to be plain names before anything is written.
func (s *Stager) Stage(ctx context.Context, version string, pkg Package) (Staged, error) {
	if !isPlainName(version) {
		return Staged{}, fmt.Errorf("refusing to stage version %q", version)
	}
	name, err := fileNameFromURL(pkg.URL)
	if err != nil {
		return Staged{}, err
	}
	if err := s.cleanupExcept(version); err != nil {
		s.log().Debug("Could not clean old staged updates: %v", err)
	}
	dir := filepath.Join(s.Dir, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Staged{}, fmt.Errorf("create staging folder: %w", err)
	}
	st := Staged{
		Version:     version,
		PayloadPath: filepath.Join(dir, name),
		SigPath:     filepath.Join(dir, name+".minisig"),
	}
	if isRegularFile(st.PayloadPath) && isRegularFile(st.SigPath) {
		s.log().Debug("Reusing staged update %s", st.PayloadPath)
		return st, nil
	}
	if err := s.download(ctx, pkg.SignatureURL, st.SigPath, maxSignatureBytes); err != nil {
		return Staged{}, fmt.Errorf("download signature: %w", err)
	}
	if err := s.download(ctx, pkg.URL, st.PayloadPath, s.maxBytes()); err != nil {
		return Staged{}, fmt.Errorf("download payload: %w", err)
	}
	return st, nil
}

// Discard removes everything staged for version.
func (s *Stager) Discard(version string) error {
	if !isPlainName(version) {
		return fmt.Errorf("refusing to discard version %q", version)
	}
	return os.RemoveAll(filepath.Join(s.Dir, version))
}

// Size asks the server for the payload size without downloading it.
func (s *Stager) Size(ctx context.Context, rawURL string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", UserAgent())
	resp, err := s.Client.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HEAD %s: status %d", rawURL, resp.StatusCode)
	}
	if resp.ContentLength < 0 {
		return 0, errors.New("server did not report the payload size")
	}
	return resp.ContentLength, nil
}

func (s *Stager) maxBytes() int64 {
	if s.MaxBytes > 0 {
		return s.MaxBytes
	}
	return DefaultMaxPayloadBytes
}

func (s *Stager) log() Logger {
	if s.Log == nil {
		return NopLogger{}
	}
	return s.Log
}

// download fetches rawURL into dst via a temporary ".part" file, so a
// partial download is never mistaken for a complete one.
func (s *Stager) download(ctx context.Context, rawURL, dst string, max int64) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent())
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", rawURL, resp.StatusCode)
	}

	tmp := dst + ".part"
	defer os.Remove(tmp)
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	body := &idleReader{r: resp.Body, timer: time.AfterFunc(idleTimeout, cancel)}
	defer body.timer.Stop()
	n, err := io.Copy(f, io.LimitReader(body, max+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > max {
		return fmt.Errorf("download of %s exceeds the %d byte limit", rawURL, max)
	}
	return os.Rename(tmp, dst)
}

// idleReader resets a timer on every read; the timer cancels the request
// context when no bytes arrive for idleTimeout.
type idleReader struct {
	r     io.Reader
	timer *time.Timer
}

func (ir *idleReader) Read(p []byte) (int, error) {
	n, err := ir.r.Read(p)
	ir.timer.Reset(idleTimeout)
	return n, err
}

func (s *Stager) cleanupExcept(keep string) error {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != keep {
			if err := os.RemoveAll(filepath.Join(s.Dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func fileNameFromURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	name := path.Base(u.Path)
	if !isPlainName(name) {
		return "", fmt.Errorf("cannot derive a file name from %s", raw)
	}
	return name, nil
}

// isPlainName reports whether s can be used as one path element on every
// platform: not empty, not "." or "..", and without separators.
func isPlainName(s string) bool {
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, `/\:`) {
		return false
	}
	return filepath.IsLocal(s)
}

func isRegularFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

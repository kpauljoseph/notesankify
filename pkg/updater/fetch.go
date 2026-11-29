package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/kpauljoseph/notesankify/pkg/version"
)

const (
	// DefaultManifestURL is where released builds look for updates.
	DefaultManifestURL = "https://notesankify.com/version.json"
	// ManifestURLEnv overrides the manifest URL. It exists to rehearse a
	// release against a locally served manifest before it is published.
	ManifestURLEnv = "NOTESANKIFY_UPDATE_URL"
	// DefaultGitHubLatestURL is the fallback when the manifest is unreachable.
	DefaultGitHubLatestURL = "https://api.github.com/repos/kpauljoseph/notesankify/releases/latest"
	// FirstCheckHeader carries the first-check flags on the manifest request
	// (design/2026-11-29-first-check-flags.md).
	FirstCheckHeader = "X-NotesAnkify-First"
)

// ManifestURL returns the manifest location, honouring the override.
func ManifestURL() string {
	if u := strings.TrimSpace(os.Getenv(ManifestURLEnv)); u != "" {
		return u
	}
	return DefaultManifestURL
}

// UserAgent identifies the app, its version and platform to notesankify.com.
// The Cloudflare Worker counts these requests; nothing else is sent.
func UserAgent() string {
	return UserAgentFor(version.Version, runtime.GOOS, runtime.GOARCH)
}

// UserAgentFor is the User-Agent of a given build:
// "NotesAnkify/<version without v> (<goos>; <goarch>)".
func UserAgentFor(ver, goos, goarch string) string {
	v := strings.TrimPrefix(Normalize(ver), "v")
	return fmt.Sprintf("NotesAnkify/%s (%s; %s)", v, goos, goarch)
}

// FirstFlags says whether a check is this install's first successful one
// in the current ISO week and in the current calendar month, both in UTC.
type FirstFlags struct {
	Week  bool
	Month bool
}

// Header is the value of FirstCheckHeader: "week", "month", "week, month",
// or empty when no flag applies and the header is left out.
func (f FirstFlags) Header() string {
	var words []string
	if f.Week {
		words = append(words, "week")
	}
	if f.Month {
		words = append(words, "month")
	}
	return strings.Join(words, ", ")
}

// dayLayout is the stored form of the last successful check's UTC day.
const dayLayout = "2006-01-02"

// DayStamp is t's UTC calendar day, the form stored after a check.
func DayStamp(t time.Time) string {
	return t.UTC().Format(dayLayout)
}

// FirstFlagsFor compares the stored day of the last successful check with
// now. No stored day, or one that cannot be read, sends both flags.
func FirstFlagsFor(lastDay string, now time.Time) FirstFlags {
	now = now.UTC()
	last, err := time.Parse(dayLayout, strings.TrimSpace(lastDay))
	if err != nil {
		return FirstFlags{Week: true, Month: true}
	}
	ly, lw := last.ISOWeek()
	ny, nw := now.ISOWeek()
	return FirstFlags{
		Week:  ly != ny || lw != nw,
		Month: last.Year() != now.Year() || last.Month() != now.Month(),
	}
}

// FetchManifest downloads and decodes version.json. The first-check header
// is added only when a flag applies.
func FetchManifest(ctx context.Context, client *http.Client, url string, first FirstFlags) (*VersionResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent())
	req.Header.Set("Accept", "application/json")
	if h := first.Header(); h != "" {
		req.Header.Set(FirstCheckHeader, h)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch manifest: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("manifest: server returned status %d", resp.StatusCode)
	}

	var m VersionResponse
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	if strings.TrimSpace(m.LatestVersion) == "" {
		return nil, errors.New("manifest has no latest_version")
	}
	return &m, nil
}

// FetchGitHubLatest is the fallback when the manifest is unreachable. The
// result has a download page and no update packages, so the app can only
// offer the link. It never carries the first-check header.
func FetchGitHubLatest(ctx context.Context, client *http.Client, url string) (*VersionResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent())
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch GitHub release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}

	var rel GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode GitHub release: %w", err)
	}
	return &VersionResponse{
		LatestVersion: rel.TagName,
		UpdateMessage: rel.Body,
		DownloadURL:   rel.HTMLURL,
	}, nil
}

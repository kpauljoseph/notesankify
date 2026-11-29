package updater

// VersionResponse is version.json. Fields the app does not know are
// ignored, so later versions can add to the file without breaking this one.
// The released v1.0.0 reads latest_version, update_message, force_update
// and platform_downloads; those must keep their meaning.
type VersionResponse struct {
	LatestVersion     string            `json:"latest_version"`
	MinVersion        string            `json:"min_version"`
	DownloadURL       string            `json:"download_url"`
	ReleaseNotesURL   string            `json:"release_notes_url"`
	UpdateMessage     string            `json:"update_message"`
	ForceUpdate       bool              `json:"force_update"`
	PlatformDownloads map[string]string `json:"platform_downloads"`
	// UpdatePackages lists the signed in-app update payload per platform.
	// Platforms without an entry only get the download link.
	UpdatePackages map[string]Package `json:"update_packages"`
}

type UpdateInfo struct {
	CurrentVersion string
	LatestVersion  string
	UpdateMessage  string
	DownloadURL    string
	IsAvailable    bool
	ForceUpdate    bool
}

type GitHubRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Package describes a signed update payload for one platform.
type Package struct {
	URL          string `json:"url"`
	SignatureURL string `json:"signature_url"`
}

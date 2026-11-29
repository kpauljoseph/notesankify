package updater

import "runtime"

// PlatformKey returns the key used in version.json for a platform. macOS
// ships one universal binary, so every darwin build maps to "darwin/all".
func PlatformKey(goos, goarch string) string {
	if goos == "darwin" {
		return "darwin/all"
	}
	return goos + "/" + goarch
}

// CurrentPlatformKey is PlatformKey for the running program.
func CurrentPlatformKey() string {
	return PlatformKey(runtime.GOOS, runtime.GOARCH)
}

// PackageFor returns the update payload for a platform, if the manifest
// has a complete entry for it.
func (v VersionResponse) PackageFor(goos, goarch string) (Package, bool) {
	p, ok := v.UpdatePackages[PlatformKey(goos, goarch)]
	if !ok || p.URL == "" || p.SignatureURL == "" {
		return Package{}, false
	}
	return p, true
}

// DownloadFor returns the manual download URL for a platform, falling back
// to the generic download_url.
func (v VersionResponse) DownloadFor(goos, goarch string) string {
	if u, ok := v.PlatformDownloads[PlatformKey(goos, goarch)]; ok && u != "" {
		return u
	}
	return v.DownloadURL
}

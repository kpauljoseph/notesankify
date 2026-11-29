package updater

import (
	"strings"

	"golang.org/x/mod/semver"
)

// Normalize trims whitespace and guarantees the leading "v" that
// golang.org/x/mod/semver requires. An empty string stays empty.
func Normalize(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return v
}

// IsRelease reports whether v names a tagged release such as v1.2.3.
// Developer builds ("dev", "v1.0.0-2-gc638a67") and pre-releases are not.
func IsRelease(v string) bool {
	n := Normalize(v)
	return semver.IsValid(n) && semver.Prerelease(n) == "" && semver.Build(n) == ""
}

// IsNewer reports whether latest is a release newer than current. A current
// version that is not valid semver at all never sees updates, so a "dev"
// build is never nagged; a git-describe build compares as a pre-release of
// its base version and therefore sees the base release as newer.
func IsNewer(current, latest string) bool {
	l := Normalize(latest)
	if !IsRelease(l) {
		return false
	}
	c := Normalize(current)
	if !semver.IsValid(c) {
		return false
	}
	return semver.Compare(l, c) > 0
}

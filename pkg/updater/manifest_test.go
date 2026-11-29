package updater_test

import (
	"encoding/json"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

const sampleManifest = `{
  "latest_version": "v1.1.0",
  "min_version": "v1.1.0",
  "download_url": "https://notesankify.com/download",
  "update_message": "New version",
  "force_update": false,
  "platform_downloads": {
    "darwin/all": "https://example.test/NotesAnkify-macos-universal-v1.1.0.dmg",
    "linux/amd64": "https://example.test/NotesAnkify-linux-amd64-v1.1.0.tar.xz"
  },
  "update_packages": {
    "darwin/all": {"url": "https://example.test/mac.zip", "signature_url": "https://example.test/mac.zip.minisig"},
    "windows/amd64": {"url": "https://example.test/win.zip", "signature_url": ""}
  }
}`

// releasedManifest is version.json in the shape the design gives for
// v1.1.0: everything v1.0.0 reads, plus the update_packages block.
const releasedManifest = `{
  "latest_version": "v1.1.0",
  "min_version": "v1.1.0",
  "update_message": "New version v1.1.0 is available with improvements and bug fixes!",
  "force_update": false,
  "platform_downloads": {
    "windows/amd64": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-windows-amd64-v1.1.0.zip",
    "windows/arm64": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-windows-arm64-v1.1.0.zip",
    "darwin/all": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-macos-universal-v1.1.0.dmg",
    "linux/amd64": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-linux-amd64-v1.1.0.tar.xz"
  },
  "update_packages": {
    "darwin/all": {"url": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-macos-universal-v1.1.0.zip", "signature_url": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-macos-universal-v1.1.0.zip.minisig"},
    "windows/amd64": {"url": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-windows-amd64-v1.1.0.zip", "signature_url": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-windows-amd64-v1.1.0.zip.minisig"},
    "windows/arm64": {"url": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-windows-arm64-v1.1.0.zip", "signature_url": "https://github.com/kpauljoseph/notesankify/releases/download/v1.1.0/NotesAnkify-windows-arm64-v1.1.0.zip.minisig"}
  }
}`

// legacyVersionResponse is the struct the released v1.0.0 decodes
// version.json into (pkg/updater/types.go at v1.0.0), copied so this test
// keeps checking it after the type here changes.
type legacyVersionResponse struct {
	LatestVersion     string            `json:"latest_version"`
	MinVersion        string            `json:"min_version"`
	DownloadURL       string            `json:"download_url"`
	ReleaseNotesURL   string            `json:"release_notes_url"`
	UpdateMessage     string            `json:"update_message"`
	ForceUpdate       bool              `json:"force_update"`
	PlatformDownloads map[string]string `json:"platform_downloads"`
}

var _ = Describe("Manifest", func() {
	var m updater.VersionResponse

	BeforeEach(func() {
		Expect(json.Unmarshal([]byte(sampleManifest), &m)).To(Succeed())
	})

	It("maps every macOS build to darwin/all", func() {
		Expect(updater.PlatformKey("darwin", "arm64")).To(Equal("darwin/all"))
		Expect(updater.PlatformKey("darwin", "amd64")).To(Equal("darwin/all"))
		Expect(updater.PlatformKey("windows", "amd64")).To(Equal("windows/amd64"))
	})

	It("returns the package for a platform that has one", func() {
		pkg, ok := m.PackageFor("darwin", "arm64")
		Expect(ok).To(BeTrue())
		Expect(pkg.URL).To(Equal("https://example.test/mac.zip"))
		Expect(pkg.SignatureURL).To(Equal("https://example.test/mac.zip.minisig"))
	})

	It("reports no package for a platform that is absent", func() {
		_, ok := m.PackageFor("linux", "amd64")
		Expect(ok).To(BeFalse())
	})

	It("reports no package when the signature URL is missing", func() {
		_, ok := m.PackageFor("windows", "amd64")
		Expect(ok).To(BeFalse())
	})

	It("prefers the platform download and falls back to download_url", func() {
		Expect(m.DownloadFor("linux", "amd64")).To(Equal("https://example.test/NotesAnkify-linux-amd64-v1.1.0.tar.xz"))
		Expect(m.DownloadFor("windows", "arm64")).To(Equal("https://notesankify.com/download"))
	})

	It("ignores fields it does not know, at the top level and inside a package", func() {
		future := strings.Replace(sampleManifest, `"latest_version"`,
			`"delta_packages": {"darwin/all": [1, 2]}, "channel": "stable", "latest_version"`, 1)
		future = strings.Replace(future, `"url": "https://example.test/mac.zip",`,
			`"url": "https://example.test/mac.zip", "sha256": "abc", "size": 12,`, 1)

		var f updater.VersionResponse
		Expect(json.Unmarshal([]byte(future), &f)).To(Succeed())

		Expect(f.LatestVersion).To(Equal("v1.1.0"))
		pkg, ok := f.PackageFor("darwin", "arm64")
		Expect(ok).To(BeTrue())
		Expect(pkg.URL).To(Equal("https://example.test/mac.zip"))
	})

	Describe("the manifest v1.1.0 publishes, read by the released v1.0.0", func() {
		var legacy legacyVersionResponse

		BeforeEach(func() {
			Expect(json.Unmarshal([]byte(releasedManifest), &legacy)).To(Succeed())
		})

		It("still decodes and names the new version", func() {
			Expect(legacy.LatestVersion).To(Equal("v1.1.0"))
			Expect(legacy.UpdateMessage).NotTo(BeEmpty())
			Expect(legacy.ForceUpdate).To(BeFalse())
		})

		DescribeTable("has the download link v1.0.0 looks up for every platform it was released for",
			func(key, suffix string) {
				// v1.0.0 fails the check, and falls back to the GitHub API,
				// when its platform key is missing.
				Expect(legacy.PlatformDownloads).To(HaveKeyWithValue(key, HaveSuffix(suffix)))
			},
			Entry("macOS", "darwin/all", "-v1.1.0.dmg"),
			Entry("Windows amd64", "windows/amd64", "NotesAnkify-windows-amd64-v1.1.0.zip"),
			Entry("Windows arm64", "windows/arm64", "NotesAnkify-windows-arm64-v1.1.0.zip"),
			Entry("Linux amd64", "linux/amd64", "-v1.1.0.tar.xz"),
		)

		It("is read the same way by this version", func() {
			var current updater.VersionResponse
			Expect(json.Unmarshal([]byte(releasedManifest), &current)).To(Succeed())
			for _, p := range [][2]string{{"darwin", "arm64"}, {"windows", "amd64"}, {"windows", "arm64"}} {
				pkg, ok := current.PackageFor(p[0], p[1])
				Expect(ok).To(BeTrue(), p[0]+"/"+p[1])
				Expect(pkg.SignatureURL).To(Equal(pkg.URL + ".minisig"))
			}
			_, ok := current.PackageFor("linux", "amd64")
			Expect(ok).To(BeFalse(), "Linux keeps the download link")
		})
	})
})

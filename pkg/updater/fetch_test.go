package updater_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

// The User-Agent rules of the counting Worker, cloudflare/worker.js on
// feat/usage-metrics. A User-Agent that fails them is served but not
// counted. The last spec below compares these copies with worker.js
// whenever that file is in the tree.
var (
	workerAgent      = regexp.MustCompile(`^NotesAnkify\/(\S+) \((\w+); (\w+)\)$`)
	workerVersion    = regexp.MustCompile(`^\d{1,3}\.\d{1,3}\.\d{1,3}(-[0-9A-Za-z.]{1,12})?$`)
	workerSystems    = []string{"darwin", "windows", "linux"}
	workerProcessors = []string{"amd64", "arm64"}
)

func workerCounts(ua string) bool {
	m := workerAgent.FindStringSubmatch(ua)
	if m == nil {
		return false
	}
	return workerVersion.MatchString(m[1]) &&
		containsString(workerSystems, m[2]) && containsString(workerProcessors, m[3])
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func utc(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	Expect(err).NotTo(HaveOccurred())
	return t.UTC()
}

var _ = Describe("Fetching the manifest", func() {
	It("uses the override URL when the environment variable is set", func() {
		GinkgoT().Setenv(updater.ManifestURLEnv, "http://localhost:1/version.json")
		Expect(updater.ManifestURL()).To(Equal("http://localhost:1/version.json"))
	})

	It("uses the production URL otherwise", func() {
		GinkgoT().Setenv(updater.ManifestURLEnv, "")
		Expect(updater.ManifestURL()).To(Equal(updater.DefaultManifestURL))
	})

	It("identifies the app, version and platform in the User-Agent", func() {
		ua := updater.UserAgent()
		Expect(ua).To(HavePrefix("NotesAnkify/"))
		Expect(ua).To(HaveSuffix("(" + runtime.GOOS + "; " + runtime.GOARCH + ")"))
		Expect(ua).NotTo(ContainSubstring("/v"), "version is sent without the v prefix")
	})

	DescribeTable("builds a User-Agent the counting Worker accepts for every platform the app is released for",
		func(goos, goarch string) {
			ua := updater.UserAgentFor("v1.1.0", goos, goarch)
			Expect(ua).To(Equal("NotesAnkify/1.1.0 (" + goos + "; " + goarch + ")"))
			Expect(workerCounts(ua)).To(BeTrue(), ua)
		},
		Entry("macOS on Apple silicon", "darwin", "arm64"),
		Entry("macOS on Intel", "darwin", "amd64"),
		Entry("Windows x64", "windows", "amd64"),
		Entry("Windows on Arm", "windows", "arm64"),
		Entry("Linux x64", "linux", "amd64"),
	)

	DescribeTable("leaves out what the Worker is not meant to count",
		func(version string, counted bool) {
			Expect(workerCounts(updater.UserAgentFor(version, "darwin", "arm64"))).To(Equal(counted), version)
		},
		Entry("a release", "v1.1.0", true),
		Entry("a release candidate tag", "v1.2.0-rc.1", true),
		Entry("a build from a dirty tree at a tag", "v1.1.0-dirty", true),
		Entry("a build between tags", "v1.0.0-2-gc638a67", false),
		Entry("a build without a version", "dev", false),
	)

	It("sends the User-Agent and decodes the manifest", func() {
		var gotAgent string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAgent = r.Header.Get("User-Agent")
			_, _ = w.Write([]byte(sampleManifest))
		}))
		defer srv.Close()

		m, err := updater.FetchManifest(context.Background(), srv.Client(), srv.URL+"/version.json", updater.FirstFlags{})

		Expect(err).NotTo(HaveOccurred())
		Expect(m.LatestVersion).To(Equal("v1.1.0"))
		Expect(gotAgent).To(Equal(updater.UserAgent()))
	})

	DescribeTable("sends the first-check header only when a flag applies",
		func(flags updater.FirstFlags, want string, present bool) {
			var got []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Values(updater.FirstCheckHeader)
				_, _ = w.Write([]byte(sampleManifest))
			}))
			defer srv.Close()

			_, err := updater.FetchManifest(context.Background(), srv.Client(), srv.URL, flags)

			Expect(err).NotTo(HaveOccurred())
			if present {
				Expect(got).To(Equal([]string{want}))
			} else {
				Expect(got).To(BeEmpty())
			}
		},
		Entry("none", updater.FirstFlags{}, "", false),
		Entry("week", updater.FirstFlags{Week: true}, "week", true),
		Entry("month", updater.FirstFlags{Month: true}, "month", true),
		Entry("both", updater.FirstFlags{Week: true, Month: true}, "week, month", true),
	)

	It("fails on a non-200 response", func() {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		_, err := updater.FetchManifest(context.Background(), srv.Client(), srv.URL+"/version.json", updater.FirstFlags{})

		Expect(err).To(MatchError(ContainSubstring("404")))
	})

	It("fails on a manifest without a version", func() {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{}`))
		}))
		defer srv.Close()

		_, err := updater.FetchManifest(context.Background(), srv.Client(), srv.URL, updater.FirstFlags{})

		Expect(err).To(MatchError(ContainSubstring("latest_version")))
	})

	It("turns a GitHub release into a link-only manifest and sends no first-check header", func() {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			Expect(r.Header.Get("User-Agent")).To(Equal(updater.UserAgent()))
			Expect(r.Header.Values(updater.FirstCheckHeader)).To(BeEmpty())
			_, _ = w.Write([]byte(`{"tag_name":"v1.2.0","body":"notes","html_url":"https://example.test/rel"}`))
		}))
		defer srv.Close()

		m, err := updater.FetchGitHubLatest(context.Background(), srv.Client(), srv.URL)

		Expect(err).NotTo(HaveOccurred())
		Expect(m.LatestVersion).To(Equal("v1.2.0"))
		Expect(m.UpdateMessage).To(Equal("notes"))
		Expect(m.DownloadURL).To(Equal("https://example.test/rel"))
		Expect(m.UpdatePackages).To(BeEmpty())
	})

	It("matches the Worker's rules when cloudflare/worker.js is in the tree", func() {
		src, err := os.ReadFile("../../cloudflare/worker.js")
		if os.IsNotExist(err) {
			Skip("cloudflare/worker.js is not on this branch")
		}
		Expect(err).NotTo(HaveOccurred())
		js := string(src)
		Expect(js).To(ContainSubstring("const AGENT_APP = /" + workerAgent.String() + "/;"))
		Expect(js).To(ContainSubstring("const VERSION = /" + workerVersion.String() + "/;"))
		Expect(js).To(ContainSubstring(`const SYSTEMS = new Set(["` + strings.Join(workerSystems, `", "`) + `"]);`))
		Expect(js).To(ContainSubstring(`const PROCESSORS = new Set(["` + strings.Join(workerProcessors, `", "`) + `"]);`))
		Expect(js).To(ContainSubstring(`const FIRST_HEADER = "` + updater.FirstCheckHeader + `";`))
	})
})

var _ = Describe("First-check flags", func() {
	// 2026-12-02 is a Wednesday. ISO week 49 of 2026 runs Monday
	// 30 November to Sunday 6 December.
	DescribeTable("FirstFlagsFor compares the stored UTC day with today",
		func(stored, now string, week, month bool) {
			f := updater.FirstFlagsFor(stored, utc(now))
			Expect(f).To(Equal(updater.FirstFlags{Week: week, Month: month}))
		},
		Entry("no stored date sends both", "", "2026-12-02 10:00", true, true),
		Entry("an unreadable stored date sends both", "garbage", "2026-12-02 10:00", true, true),
		Entry("the same day sends none", "2026-12-02", "2026-12-02 23:59", false, false),
		Entry("the next day in the same week sends none", "2026-12-02", "2026-12-03 08:00", false, false),
		Entry("Sunday is still the same week", "2026-12-02", "2026-12-06 23:59", false, false),
		Entry("the following Monday sends week", "2026-12-02", "2026-12-07 00:00", true, false),
		Entry("a new month inside the same week sends month only", "2026-11-30", "2026-12-01 09:00", false, true),
		Entry("the first of a month in a new week sends both", "2027-01-27", "2027-02-01 09:00", true, true),
		Entry("the same week number a year later is a new week", "2025-12-03", "2026-12-02 10:00", true, true),
		Entry("ISO week 53 of 2026 reaches into January 2027", "2026-12-28", "2027-01-03 12:00", false, true),
		Entry("and ISO week 1 of 2027 starts on Monday 4 January", "2027-01-03", "2027-01-04 00:00", true, false),
	)

	It("judges the day in UTC, not the local clock", func() {
		east := time.FixedZone("UTC+05:30", 5*3600+1800)
		// 00:30 on Monday 7 December locally is still Sunday 6 December in UTC.
		local := time.Date(2026, 12, 7, 0, 30, 0, 0, east)
		Expect(updater.DayStamp(local)).To(Equal("2026-12-06"))
		Expect(updater.FirstFlagsFor("2026-12-02", local)).To(Equal(updater.FirstFlags{}))
	})

	It("writes the header words in lower case, week first", func() {
		Expect(updater.FirstFlags{}.Header()).To(Equal(""))
		Expect(updater.FirstFlags{Week: true}.Header()).To(Equal("week"))
		Expect(updater.FirstFlags{Month: true}.Header()).To(Equal("month"))
		Expect(updater.FirstFlags{Week: true, Month: true}.Header()).To(Equal("week, month"))
	})
})

package updater_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

var _ = Describe("Stager", func() {
	var (
		srv       *httptest.Server
		hits      atomic.Int32
		agents    atomic.Value
		payload   = strings.Repeat("p", 1000)
		signature = "untrusted comment: sig\nAAAA\ntrusted comment: t\nBBBB\n"
		stager    *updater.Stager
		pkg       updater.Package
		ctx       = context.Background()
	)

	BeforeEach(func() {
		hits.Store(0)
		agents.Store("")
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			agents.Store(r.Header.Get("User-Agent") + "|" + r.Header.Get(updater.FirstCheckHeader))
			switch r.URL.Path {
			case "/NotesAnkify-macos-universal-v1.1.0.zip":
				w.Header().Set("Content-Length", "1000")
				if r.Method == http.MethodHead {
					return
				}
				_, _ = w.Write([]byte(payload))
			case "/NotesAnkify-macos-universal-v1.1.0.zip.minisig":
				_, _ = w.Write([]byte(signature))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		DeferCleanup(srv.Close)
		stager = &updater.Stager{Dir: GinkgoT().TempDir(), Client: srv.Client(), MaxBytes: 4096, Log: updater.NopLogger{}}
		pkg = updater.Package{
			URL:          srv.URL + "/NotesAnkify-macos-universal-v1.1.0.zip",
			SignatureURL: srv.URL + "/NotesAnkify-macos-universal-v1.1.0.zip.minisig",
		}
	})

	It("downloads the payload and signature into a per-version folder", func() {
		st, err := stager.Stage(ctx, "v1.1.0", pkg)

		Expect(err).NotTo(HaveOccurred())
		Expect(st.Version).To(Equal("v1.1.0"))
		Expect(st.PayloadPath).To(Equal(filepath.Join(stager.Dir, "v1.1.0", "NotesAnkify-macos-universal-v1.1.0.zip")))
		Expect(st.SigPath).To(Equal(st.PayloadPath + ".minisig"))
		Expect(os.ReadFile(st.PayloadPath)).To(Equal([]byte(payload)))
		Expect(os.ReadFile(st.SigPath)).To(Equal([]byte(signature)))
		Expect(filepath.Glob(filepath.Join(stager.Dir, "v1.1.0", "*.part"))).To(BeEmpty())
	})

	It("sends the User-Agent and no first-check header with downloads", func() {
		_, err := stager.Stage(ctx, "v1.1.0", pkg)

		Expect(err).NotTo(HaveOccurred())
		Expect(agents.Load()).To(Equal(updater.UserAgent() + "|"))
	})

	It("reuses an already staged payload without downloading again", func() {
		_, err := stager.Stage(ctx, "v1.1.0", pkg)
		Expect(err).NotTo(HaveOccurred())
		before := hits.Load()

		_, err = stager.Stage(ctx, "v1.1.0", pkg)

		Expect(err).NotTo(HaveOccurred())
		Expect(hits.Load()).To(Equal(before))
	})

	It("removes staged folders for other versions", func() {
		old := filepath.Join(stager.Dir, "v1.0.5")
		Expect(os.MkdirAll(old, 0o755)).To(Succeed())

		_, err := stager.Stage(ctx, "v1.1.0", pkg)

		Expect(err).NotTo(HaveOccurred())
		Expect(old).NotTo(BeADirectory())
	})

	It("refuses payloads over the size cap and leaves no partial file", func() {
		stager.MaxBytes = 100

		_, err := stager.Stage(ctx, "v1.1.0", pkg)

		Expect(err).To(MatchError(ContainSubstring("exceeds")))
		Expect(filepath.Glob(filepath.Join(stager.Dir, "v1.1.0", "*"))).To(ConsistOf(HaveSuffix(".minisig")))
	})

	It("fails when the server does not have the payload", func() {
		pkg.URL = srv.URL + "/missing.zip"

		_, err := stager.Stage(ctx, "v1.1.0", pkg)

		Expect(err).To(MatchError(ContainSubstring("404")))
	})

	DescribeTable("refuses payload URLs that do not end in a plain file name",
		func(path string) {
			pkg.URL = srv.URL + path

			_, err := stager.Stage(ctx, "v1.1.0", pkg)

			Expect(err).To(MatchError(ContainSubstring("file name")))
			Expect(filepath.Join(stager.Dir, "v1.1.0")).NotTo(BeADirectory())
		},
		Entry("a folder", "/"),
		Entry("the parent folder", "/a/.."),
		Entry("an encoded parent folder", "/%2e%2e"),
		Entry("an encoded backslash", "/x%5C..%5Cevil.zip"),
	)

	It("refuses a version that is not a plain folder name", func() {
		_, err := stager.Stage(ctx, "../v1.1.0", pkg)

		Expect(err).To(MatchError(ContainSubstring("version")))
	})

	It("reports the payload size from a HEAD request", func() {
		Expect(stager.Size(ctx, pkg.URL)).To(BeEquivalentTo(1000))
	})

	It("discards a staged version", func() {
		_, err := stager.Stage(ctx, "v1.1.0", pkg)
		Expect(err).NotTo(HaveOccurred())

		Expect(stager.Discard("v1.1.0")).To(Succeed())

		Expect(filepath.Join(stager.Dir, "v1.1.0")).NotTo(BeADirectory())
	})
})

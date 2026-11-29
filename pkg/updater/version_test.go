package updater_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

var _ = Describe("Version helpers", func() {
	DescribeTable("Normalize adds the leading v",
		func(in, want string) { Expect(updater.Normalize(in)).To(Equal(want)) },
		Entry("bare", "1.2.3", "v1.2.3"),
		Entry("already prefixed", "v1.2.3", "v1.2.3"),
		Entry("whitespace", "  v1.2.3\n", "v1.2.3"),
		Entry("empty", "", ""),
	)

	DescribeTable("IsRelease accepts only tagged releases",
		func(in string, want bool) { Expect(updater.IsRelease(in)).To(Equal(want)) },
		Entry("release", "v1.1.0", true),
		Entry("release without v", "1.1.0", true),
		Entry("git describe dev build", "v1.0.0-2-gc638a67", false),
		Entry("release candidate", "v1.1.0-rc1", false),
		Entry("dev", "dev", false),
		Entry("empty", "", false),
	)

	DescribeTable("IsNewer compares numerically and ignores non-releases",
		func(current, latest string, want bool) { Expect(updater.IsNewer(current, latest)).To(Equal(want)) },
		Entry("simple", "v1.0.0", "v1.1.0", true),
		Entry("ten is newer than nine", "v1.9.0", "v1.10.0", true),
		Entry("nine is not newer than ten", "v1.10.0", "v1.9.0", false),
		Entry("equal", "v1.1.0", "v1.1.0", false),
		Entry("dev build sees the release", "v1.0.0-2-gc638a67", "v1.0.0", true),
		Entry("unparseable current never updates", "dev", "v1.1.0", false),
		Entry("latest must be a release", "v1.0.0", "v1.1.0-rc1", false),
	)
})

package elfcheck_test

import (
	"os"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/internal/elfcheck"
)

// The fixtures are the same small C program (testdata/getenv.c) compiled
// without PIC and linked by zig cc 0.13.0 and 0.14.1. See testdata/README.md.
var _ = Describe("Check", func() {
	It("reports glibc objects squeezed onto one address by an old zig linker", func() {
		collisions, err := elfcheck.Check(filepath.Join("testdata", "zig013-aliased"))
		Expect(err).NotTo(HaveOccurred())
		Expect(collisions).To(HaveLen(1))
		Expect(collisions[0].Symbols).To(ContainElements("stderr", "environ", "__environ", "_IO_2_1_stderr_"))
		Expect(collisions[0].String()).To(ContainSubstring("environ"))
	})

	It("accepts the same program linked by a fixed zig", func() {
		collisions, err := elfcheck.Check(filepath.Join("testdata", "zig014-ok"))
		Expect(err).NotTo(HaveOccurred())
		Expect(collisions).To(BeEmpty())
	})

	It("accepts the running test binary", func() {
		if runtime.GOOS != "linux" {
			Skip("the test binary is only an ELF file on Linux")
		}
		exe, err := os.Executable()
		Expect(err).NotTo(HaveOccurred())
		collisions, err := elfcheck.Check(exe)
		Expect(err).NotTo(HaveOccurred())
		Expect(collisions).To(BeEmpty())
	})

	It("fails on a file that is not an executable", func() {
		_, err := elfcheck.Check(filepath.Join("testdata", "README.md"))
		Expect(err).To(HaveOccurred())
	})
})

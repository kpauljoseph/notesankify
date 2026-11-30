package elfcheck_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestElfCheck(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "ElfCheck Suite")
}

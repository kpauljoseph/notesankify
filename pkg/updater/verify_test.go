package updater_test

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"strings"

	"aead.dev/minisign"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kpauljoseph/notesankify/pkg/updater"
)

// hashedSignature signs the way the minisign CLI does by default (prehashed).
func hashedSignature(priv minisign.PrivateKey, payload []byte) []byte {
	r := minisign.NewReader(bytes.NewReader(payload))
	_, err := io.Copy(io.Discard, r)
	Expect(err).NotTo(HaveOccurred())
	return r.Sign(priv)
}

// newKeyPair makes a throwaway key pair for one test. No release key is
// ever generated or stored by the tests.
func newKeyPair() (minisign.PublicKey, minisign.PrivateKey, string) {
	pub, priv, err := minisign.GenerateKey(rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	text, err := pub.MarshalText()
	Expect(err).NotTo(HaveOccurred())
	return pub, priv, string(text)
}

var _ = Describe("Signature verification", func() {
	var (
		pub                  minisign.PublicKey
		priv                 minisign.PrivateKey
		dir                  string
		payload              = []byte("update payload bytes")
		payloadPath, sigPath string
	)

	BeforeEach(func() {
		pub, priv, _ = newKeyPair()
		dir = GinkgoT().TempDir()
		payloadPath = filepath.Join(dir, "payload.zip")
		sigPath = payloadPath + ".minisig"
		Expect(os.WriteFile(payloadPath, payload, 0o644)).To(Succeed())
	})

	It("parses a bare base64 key and a full minisign.pub file", func() {
		// MarshalText writes the .pub file: a comment line, then the key.
		file, err := pub.MarshalText()
		Expect(err).NotTo(HaveOccurred())
		lines := strings.Split(strings.TrimSpace(string(file)), "\n")
		Expect(lines).To(HaveLen(2))
		Expect(lines[0]).To(HavePrefix("untrusted comment: "))
		Expect(lines[1]).To(HavePrefix("RW"))

		bare, err := updater.ParsePublicKey(lines[1])
		Expect(err).NotTo(HaveOccurred())
		Expect(bare.Equal(pub)).To(BeTrue())

		padded, err := updater.ParsePublicKey("  " + lines[1] + "\n")
		Expect(err).NotTo(HaveOccurred())
		Expect(padded.Equal(pub)).To(BeTrue())

		full, err := updater.ParsePublicKey(string(file))
		Expect(err).NotTo(HaveOccurred())
		Expect(full.Equal(pub)).To(BeTrue())
	})

	It("rejects garbage as a public key", func() {
		_, err := updater.ParsePublicKey("not a key")
		Expect(err).To(HaveOccurred())
	})

	It("accepts a prehashed signature from the release key", func() {
		Expect(os.WriteFile(sigPath, hashedSignature(priv, payload), 0o644)).To(Succeed())
		Expect(updater.VerifyFile(pub, payloadPath, sigPath)).To(Succeed())
	})

	It("accepts a legacy signature from the release key", func() {
		Expect(os.WriteFile(sigPath, minisign.Sign(priv, payload), 0o644)).To(Succeed())
		Expect(updater.VerifyFile(pub, payloadPath, sigPath)).To(Succeed())
	})

	It("rejects a signature from another key", func() {
		_, other, _ := newKeyPair()
		Expect(os.WriteFile(sigPath, hashedSignature(other, payload), 0o644)).To(Succeed())

		Expect(updater.VerifyFile(pub, payloadPath, sigPath)).To(MatchError(updater.ErrBadSignature))
	})

	It("rejects a tampered payload", func() {
		Expect(os.WriteFile(sigPath, hashedSignature(priv, payload), 0o644)).To(Succeed())
		Expect(os.WriteFile(payloadPath, append(payload, 'x'), 0o644)).To(Succeed())

		Expect(updater.VerifyFile(pub, payloadPath, sigPath)).To(MatchError(updater.ErrBadSignature))
	})

	It("fails when the signature file is missing", func() {
		Expect(updater.VerifyFile(pub, payloadPath, sigPath)).To(MatchError(ContainSubstring("read signature")))
	})

	Describe("with a main and a backup key", func() {
		var (
			mainPub, backupPub   minisign.PublicKey
			mainPriv, backupPriv minisign.PrivateKey
			mainText, backupText string
			keys                 []minisign.PublicKey
		)

		BeforeEach(func() {
			mainPub, mainPriv, mainText = newKeyPair()
			backupPub, backupPriv, backupText = newKeyPair()
			var err error
			keys, err = updater.ParsePublicKeys(mainText, backupText)
			Expect(err).NotTo(HaveOccurred())
		})

		It("parses both keys in order", func() {
			Expect(keys).To(HaveLen(2))
			Expect(keys[0].Equal(mainPub)).To(BeTrue())
			Expect(keys[1].Equal(backupPub)).To(BeTrue())
		})

		It("accepts a payload signed with the main key", func() {
			Expect(os.WriteFile(sigPath, hashedSignature(mainPriv, payload), 0o644)).To(Succeed())
			Expect(updater.VerifyFileAny(keys, payloadPath, sigPath)).To(Succeed())
		})

		It("accepts a payload signed with the backup key", func() {
			Expect(os.WriteFile(sigPath, hashedSignature(backupPriv, payload), 0o644)).To(Succeed())
			Expect(updater.VerifyFileAny(keys, payloadPath, sigPath)).To(Succeed())
		})

		It("accepts a legacy signature from the backup key", func() {
			Expect(os.WriteFile(sigPath, minisign.Sign(backupPriv, payload), 0o644)).To(Succeed())
			Expect(updater.VerifyFileAny(keys, payloadPath, sigPath)).To(Succeed())
		})

		It("rejects a payload signed with a third key", func() {
			_, otherPriv, _ := newKeyPair()
			Expect(os.WriteFile(sigPath, hashedSignature(otherPriv, payload), 0o644)).To(Succeed())
			Expect(updater.VerifyFileAny(keys, payloadPath, sigPath)).To(MatchError(updater.ErrBadSignature))
		})

		It("rejects a tampered payload whichever key signed it", func() {
			Expect(os.WriteFile(sigPath, hashedSignature(backupPriv, payload), 0o644)).To(Succeed())
			Expect(os.WriteFile(payloadPath, append(payload, 'x'), 0o644)).To(Succeed())
			Expect(updater.VerifyFileAny(keys, payloadPath, sigPath)).To(MatchError(updater.ErrBadSignature))
		})

		It("accepts nothing when no key is given", func() {
			Expect(os.WriteFile(sigPath, hashedSignature(mainPriv, payload), 0o644)).To(Succeed())
			Expect(updater.VerifyFileAny(nil, payloadPath, sigPath)).To(MatchError(updater.ErrBadSignature))
		})

		It("skips empty key strings, so one key alone still works", func() {
			only, err := updater.ParsePublicKeys("", backupText)
			Expect(err).NotTo(HaveOccurred())
			Expect(only).To(HaveLen(1))
			Expect(os.WriteFile(sigPath, hashedSignature(backupPriv, payload), 0o644)).To(Succeed())
			Expect(updater.VerifyFileAny(only, payloadPath, sigPath)).To(Succeed())

			none, err := updater.ParsePublicKeys("", "  ")
			Expect(err).NotTo(HaveOccurred())
			Expect(none).To(BeEmpty())
		})

		It("refuses the set when one key is malformed", func() {
			_, err := updater.ParsePublicKeys(mainText, "RWQnot-a-key")
			Expect(err).To(MatchError(ContainSubstring("key 2")))
		})
	})
})

var _ = Describe("The compiled-in release keys", func() {
	It("are empty or valid, and never the same key twice", func() {
		keys, err := updater.ParsePublicKeys(updater.ReleaseKeys()...)
		Expect(err).NotTo(HaveOccurred())
		if len(keys) == 2 {
			Expect(keys[0].Equal(keys[1])).To(BeFalse(), "the backup key must be a different key")
		}
	})

	It("are the main key first and the backup key second", func() {
		Expect(updater.ReleaseKeys()).To(Equal([]string{updater.PublicKey, updater.BackupPublicKey}))
	})
})

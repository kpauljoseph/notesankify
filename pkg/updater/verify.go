package updater

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"aead.dev/minisign"
)

// ErrBadSignature means the payload was not signed by a release key. It
// is never retried: the download is discarded and the user gets the link.
var ErrBadSignature = errors.New("update payload signature does not verify")

// ParsePublicKey decodes a minisign public key. text may be the base64 key
// alone or the full contents of a minisign.pub file.
func ParsePublicKey(text string) (minisign.PublicKey, error) {
	var pub minisign.PublicKey
	if err := pub.UnmarshalText([]byte(strings.TrimSpace(text))); err != nil {
		return minisign.PublicKey{}, err
	}
	return pub, nil
}

// ParsePublicKeys decodes the release keys in order. Empty strings are
// skipped, so an unset backup key leaves only the main one, and no keys at
// all gives an empty list. A key that is set but malformed is an error.
func ParsePublicKeys(texts ...string) ([]minisign.PublicKey, error) {
	var keys []minisign.PublicKey
	for i, text := range texts {
		if strings.TrimSpace(text) == "" {
			continue
		}
		pub, err := ParsePublicKey(text)
		if err != nil {
			return nil, fmt.Errorf("release public key %d: %w", i+1, err)
		}
		keys = append(keys, pub)
	}
	return keys, nil
}

// VerifyFile checks the detached minisign signature at sigPath over the
// whole file at payloadPath against one key.
func VerifyFile(pub minisign.PublicKey, payloadPath, sigPath string) error {
	return VerifyFileAny([]minisign.PublicKey{pub}, payloadPath, sigPath)
}

// VerifyFileAny accepts the payload if the signature verifies against any
// of keys: the main release key or the backup key. The minisign CLI signs
// files in prehashed mode by default; legacy signatures are accepted too.
func VerifyFileAny(keys []minisign.PublicKey, payloadPath, sigPath string) error {
	sig, err := os.ReadFile(sigPath)
	if err != nil {
		return fmt.Errorf("read signature: %w", err)
	}
	data, err := os.ReadFile(payloadPath)
	if err != nil {
		return fmt.Errorf("read payload: %w", err)
	}

	r := minisign.NewReader(bytes.NewReader(data))
	if _, err := io.Copy(io.Discard, r); err != nil {
		return fmt.Errorf("hash payload: %w", err)
	}
	for _, pub := range keys {
		if r.Verify(pub, sig) || minisign.Verify(pub, data, sig) {
			return nil
		}
	}
	return ErrBadSignature
}

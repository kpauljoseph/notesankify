package updater

// The minisign public keys that update payloads are signed with. A payload
// is accepted if its signature verifies against either of them.
//
// PublicKey is the main key, kept on the release machine and used for
// every release. BackupPublicKey belongs to a second key pair that is kept
// offline and used only if the main key is lost or leaked; because the app
// already trusts it, a key change does not need another manual install.
//
// Each value is the second line of the key's .pub file, the one starting
// with "RW". When both are empty the app never installs updates itself and
// only offers the download link. How the keys are made and kept:
// design/2026-11-29-release-signing-keys.md.
const (
	PublicKey       = ""
	BackupPublicKey = ""
)

// ReleaseKeys returns the main key and then the backup key.
func ReleaseKeys() []string {
	return []string{PublicKey, BackupPublicKey}
}

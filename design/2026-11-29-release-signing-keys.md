# Release signing keys: a main key and a backup key

Date: 2026-11-29
Status: the app side is built (`pkg/updater/pubkey.go`, `verify.go`). The
keys themselves do not exist yet; both constants are empty.
Belongs to: `design/2026-09-13-seamless-updates-and-usage-metrics.md`
(section 1, signing key) and section 1 of its amendment of 2026-11-28.

## Decision

The app trusts two minisign public keys. An update payload is installed
only if its `.minisig` verifies against one of them.

- The main key signs every release. Its secret key lives on the release
  Mac at `~/.minisign/minisign.key`, the minisign default, so
  `minisign -Sm <payload>` finds it without options.
- The backup key is never used while the main key is safe. Its secret key
  is kept offline, never on the release Mac. If the main key is lost or
  leaked, releases are signed with the backup key until a later version
  compiles in a new pair; installed copies accept it already, so nobody
  has to install by hand again.

With both constants empty the app never installs an update itself and
offers the download link, exactly as version 1.0.0 does. With only one
set, that one key is trusted. A test fails if both are set to the same key.

## Creating the keys (once, on the release Mac)

Every passphrase goes into the password manager. Nothing below is pasted
into a chat; the public keys are the only output that leaves the Mac.

1. Install minisign (Homebrew has 0.12):

       brew install minisign

2. The main key, at the default place:

       mkdir -p ~/.minisign
       minisign -G -p ~/.minisign/notesankify.pub -s ~/.minisign/minisign.key

   Choose a passphrase. Store the passphrase and a copy of
   `~/.minisign/minisign.key` in the password manager.

3. The backup key, written straight to a removable drive so its secret key
   never lands on the Mac's disk (replace `BACKUP` with the drive's name):

       minisign -G -p ~/.minisign/notesankify-backup.pub -s /Volumes/BACKUP/notesankify-backup.key

   Use a different passphrase. Store that passphrase and a copy of
   `notesankify-backup.key` in the password manager, then eject the drive
   and keep it away from the Mac.

4. Check that both keys sign and verify, before anything depends on them:

       echo test > /tmp/notesankify-key-test.txt
       minisign -Sm /tmp/notesankify-key-test.txt
       minisign -Vm /tmp/notesankify-key-test.txt -p ~/.minisign/notesankify.pub
       minisign -Sm /tmp/notesankify-key-test.txt -s /Volumes/BACKUP/notesankify-backup.key -x /tmp/notesankify-key-test.backup.minisig
       minisign -Vm /tmp/notesankify-key-test.txt -p ~/.minisign/notesankify-backup.pub -x /tmp/notesankify-key-test.backup.minisig

   Each `-V` prints "Signature and comment signature verified".

5. Print the two public keys. They are public and safe to share:

       tail -1 ~/.minisign/notesankify.pub
       tail -1 ~/.minisign/notesankify-backup.pub

   Each is one line starting with `RW`.

## Where the public keys go

In `pkg/updater/pubkey.go`:

    PublicKey       = "<line from notesankify.pub>"
    BackupPublicKey = "<line from notesankify-backup.pub>"

committed on its own as `feat(updater): compile in the release signing
public keys`. `go test ./pkg/updater/` then checks that both parse and
differ.

## Signing with the backup key, if it is ever needed

    minisign -Sm <payload> -s /Volumes/BACKUP/notesankify-backup.key

The signature file name is the same as with the main key, so the release
assets and `version.json` do not change. Then make a new pair, compile it
in as the new main and backup keys, and ship that version signed with the
backup key.

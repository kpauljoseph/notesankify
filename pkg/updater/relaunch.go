package updater

import "errors"

// ErrRelaunch means the update was installed but the new build could not
// be started. The user starts NotesAnkify again by hand; nothing is lost.
var ErrRelaunch = errors.New("update installed but NotesAnkify could not restart itself; please start it again")

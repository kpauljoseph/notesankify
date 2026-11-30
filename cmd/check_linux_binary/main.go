// Command check_linux_binary refuses a Linux build of NotesAnkify that would
// crash on start (issue 28). It runs on any system, including macOS, because
// it only reads the file.
//
//	go run ./cmd/check_linux_binary <path to notesankify-gui>
package main

import (
	"fmt"
	"os"

	"github.com/kpauljoseph/notesankify/internal/elfcheck"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: check_linux_binary <executable>...")
		os.Exit(2)
	}

	failed := false
	for _, path := range os.Args[1:] {
		collisions, err := elfcheck.Check(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			failed = true
			continue
		}
		if len(collisions) == 0 {
			fmt.Printf("%s: ok\n", path)
			continue
		}
		failed = true
		fmt.Fprintf(os.Stderr, "%s: shared-library data objects share one address; this build will crash on start.\n", path)
		for _, c := range collisions {
			fmt.Fprintf(os.Stderr, "  %s\n", c)
		}
		fmt.Fprintln(os.Stderr, "Rebuild with an up-to-date fyne-cross image (fyne-cross linux -pull).")
	}
	if failed {
		os.Exit(1)
	}
}

// Package elfcheck inspects a Linux executable for a linker fault that makes
// it crash before main runs.
//
// When a program uses a data object from a shared library (stderr, environ),
// the linker reserves room for it in the executable and exports a definition
// there. Old linkers bundled with zig (0.13 and earlier, used by fyne-cross
// images until mid 2025) placed every such object from glibc at one single
// address. glibc then reads environ from the same eight bytes as stderr, and
// the first getenv call during library start-up dereferences a FILE pointer as
// the environment table and the process dies with a segmentation fault. The
// NotesAnkify Linux packages up to v1.0.0 were built that way (issue 28).
//
// Real aliases (environ, __environ and _environ) share one address and one
// size. A group of symbols at one address with different sizes cannot be a
// set of aliases, so that is what this package reports.
package elfcheck

import (
	"debug/elf"
	"fmt"
	"sort"
	"strings"
)

// Collision is a set of dynamic data symbols defined at the same address in
// the executable that cannot all be aliases of one object.
type Collision struct {
	Address uint64
	Symbols []string
}

func (c Collision) String() string {
	return fmt.Sprintf("0x%x: %s", c.Address, strings.Join(c.Symbols, ", "))
}

// maxAliases is the largest number of names glibc gives one data object
// (environ, __environ, _environ).
const maxAliases = 3

// Check opens the executable at path and returns the symbol collisions found.
// An empty result means the executable does not have the fault.
func Check(path string) ([]Collision, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	syms, err := f.DynamicSymbols()
	if err != nil {
		if err == elf.ErrNoSymbols {
			return nil, nil
		}
		return nil, fmt.Errorf("read dynamic symbols of %s: %w", path, err)
	}

	type group struct {
		names []string
		sizes map[uint64]bool
	}
	byAddr := map[uint64]*group{}
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) != elf.STT_OBJECT || s.Section == elf.SHN_UNDEF || s.Value == 0 {
			continue
		}
		// Only objects that come from a shared library carry a version
		// (stderr@GLIBC_2.2.5); the program's own exports do not.
		if s.Library == "" && s.Version == "" {
			continue
		}
		g := byAddr[s.Value]
		if g == nil {
			g = &group{sizes: map[uint64]bool{}}
			byAddr[s.Value] = g
		}
		g.names = append(g.names, s.Name)
		g.sizes[s.Size] = true
	}

	var out []Collision
	for addr, g := range byAddr {
		if len(g.names) < 2 {
			continue
		}
		if len(g.sizes) > 1 || len(g.names) > maxAliases {
			names := append([]string(nil), g.names...)
			sort.Strings(names)
			out = append(out, Collision{Address: addr, Symbols: names})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out, nil
}

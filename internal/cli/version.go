package cli

import (
	"fmt"
	"io"
	"runtime/debug"
)

// VersionCmd prints the version.
type VersionCmd struct{}

// run prints the git tag that the program was built from. Go puts it there.
func (*VersionCmd) run(out io.Writer) int {
	version := "(unknown)"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		version = info.Main.Version
	}
	fmt.Fprintln(out, "valkey-vm", version)
	return exitOK
}

package cli

import (
	"fmt"
	"io"
)

// version is raised by hand for each release.
const version = "v0.1.0"

// VersionCmd prints the version.
type VersionCmd struct{}

func runVersion(out io.Writer) int {
	fmt.Fprintln(out, "valkey-vm", version)
	return exitOK
}

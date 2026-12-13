package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/DInnovatives/valkey-vm-operator/internal/spec"
)

// CheckCmd checks a cluster file. It needs no network.
type CheckCmd struct {
	File string `arg:"-f,--file,required" placeholder:"FILE" help:"the cluster file"`
}

func (c *CheckCmd) run(out, errOut io.Writer) int {
	text, err := os.ReadFile(c.File)
	if err != nil {
		fmt.Fprintln(errOut, "valkey-vm:", err)
		return exitUsage
	}
	if _, err := spec.Load(text); err != nil {
		fmt.Fprintf(out, "%s: not a valid cluster file\n  %s\n", c.File, strings.ReplaceAll(err.Error(), "\n", "\n  "))
		return exitUsage
	}
	fmt.Fprintf(out, "%s: ok\n", c.File)
	return exitOK
}

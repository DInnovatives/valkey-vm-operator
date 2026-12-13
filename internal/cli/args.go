// Package cli holds the commands a person types, what they print and their
// exit codes.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/alexflint/go-arg"
)

// Exit codes.
const (
	exitOK         = 0
	exitUnexpected = 1
	exitUsage      = 2
)

// Args is the command line.
type Args struct {
	Version *VersionCmd `arg:"subcommand:version" help:"print the version"`
}

// Run runs one command and returns the exit code.
func Run(argv []string, out, errOut io.Writer) int {
	var args Args
	p, err := arg.NewParser(arg.Config{Program: "valkey-vm"}, &args)
	if err != nil {
		fmt.Fprintln(errOut, "valkey-vm:", err)
		return exitUnexpected
	}
	err = p.Parse(argv)
	switch {
	case errors.Is(err, arg.ErrHelp):
		if err := p.WriteHelpForSubcommand(out, p.SubcommandNames()...); err != nil {
			fmt.Fprintln(errOut, "valkey-vm:", err)
			return exitUnexpected
		}
		return exitOK
	case err != nil:
		p.WriteUsage(errOut)
		fmt.Fprintln(errOut, "valkey-vm:", err)
		return exitUsage
	}
	switch {
	case args.Version != nil:
		return runVersion(out)
	default:
		p.WriteHelp(errOut)
		return exitUsage
	}
}

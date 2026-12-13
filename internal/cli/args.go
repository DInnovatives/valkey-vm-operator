// Package cli holds the commands a person types, what they print and their
// exit codes.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/alexflint/go-arg"
)

const (
	exitOK         = 0
	exitUnexpected = 1
	exitUsage      = 2 // a bad command line or a bad cluster file
)

// Args is the command line.
type Args struct {
	Check   *CheckCmd   `arg:"subcommand:check" help:"check a cluster file"`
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
		p.WriteHelp(out)
		return exitOK
	case err != nil:
		p.WriteUsage(errOut)
		fmt.Fprintln(errOut, "valkey-vm:", err)
		return exitUsage
	}
	switch {
	case args.Check != nil:
		return args.Check.run(out, errOut)
	case args.Version != nil:
		return args.Version.run(out)
	default:
		p.WriteHelp(errOut)
		return exitUsage
	}
}

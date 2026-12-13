// Command valkey-vm runs Valkey clusters on plain cloud machines.
package main

import (
	"os"

	"github.com/DInnovatives/valkey-vm-operator/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}

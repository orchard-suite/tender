// Command tender is the suite's device agent.
package main

import (
	"os"

	"github.com/orchard-suite/tender/internal/cli"
)

func main() {
	if cli.IsPolicy(os.Args[0]) {
		os.Exit(cli.Policy(os.Stdout, os.Stderr))
	}
	os.Exit(cli.Main(os.Args[1:]))
}

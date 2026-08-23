// Command aicmd turns natural language into a shell command and injects it
// into the terminal input buffer for review. Everything lives in internal/;
// this file exists so `go build .` and `go install …/aicmd@latest` keep
// working, and so -ldflags -X main.version has a target.
package main

import (
	"fmt"
	"os"

	"github.com/zazencodes/aicmd/internal/cli"
)

// version is set via -ldflags "-X main.version=<tag>" at release time.
var version = "dev"

func main() {
	if err := cli.Run(version, os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "aicmd:", err)
		os.Exit(1)
	}
}

// Package debug is the shared AICMD_DEBUG logger. It lives apart from cli so
// that terminal can log too without importing cli, which would be a cycle.
package debug

import (
	"fmt"
	"os"
)

// Logf is a no-op unless AICMD_DEBUG is set: "1"/"true" logs to stderr,
// any other value is treated as a log file path (used by the detached
// injector child, whose stderr goes nowhere).
var Logf = func(string, ...any) {}

// Setup installs the logger described by AICMD_DEBUG.
func Setup() {
	switch d := os.Getenv("AICMD_DEBUG"); d {
	case "":
	case "1", "true":
		Logf = func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "aicmd debug: "+format+"\n", args...)
		}
	default:
		Logf = func(format string, args ...any) {
			f, err := os.OpenFile(d, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				return
			}
			defer f.Close()
			fmt.Fprintf(f, "aicmd debug: "+format+"\n", args...)
		}
	}
}

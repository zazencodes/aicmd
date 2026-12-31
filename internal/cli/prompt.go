package cli

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// buildPrompt wraps the user's request with a strict output contract and
// environment context so the model answers with exactly one shell command.
func buildPrompt(request string) string {
	shell := os.Getenv("SHELL")
	cwd, _ := os.Getwd()

	var b strings.Builder
	fmt.Fprintf(&b, "You convert natural language into a single shell command.\n\n")
	fmt.Fprintf(&b, "Environment:\n- OS: %s\n- arch: %s\n- shell: %s\n- cwd: %s\n\n",
		runtime.GOOS, runtime.GOARCH, shell, cwd)
	fmt.Fprintf(&b, "Rules:\n")
	fmt.Fprintf(&b, "- Output ONE single-line shell command and nothing else.\n")
	fmt.Fprintf(&b, "- No markdown, no backticks, no explanation, no leading `$` prompt.\n")
	fmt.Fprintf(&b, "- The command must run as-is in the environment above.\n")
	if runtime.GOOS == "darwin" {
		fmt.Fprintf(&b, "- macOS ships BSD tools, not GNU: never use du -b, find -printf, --max-depth or other GNU-only flags.\n")
		fmt.Fprintf(&b, "- Largest files: find DIR -type f -exec du -h {} + | sort -rh | head -n N\n")
		fmt.Fprintf(&b, "- Folder sizes: du -h -d 1 DIR | sort -rh\n")
	}
	fmt.Fprintf(&b, "\n")
	fmt.Fprintf(&b, "Request: %s\n", request)
	return b.String()
}

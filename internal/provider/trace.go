package provider

import (
	"fmt"
	"io"
	"strings"
	"sync"
)

// Trace is the verbose sink a Provider streams its log through. A nil *Trace
// means quiet; all methods are no-ops on it.
type Trace struct {
	w  io.Writer
	mu sync.Mutex
}

// NewTrace returns a Trace writing to w, or nil when w is nil (quiet).
func NewTrace(w io.Writer) *Trace {
	if w == nil {
		return nil
	}
	return &Trace{w: w}
}

// Enabled reports whether verbose output is on; safe on a nil Trace.
func (t *Trace) Enabled() bool { return t != nil }

// Log writes one line of provider/model output.
func (t *Trace) Log(line string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintln(t.w, line)
}

// Section writes a visually distinct header followed by a blank line.
func (t *Trace) Section(name string) {
	if t == nil {
		return
	}
	const width = 64
	label := "── " + strings.ToUpper(name) + " "
	t.Log(label + strings.Repeat("─", max(0, width-len([]rune(label)))))
	t.Log("")
}

// tracePrompt makes stdin-only prompts visible before a provider's event
// stream. Codex echoes its own prompt, while agy and claude do not.
func tracePrompt(t *Trace, prompt string) {
	if !t.Enabled() {
		return
	}
	t.Section("user")
	for _, line := range strings.Split(strings.TrimRight(prompt, "\n"), "\n") {
		t.Log(line)
	}
	t.Log("")
}

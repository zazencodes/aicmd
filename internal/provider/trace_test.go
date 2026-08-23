package provider

import (
	"strings"
	"testing"
)

func TestTrace(t *testing.T) {
	// nil trace is quiet and safe to call.
	var nilTrace *Trace
	nilTrace.Log("x")
	if nilTrace.Enabled() {
		t.Error("nil trace should not be enabled")
	}
	if NewTrace(nil) != nil {
		t.Error("NewTrace(nil) should return nil")
	}

	var b strings.Builder
	tr := NewTrace(&b)
	tr.Log("line one")
	tr.Log("line two")
	tr.Section("user")
	if got, want := b.String(), "line one\nline two\n── USER "+strings.Repeat("─", 56)+"\n\n"; got != want {
		t.Errorf("trace output = %q, want %q", got, want)
	}
}

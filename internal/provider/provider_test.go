package provider

import (
	"testing"
)

func TestParseModelSpec(t *testing.T) {
	spec, err := ParseModelSpec(DefaultModelSpec)
	if err != nil {
		t.Fatalf("default spec %q should parse: %v", DefaultModelSpec, err)
	}
	if spec.Provider != "openai-api" || spec.Model != "gpt-5.6-luna" || spec.Effort != "none" {
		t.Errorf("unexpected parse: %+v", spec)
	}

	bad := []string{
		"",
		"codex",
		"codex/gpt-5.6-terra",
		"codex/gpt-5.6-terra/low/extra",
		"codex//low",
		"/gpt-5.6-terra/low",
		"codex/gpt-5.6-terra/",
		"nope/gpt-5.6-terra/low",   // unknown provider
		"codex/gpt-5.6-terra/slow", // unknown effort level
	}
	for _, s := range bad {
		if _, err := ParseModelSpec(s); err == nil {
			t.Errorf("ParseModelSpec(%q) should fail", s)
		}
	}
}

func TestParseModelSpecPerProviderEffort(t *testing.T) {
	good := []string{
		"agy/gemini-3.7-flash/low",
		"agy/gemini-3.7-flash/high",
		"claude/haiku/low",
		"claude/haiku/max",
		"openai-api/gpt-5.6/none",
		"openai-api/gpt-5.6/max",
		"openai-api/gpt-5.6-terra/low",
		"openai-api/gpt-5.6-luna/medium",
		"gemini-api/gemini-3.7-flash/low",
		"claude-api/claude-sonnet-4-6/xhigh",
		"ollama/qwen3-coder:30b/none",
		"ollama/qwen3-coder:30b/high",
		"llama/local/none",
	}
	for _, s := range good {
		if _, err := ParseModelSpec(s); err != nil {
			t.Errorf("ParseModelSpec(%q) should parse: %v", s, err)
		}
	}

	// Effort levels are provider-specific: agy and Claude have no "none",
	// and Gemini tops out at "high".
	bad := []string{
		"agy/gemini-3.7-flash/none",
		"agy/gemini-3.7-flash/xhigh",
		"claude/haiku/none",
		"openai-api/gpt-5.6/minimal",
		"gemini-api/gemini-3.7-flash/none",
		"gemini-api/gemini-3.7-flash/minimal",
		"gemini-api/gemini-3.7-flash/xhigh",
		"claude-api/claude-sonnet-4-6/none",
		"ollama/qwen3-coder:30b/xhigh",
		"llama/local/low",
	}
	for _, s := range bad {
		if _, err := ParseModelSpec(s); err == nil {
			t.Errorf("ParseModelSpec(%q) should fail", s)
		}
	}
}

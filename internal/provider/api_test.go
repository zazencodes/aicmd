package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// Tests opt in with fake keys only after redirecting the provider to a
	// loopback httptest server. Never let ambient credentials authorize a
	// billable request if a test forgets that setup.
	for _, key := range []string{"OPENAI_API_KEY", "GEMINI_API_KEY", "ANTHROPIC_API_KEY", "OLLAMA_API_KEY", "LLAMA_API_KEY"} {
		_ = os.Unsetenv(key)
	}
	os.Exit(m.Run())
}

func TestAPIProviders(t *testing.T) {
	tests := []struct {
		name       string
		info       ProviderInfo
		keyEnv     string
		spec       ModelSpec
		wantEffort string
		wantClaude bool
	}{
		{"openai", openAIAPIInfo, "OPENAI_API_KEY", ModelSpec{"openai-api", "gpt-5.6", "low"}, "low", false},
		{"gemini", geminiAPIInfo, "GEMINI_API_KEY", ModelSpec{"gemini-api", "gemini-3.7-flash", "medium"}, "medium", false},
		{"claude", claudeAPIInfo, "ANTHROPIC_API_KEY", ModelSpec{"claude-api", "claude-sonnet-4-6", "high"}, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const key = "test-secret-key"
			t.Setenv(tc.keyEnv, key)
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wantPath := "/chat/completions"
				if tc.name == "openai" {
					wantPath = "/responses"
				} else if tc.name == "claude" {
					wantPath = "/messages"
				}
				if r.URL.Path != wantPath {
					t.Errorf("path = %q, want %s", r.URL.Path, wantPath)
				}
				if tc.name == "claude" {
					if got := r.Header.Get("x-api-key"); got != key {
						t.Errorf("x-api-key = %q", got)
					}
				} else if got := r.Header.Get("Authorization"); got != "Bearer "+key {
					t.Errorf("Authorization = %q", got)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if tc.name == "openai" {
					io.WriteString(w, "event: response.reasoning_summary_text.delta\ndata: {\"type\":\"response.reasoning_summary_text.delta\",\"item_id\":\"r1\",\"output_index\":0,\"summary_index\":0,\"delta\":\"inspect files\",\"sequence_number\":1}\n\n")
					io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"m1\",\"output_index\":0,\"content_index\":0,\"delta\":\"ls \",\"sequence_number\":2}\n\n")
					io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"item_id\":\"m1\",\"output_index\":0,\"content_index\":0,\"delta\":\"-la\",\"sequence_number\":3}\n\n")
				} else if tc.name == "gemini" {
					io.WriteString(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"test\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"<thought>inspect files</thought>ls \"},\"finish_reason\":\"\"}]}\n\n")
					io.WriteString(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"test\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"-la\"},\"finish_reason\":\"stop\"}]}\n\n")
					io.WriteString(w, "data: [DONE]\n\n")
				} else {
					io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"inspect files\"}}\n\n")
					io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"ls \"}}\n\n")
					io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"-la\"}}\n\n")
				}
				if tc.name == "openai" {
					io.WriteString(w, "data: [DONE]\n\n")
				}
			}))
			defer server.Close()

			p := tc.info.New(Options{}).(*apiProvider)
			p.baseURL = server.URL + "/"
			var trace strings.Builder
			got, err := p.Command(t.Context(), "make a listing", tc.spec, NewTrace(&trace))
			if err != nil {
				t.Fatal(err)
			}
			if got != "ls -la" {
				t.Errorf("command = %q", got)
			}
			maxTokens := body["max_completion_tokens"]
			if tc.name == "openai" {
				maxTokens = body["max_output_tokens"]
			} else if tc.name == "claude" {
				maxTokens = body["max_tokens"]
			}
			if body["model"] != tc.spec.Model || maxTokens != float64(apiMaxCompletionTokens) {
				t.Errorf("request body = %#v", body)
			}
			if tc.name == "openai" {
				if body["input"] != "make a listing" {
					t.Errorf("input = %#v", body["input"])
				}
				reasoning, _ := body["reasoning"].(map[string]any)
				if reasoning["effort"] != tc.wantEffort || reasoning["summary"] != "auto" {
					t.Errorf("reasoning = %#v", reasoning)
				}
			} else {
				messages, _ := body["messages"].([]any)
				if len(messages) != 1 || messages[0].(map[string]any)["content"] != "make a listing" {
					t.Errorf("messages = %#v", messages)
				}
			}
			if tc.name == "gemini" {
				extra, _ := body["extra_body"].(map[string]any)
				google, _ := extra["google"].(map[string]any)
				thinking, _ := google["thinking_config"].(map[string]any)
				if thinking["thinking_level"] != tc.wantEffort || thinking["include_thoughts"] != true {
					t.Errorf("thinking_config = %#v", thinking)
				}
			}
			if tc.name != "openai" && tc.name != "gemini" && tc.wantEffort != "" && body["reasoning_effort"] != tc.wantEffort {
				t.Errorf("reasoning_effort = %#v, want %q", body["reasoning_effort"], tc.wantEffort)
			}
			if tc.wantEffort == "" || tc.name == "gemini" {
				if _, ok := body["reasoning_effort"]; ok {
					t.Errorf("unexpected reasoning_effort in request: %#v", body)
				}
			}
			if tc.wantClaude {
				out, _ := body["output_config"].(map[string]any)
				if out["effort"] != tc.spec.Effort {
					t.Errorf("output_config = %#v", out)
				}
				thinking, _ := body["thinking"].(map[string]any)
				if thinking["type"] != "adaptive" || thinking["display"] != "summarized" {
					t.Errorf("thinking = %#v", thinking)
				}
			}
			wants := []string{"make a listing", "── ASSISTANT ", "ls -la"}
			if tc.name == "openai" || tc.name == "gemini" || tc.name == "claude" {
				wants = append(wants, "── REASONING ", "inspect files")
			}
			for _, want := range wants {
				if !strings.Contains(trace.String(), want) {
					t.Errorf("trace missing %q: %s", want, trace.String())
				}
			}
		})
	}
}

func TestAPIThinkingHelpers(t *testing.T) {
	thoughts, answer := splitGeminiThoughts("<thought>inspect\nfiles</thought>ls -la")
	if thoughts != "inspect\nfiles" || answer != "ls -la" {
		t.Fatalf("splitGeminiThoughts = %q, %q", thoughts, answer)
	}
	for _, tc := range []struct {
		effort string
		want   int
	}{{"low", 1024}, {"medium", 2048}, {"high", 3072}, {"max", 3584}} {
		if got := anthropicThinkingBudget(tc.effort); got != tc.want {
			t.Errorf("anthropicThinkingBudget(%q) = %d, want %d", tc.effort, got, tc.want)
		}
	}
}

func TestAPIProviderErrors(t *testing.T) {
	p := openAIAPIInfo.New(Options{}).(*apiProvider)
	t.Setenv("OPENAI_API_KEY", "")
	if _, err := p.Command(t.Context(), "p", ModelSpec{}, nil); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("missing key error = %v", err)
	}

	const key = "must-not-leak"
	t.Setenv("OPENAI_API_KEY", key)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, `{"error":{"message":"bad key %s","type":"authentication_error"}}`, key)
	}))
	defer server.Close()
	p.baseURL = server.URL + "/"
	_, err := p.Command(t.Context(), "p", ModelSpec{Model: "m", Effort: "low"}, nil)
	if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), openAIAPIInfo.AuthHint) {
		t.Fatalf("auth error = %v", err)
	}
}

func TestLocalAPIProviders(t *testing.T) {
	tests := []struct {
		name       string
		info       ProviderInfo
		keyEnv     string
		spec       ModelSpec
		wantEffort string
	}{
		{"ollama", ollamaInfo, "OLLAMA_API_KEY", ModelSpec{"ollama", "qwen3-coder:30b", "medium"}, "medium"},
		{"llama", llamaInfo, "LLAMA_API_KEY", ModelSpec{"llama", "local", "none"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("path = %q", r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer aicmd-local" {
					t.Errorf("Authorization = %q", got)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"test\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ls -la\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			}))
			defer server.Close()

			opts := Options{}
			if tc.name == "ollama" {
				opts.OllamaLocalURL = server.URL + "/v1/"
			} else {
				opts.LlamaLocalURL = server.URL + "/v1/"
			}
			p := tc.info.New(opts).(*apiProvider)
			got, err := p.Command(t.Context(), "list files", tc.spec, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got != "ls -la" || body["model"] != tc.spec.Model {
				t.Errorf("command = %q, body = %#v", got, body)
			}
			if body["max_tokens"] != float64(apiMaxCompletionTokens) {
				t.Errorf("max_tokens = %#v", body["max_tokens"])
			}
			if _, ok := body["max_completion_tokens"]; ok {
				t.Errorf("unexpected max_completion_tokens: %#v", body)
			}
			if effort, ok := body["reasoning_effort"]; ok != (tc.wantEffort != "") || (ok && effort != tc.wantEffort) {
				t.Errorf("reasoning_effort = %#v, want %q", effort, tc.wantEffort)
			}

			t.Setenv(tc.keyEnv, "provider-secret")
			p.baseURL = server.URL + "/v1/"
			server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer provider-secret" {
					t.Errorf("Authorization = %q", got)
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"pwd\"}}]}\n\ndata: [DONE]\n\n")
			})
			if _, err := p.Command(t.Context(), "where", tc.spec, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAPIProviderCancellation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "key")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer server.Close()
	p := openAIAPIInfo.New(Options{}).(*apiProvider)
	p.baseURL = server.URL + "/"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := p.Command(ctx, "p", ModelSpec{Model: "m", Effort: "low"}, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
}

// useTempConfig points XDG_CONFIG_HOME at a fresh directory.

package llm

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProviderResponseFormats(t *testing.T) {
	tests := []struct {
		provider string
		response string
	}{
		{"deepseek", `{"choices":[{"message":{"content":"deepseek text"}}]}`},
		{"openai", `{"choices":[{"message":{"content":"openai text"}}]}`},
		{"openrouter", `{"choices":[{"message":{"content":"openrouter text"}}]}`},
		{"custom", `{"choices":[{"message":{"content":"openai compatible"}}]}`},
		{"anthropic", `{"content":[{"type":"text","text":"anthropic text"}]}`},
		{"gemini", `{"candidates":[{"content":{"parts":[{"text":"gemini text"}]}}]}`},
	}
	for _, test := range tests {
		t.Run(test.provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, test.response)
			}))
			defer server.Close()
			text, err := (Client{Provider: test.provider, APIKey: "test", Model: "model", BaseURL: server.URL}).Complete("prompt")
			if err != nil {
				t.Fatal(err)
			}
			if text == "" {
				t.Fatal("expected response text")
			}
		})
	}
}

func TestCustomEndpointPaths(t *testing.T) {
	for _, tc := range []struct{ input, path, query string }{
		{"", "/v1/chat/completions", ""},
		{"/", "/v1/chat/completions", ""},
		{"/v1", "/v1/chat/completions", ""},
		{"/v1/", "/v1/chat/completions", ""},
		{"/v1?test=1", "/v1/chat/completions", "test=1"},
		{"/v1/chat/completions", "/v1/chat/completions", ""},
		{"/chat/completions", "/chat/completions", ""},
		{"/proxy/v1/", "/proxy/v1/chat/completions", ""},
		{"/custom-endpoint?test=1", "/custom-endpoint", "test=1"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path || r.URL.RawQuery != tc.query || r.Method != http.MethodPost {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					http.Error(w, "wrong endpoint", http.StatusNotFound)
					return
				}
				if r.Header.Get("Authorization") != "" {
					t.Error("local server should allow no API key")
				}
				fmt.Fprint(w, `{"choices":[{"message":{"content":"OK"}}]}`)
			}))
			defer server.Close()
			result, err := (Client{Provider: "custom", Model: "local-model", BaseURL: " " + server.URL + tc.input + " "}).Complete("test")
			if err != nil || result != "OK" {
				t.Fatalf("result=%q error=%v", result, err)
			}
		})
	}
}

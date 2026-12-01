package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"st-card-writer/internal/model"
	"st-card-writer/internal/store"
	"testing"
)

func TestProviderSettingsAndConnection(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer custom-secret" {
			t.Error("wrong provider key")
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "draft-model" {
			t.Error("connection test ignored draft model")
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer provider.Close()
	handler := NewServer(db).Routes()
	call := func(method, path string, settings model.AppSettings) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(settings)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(raw)))
		return w
	}
	initial := model.AppSettings{LLMProvider: "deepseek", LLMAPIKey: "ds-secret", LLMModel: "ds-model"}
	if err := db.SaveSettings(initial); err != nil {
		t.Fatal(err)
	}
	switched := model.AppSettings{LLMProvider: "custom", LLMAPIKey: "custom-secret", LLMModel: "saved-model", LLMBaseURL: provider.URL,
		LLMProfiles: map[string]model.LLMProfile{"deepseek": {APIKey: "****", Model: "ds-model"}}}
	w := call("PUT", "/api/settings", switched)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if bytes.Contains(w.Body.Bytes(), []byte("secret")) {
		t.Fatal("response leaked API key")
	}
	saved, _ := db.GetSettings()
	if saved.LLMProfiles["deepseek"].APIKey != "ds-secret" {
		t.Fatal("lost previous provider key")
	}
	switched.LLMAPIKey = "****"
	switched.LLMModel = "draft-model"
	w = call("POST", "/api/llm/test", switched)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	after, _ := db.GetSettings()
	if after.LLMModel != "saved-model" {
		t.Fatal("test saved draft settings")
	}
	switched.LLMProvider = "openai"
	switched.LLMAPIKey = ""
	w = call("POST", "/api/llm/test", switched)
	if w.Code != 502 {
		t.Fatal("empty key reused another provider key")
	}
	switched.LLMProvider = "deepseek"
	switched.LLMAPIKey = "****"
	switched.LLMModel = "ds-model"
	w = call("PUT", "/api/settings", switched)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	after, _ = db.GetSettings()
	if after.LLMAPIKey != "ds-secret" {
		t.Fatal("switch back used wrong provider key")
	}
}

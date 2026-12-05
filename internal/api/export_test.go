package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"st-card-writer/internal/model"
	"st-card-writer/internal/store"
	"st-card-writer/internal/zhconvert"
)

func TestExportEmbedsCharacterBookAndPreservesExtensions(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project := model.NewProject("Ada")
	project.Card.Data.Extensions = map[string]any{"vendor": "kept"}
	project.Lorebook.Entries = []model.LorebookEntry{{ID: 1, Keys: []string{"Ada"}, Content: "Ada lore.", Enabled: true}}
	if err := db.SaveProject(project); err != nil {
		t.Fatal(err)
	}

	server := NewServer(db)
	req := httptest.NewRequest(http.MethodPost, "/api/projects/"+project.ID+"/export", nil)
	res := httptest.NewRecorder()
	server.Routes().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", res.Code, res.Body.String())
	}

	var card model.Card
	if err := json.Unmarshal(res.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if card.Data.CharacterBook == nil || len(card.Data.CharacterBook.Entries) != 1 {
		t.Fatal("expected embedded character_book entry")
	}
	if card.Data.Extensions["vendor"] != "kept" {
		t.Fatalf("expected extension preservation, got %#v", card.Data.Extensions)
	}
}

func TestExportOmitsEmptyCharacterBook(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project := model.NewProject("Empty lore")
	project.Card.Data.CharacterBook = &model.CharacterBook{Name: "stale embedded book"}
	if err := db.SaveProject(project); err != nil {
		t.Fatal(err)
	}

	server := NewServer(db)
	req := httptest.NewRequest(http.MethodPost, "/api/projects/"+project.ID+"/export", nil)
	res := httptest.NewRecorder()
	server.Routes().ServeHTTP(res, req)

	var card model.Card
	if err := json.Unmarshal(res.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if card.Data.CharacterBook != nil {
		t.Fatal("expected empty character_book to be omitted")
	}
}

func TestExportRejectsInvalidMVU(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, content := range []string{`{"trust":`, `[]`, `null`, `1e400`} {
		project := model.NewProject("Invalid state")
		project.Lorebook.Entries = []model.LorebookEntry{{ID: 8, Comment: "[initvar]", Content: content, Extensions: map[string]any{"st_card_writer": map[string]any{"kind": "mvu_initial_variables"}}}}
		if err := db.SaveProject(project); err != nil {
			t.Fatal(err)
		}
		res := httptest.NewRecorder()
		NewServer(db).Routes().ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/api/projects/"+project.ID+"/export", nil))
		if res.Code != http.StatusBadRequest {
			t.Fatalf("invalid %q exported: %d", content, res.Code)
		}
	}
}

func TestExportPreservesExternalMVUYAMLAfterChineseConversion(t *testing.T) {
	raw, err := os.ReadFile("../../test/fixtures/external-mvu-initvar.yaml")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, convert := range []bool{false, true} {
		project := model.NewProject("External MVU")
		project.Card.Data.Extensions = map[string]any{"external_runtime": "preserve"}
		project.Lorebook.Entries = []model.LorebookEntry{{ID: 231, Comment: "[initvar] 初始", Enabled: false, Content: string(raw)}}
		if convert {
			if err := zhconvert.ConvertProject(&project, "s2t"); err != nil {
				t.Fatal(err)
			}
			if project.Lorebook.Entries[0].Content != string(raw) {
				t.Fatal("MVU state keys must stay compatible with external scripts")
			}
		}
		if err := db.SaveProject(project); err != nil {
			t.Fatal(err)
		}
		res := httptest.NewRecorder()
		NewServer(db).Routes().ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/api/projects/"+project.ID+"/export", nil))
		if res.Code != http.StatusOK {
			t.Fatalf("external YAML rejected: %s", res.Body.String())
		}
		var card model.Card
		if err := json.Unmarshal(res.Body.Bytes(), &card); err != nil {
			t.Fatal(err)
		}
		entry := card.Data.CharacterBook.Entries[0]
		if entry.Content != project.Lorebook.Entries[0].Content || entry.Enabled || entry.ID != 231 {
			t.Fatal("external YAML was rewritten")
		}
		if card.Data.Extensions["external_runtime"] != "preserve" {
			t.Fatal("external runtime changed")
		}
	}
}

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"st-card-writer/internal/model"
)

func TestDeleteProjectAfterListDoesNotLock(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project := model.NewProject("Disposable")
	if err := db.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ListProjects(); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteProject(project.ID); err != nil {
		t.Fatal(err)
	}
	_, err = db.GetProject(project.ID)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected deleted project to be gone, got %v", err)
	}
}

func TestProjectCardModePersistenceAndLegacyDefaults(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	project := model.NewProject("Storyteller")
	if project.Settings.CardType != "character" || project.Settings.StorytellerUserRole != "auto" {
		t.Fatal("wrong new project defaults")
	}
	project.Settings.CardType = "storyteller"
	for _, role := range []string{"auto", "participant", "director"} {
		project.Settings.StorytellerUserRole = role
		if err := db.SaveProject(project); err != nil {
			t.Fatal(err)
		}
		loaded, err := db.GetProject(project.ID)
		if err != nil {
			t.Fatal(err)
		}
		listed, err := db.ListProjects()
		if err != nil {
			t.Fatal(err)
		}
		if loaded.Settings.CardType != "storyteller" || loaded.Settings.StorytellerUserRole != role || len(listed) != 1 || !reflect.DeepEqual(listed[0].Settings, loaded.Settings) {
			t.Fatal("settings did not round trip")
		}
	}
	raw, err := json.Marshal(project)
	if err != nil {
		t.Fatal(err)
	}
	var legacy map[string]any
	if err := json.Unmarshal(raw, &legacy); err != nil {
		t.Fatal(err)
	}
	settings := legacy["settings"].(map[string]any)
	delete(settings, "cardType")
	delete(settings, "storytellerUserRole")
	raw, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec(`UPDATE projects SET payload = ? WHERE id = ?`, string(raw), project.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err := db.GetProject(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.CardType != "character" || loaded.Settings.StorytellerUserRole != "auto" {
		t.Fatal("legacy defaults not applied")
	}
}

func TestMVUReferenceRemindersPersist(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	project := model.NewProject("MVU reminders")
	project.Settings.MVUReferenceNotices = []map[string]any{{"location": "card.description", "before": "old reference", "after": "new reference", "selected": false}}
	if err := db.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	loaded, err := db.GetProject(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Settings.MVUReferenceNotices, project.Settings.MVUReferenceNotices) {
		t.Fatal("MVU reminders did not round trip")
	}
}

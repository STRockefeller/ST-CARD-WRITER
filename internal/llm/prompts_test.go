package llm

import (
	"strings"
	"testing"

	"st-card-writer/internal/model"
)

func TestTranslationIgnoresCreativePreferences(t *testing.T) {
	project := model.NewProject("Faithful translation")
	project.Card.Data.Description = "A quiet farewell."
	baseline := BuildPrompt(TemplateRequest{Template: "translate", Project: project})
	project.Settings.NarrativePerson = "second"
	project.Settings.Worldview = "future"
	for _, style := range []string{"light_novel", "prose", "wuxia", "noir", "comedy", "adult_romance"} {
		project.Settings.WritingStyle = style
		translated := BuildPrompt(TemplateRequest{Template: "translate", Project: project})
		if translated != baseline {
			t.Fatalf("creative preferences changed translation prompt for %s", style)
		}
		if strings.Contains(translated, "CREATIVE PREFERENCES:") || !strings.Contains(translated, "preserving the source tone") {
			t.Fatal("translation must preserve source voice without creative preferences")
		}
		generated := BuildPrompt(TemplateRequest{Template: "generate_card", Project: project})
		if !strings.Contains(generated, "- Writing style: "+writingStyleInstruction(style)) {
			t.Fatalf("generation lost selected writing style %s", style)
		}
	}
}

func TestTranslatePromptUsesCompactContext(t *testing.T) {
	project := model.NewProject("MVU Test")
	project.Card.Data.Description = "简体描述"
	project.Card.Data.Extensions = map[string]any{"large_metadata": "should not appear"}
	project.Lorebook.Entries = []model.LorebookEntry{
		{
			ID:      7,
			Keys:    []string{"变量"},
			Content: "<% setvar('stat_data.{{user}}.变量', 1) %>\n需要翻译的自然语言。",
			Enabled: true,
			Extensions: map[string]any{
				"display_index": 99,
				"vectorized":    false,
			},
		},
	}

	prompt := BuildPrompt(TemplateRequest{
		Template: "translate",
		Locale:   "zh-TW",
		Input:    "目標語言：繁體中文",
		Project:  project,
	})

	if !strings.Contains(prompt, "需要翻译的自然语言") {
		t.Fatal("expected translatable lorebook content in prompt")
	}
	if !strings.Contains(prompt, "setvar('stat_data.{{user}}.变量', 1)") {
		t.Fatal("expected MVU code in prompt")
	}
	if strings.Contains(prompt, "large_metadata") || strings.Contains(prompt, "display_index") || strings.Contains(prompt, "vectorized") {
		t.Fatalf("expected compact prompt to omit extensions, got:\n%s", prompt)
	}
}

func TestQuickToolPromptsUseCurrentCardWithoutConversationInstructions(t *testing.T) {
	project := model.NewProject("Quick tools")
	project.Card.Data.Name = "Lin Yue"
	project.Card.Data.Description = "A reserved swordmaster protecting an old friend."
	project.Lorebook.Entries = append(project.Lorebook.Entries, model.LorebookEntry{ID: 1, Content: "The mountain sect values restraint."})

	persona := BuildQuickToolPrompt("user_persona", "en", project)
	if !strings.Contains(persona, "NAME:") || !strings.Contains(persona, "Lin Yue") {
		t.Fatalf("persona prompt is missing output format or card context: %s", persona)
	}
	if strings.Contains(persona, "Conversation so far") {
		t.Fatalf("quick tool prompt should not include conversation history")
	}
	for _, requirement := range []string{
		"concrete proper name",
		"Forbidden names include",
		"entirely in third person",
		"persona as {{user}}",
		"card character as {{char}}",
	} {
		if !strings.Contains(persona, requirement) {
			t.Fatalf("persona prompt is missing requirement %q", requirement)
		}
	}

	cover := BuildQuickToolPrompt("cover_prompt", "en", project)
	if !strings.Contains(cover, "NATURAL_LANGUAGE:") || !strings.Contains(cover, "BOORU_TAGS:") {
		t.Fatalf("cover prompt is missing stable section markers: %s", cover)
	}
	if !strings.Contains(cover, "mountain sect") {
		t.Fatalf("cover prompt should include lorebook context")
	}
}

func TestGenerateMVUPromptHasStrictSchemaAndCompleteContext(t *testing.T) {
	project := model.NewProject("MVU generator")
	project.Card.Data.Description = "A detective whose trust changes during play."
	project.Lorebook.Entries = []model.LorebookEntry{
		{ID: 1, Comment: "ordinary clue", Content: "The sealed archive contains the missing report.", Enabled: true},
		{ID: 2, Comment: "[initvar] Initial Variables (keep disabled)", Content: `{"trust": 10}`, Constant: true},
	}

	prompt := BuildPrompt(TemplateRequest{Template: "generate_mvu", Locale: "en", Project: project})
	for _, required := range []string{
		"direct MVU generation or adjustment",
		`{"mvu":{"initial_variables":{...},"update_rules":"..."}}`,
		"Never wrap it in initvar or stat_data",
		"Never emit schema descriptors",
		"property named op (never operation)",
		"never /stat_data/character/affection",
		"bare array directly inside UpdateVariable is invalid",
		"The sealed archive contains the missing report.",
		`trust`,
		"Do not output or modify ordinary lorebook entries",
	} {
		if !strings.Contains(prompt, required) {
			t.Fatalf("generate_mvu prompt is missing %q", required)
		}
	}
	if strings.Contains(prompt, "update_rules must contain the human policy plus the complete") {
		t.Fatal("generate_mvu prompt still asks the model to generate protocol boilerplate")
	}
}

func TestOptionalFeaturePromptsAreStrictlyIsolated(t *testing.T) {
	project := model.NewProject("Plain card")
	project.Card.Data.Extensions = map[string]any{
		"st_value_tracker": map[string]any{"formatVersion": float64(1)}, // disabled: no schema binding
		"tavern_helper":    map[string]any{"scripts": []any{map[string]any{"content": "MagVarUpdate secret runtime"}}},
	}
	project.Lorebook.Entries = []model.LorebookEntry{{Comment: "[initvar] Initial Variables (keep disabled)", Content: `{"trust":10}`, Enabled: false}}

	prompt := BuildPrompt(TemplateRequest{Template: "brainstorm", Locale: "en", Project: project})
	for _, forbidden := range []string{"ST VALUE TRACKER RULES", "st_value_tracker", "MVU AUTHORING RULES", "[initvar]", "MagVarUpdate secret runtime", `"trust":10`} {
		if strings.Contains(prompt, forbidden) {
			t.Fatalf("disabled feature leaked %q into prompt", forbidden)
		}
	}
}

func TestEnabledFeaturePromptsIncludeTheirContracts(t *testing.T) {
	project := model.NewProject("Tracked card")
	project.Card.Data.Extensions = map[string]any{"st_value_tracker": map[string]any{
		"formatVersion": float64(1),
		"schema":        map[string]any{"id": "default", "name": "Default tracker", "version": float64(1), "fields": []any{}},
	}}
	project.Lorebook.Entries = []model.LorebookEntry{{
		Comment: "[initvar] Initial Variables (keep disabled)", Content: `{"trust":10}`, Enabled: false,
		Extensions: map[string]any{"st_card_writer": map[string]any{"active": true}},
	}}

	prompt := BuildPrompt(TemplateRequest{Template: "brainstorm", Locale: "en", Project: project})
	for _, required := range []string{"ST VALUE TRACKER RULES", "formatVersion 1", "Field IDs are immutable", "MVU AUTHORING RULES", "[initvar]", "trust"} {
		if !strings.Contains(prompt, required) {
			t.Fatalf("enabled feature contract is missing %q", required)
		}
	}
}

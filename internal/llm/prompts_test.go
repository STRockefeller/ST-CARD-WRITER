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

func TestStorytellerPromptModes(t *testing.T) {
	for _, role := range []string{"auto", "participant", "director"} {
		for _, template := range []string{"brainstorm", "generate_card", "revise_card", "field_rewrite", "generate_lorebook", "review", "compress", "generate_mvu", "mvu"} {
			t.Run(role+"/"+template, func(t *testing.T) {
				project := model.NewProject("Inn with multiple NPCs")
				project.Settings.CardType = "storyteller"
				project.Settings.StorytellerUserRole = role
				project.Settings.NarrativePerson = "first"
				project.Card.Data.Description = "An innkeeper and a courier disagree over a sealed letter."
				prompt := BuildPrompt(TemplateRequest{Template: template, Project: project})
				for _, required := range []string{"STORYTELLER CARD MODE:", "USER PARTICIPATION: " + role, "each NPC's own name", "hosting responsibilities", "<START>", "end narrative replies naturally within the scene", "Only provide options or guidance when the user explicitly requests them", "Keep this operational rule out of the greeting prose itself"} {
					if !strings.Contains(prompt, required) {
						t.Fatalf("missing %q", required)
					}
				}
				for _, forbidden := range []string{"description should include physical details", "description 60-70%", "personality should be compact", "first_mes should be 2-3 paragraphs", "show {{char}} voice", "I/me for {{char}}", "never write {{user}} dialogue or actions", "character action or director instructions", "leave both entry points open"} {
					if strings.Contains(prompt, forbidden) {
						t.Fatalf("single-character rule leaked: %q", forbidden)
					}
				}
				if template != "mvu" && !strings.Contains(prompt, "sealed letter") {
					t.Fatal("lost card context")
				}
				switch role {
				case "participant":
					if !strings.Contains(prompt, "Do not invent or force these") {
						t.Fatal("missing participant control boundary")
					}
				case "director":
					if !strings.Contains(prompt, "portray the entire cast") {
						t.Fatal("missing director authorization")
					}
				case "auto":
					if !strings.Contains(prompt, "confirmed participation choices") || !strings.Contains(prompt, "support either form of participation implicitly") {
						t.Fatal("missing auto participation behavior")
					}
				}
				if template == "field_rewrite" && !strings.Contains(prompt, "Do not output JSON, a field name") {
					t.Fatal("lost field output contract")
				}
				if template == "generate_card" && !strings.Contains(prompt, "Do not output or modify character_book") {
					t.Fatal("lost card-only contract")
				}
				if template == "generate_mvu" && !strings.Contains(prompt, "MVU AUTHORING RULES") {
					t.Fatal("lost MVU protocol")
				}
			})
		}
	}
}

func TestCharacterRulesRemainDefault(t *testing.T) {
	project := model.NewProject("Character")
	baseline := BuildPrompt(TemplateRequest{Template: "generate_card", Project: project})
	project.Settings.CardType = ""
	project.Settings.StorytellerUserRole = "director"
	legacy := BuildPrompt(TemplateRequest{Template: "generate_card", Project: project})
	if baseline != legacy || !strings.Contains(baseline, "description should include physical details") || strings.Contains(baseline, "STORYTELLER CARD MODE") {
		t.Fatal("default character behavior changed")
	}
}

func TestOpeningRulesFollowAuthoringMode(t *testing.T) {
	for _, cardType := range []string{"character", "storyteller"} {
		project := model.NewProject("Independent openings")
		project.Settings.CardType = cardType
		for _, template := range []string{"generate_card", "revise_card", "field_rewrite", "review", "compress", "translate"} {
			t.Run(cardType+"/"+template, func(t *testing.T) {
				prompt := BuildPrompt(TemplateRequest{Template: template, Project: project})
				const heading = "OPENING WRITING RULES (first_mes and every alternate_greetings entry):"
				if template == "translate" {
					if strings.Contains(prompt, heading) {
						t.Fatal("translation must not instruct rewriting openings")
					}
					return
				}
				if strings.Count(prompt, heading) != 1 || strings.Contains(prompt, "first_mes should be 2-3 paragraphs") {
					t.Fatal("authoring needs one shared opening policy without a fixed paragraph limit")
				}
				const appearance = "Retain a complete, stable appearance description here"
				if strings.Contains(prompt, appearance) != (cardType == "character") {
					t.Fatal("persistent character appearance rule must respect card mode")
				}
			})
		}
	}
}

func TestStorytellerTranslationIsModeIndependent(t *testing.T) {
	project := model.NewProject("Inn")
	baseline := BuildPrompt(TemplateRequest{Template: "translate", Project: project})
	project.Settings.CardType = "storyteller"
	for _, role := range []string{"auto", "participant", "director"} {
		project.Settings.StorytellerUserRole = role
		project.Settings.NarrativePerson = "first"
		if prompt := BuildPrompt(TemplateRequest{Template: "translate", Project: project}); prompt != baseline {
			t.Fatal("card mode changed translation instructions")
		}
	}
}

func TestStorytellerQuickTools(t *testing.T) {
	for _, role := range []string{"auto", "participant", "director"} {
		project := model.NewProject("Inn")
		project.Settings.CardType = "storyteller"
		project.Settings.StorytellerUserRole = role
		project.Settings.NarrativePerson = "second"
		for _, tool := range []string{"user_persona", "cover_prompt"} {
			prompt := BuildQuickToolPrompt(tool, "en", project)
			if !strings.Contains(prompt, "USER PARTICIPATION: "+role) {
				t.Fatal("quick tool lost participation")
			}
			if strings.Contains(prompt, "Always provide a concrete proper name") || strings.Contains(prompt, "card character as {{char}}") {
				t.Fatal("single character persona assumptions leaked")
			}
			if tool == "user_persona" && (!strings.Contains(prompt, "NAME:") || !strings.Contains(prompt, "DESCRIPTION:")) {
				t.Fatal("lost persona format")
			}
			if tool == "user_persona" && role == "director" && !strings.Contains(prompt, "no fictional proper name is required") {
				t.Fatal("director persona forced to have name")
			}
			if tool == "cover_prompt" && !strings.Contains(prompt, "BOORU_TAGS:") {
				t.Fatal("lost cover format")
			}
		}
	}
}

func TestStorytellerKeepsExtensionProtocols(t *testing.T) {
	project := model.NewProject("Inn")
	project.Settings.CardType = "storyteller"
	project.Card.Data.Extensions["st_value_tracker"] = map[string]any{"schema": map[string]any{}}
	project.Lorebook.Entries = []model.LorebookEntry{{Comment: "[initvar]", Enabled: true, Content: `{"time":1}`}}
	prompt := BuildPrompt(TemplateRequest{Template: "generate_card", Project: project})
	for _, required := range []string{"MVU AUTHORING RULES", "ST VALUE TRACKER RULES", "Field IDs are immutable", "<JSONPatch>"} {
		if !strings.Contains(prompt, required) {
			t.Fatalf("missing %q", required)
		}
	}
}

func TestStorytellerAutoRetainsConfirmedDiscussion(t *testing.T) {
	project := model.NewProject("Inn")
	project.Settings.CardType = "storyteller"
	prompt := BuildPrompt(TemplateRequest{
		Template: "generate_card", Project: project,
		PriorMessages: []model.LLMMessage{{UserInput: "I direct the entire cast from outside the story.", Response: "Confirmed: the innkeeper and courier compete for the letter."}},
	})
	for _, required := range []string{"confirmed participation choices", "I direct the entire cast from outside the story.", "innkeeper and courier compete", "do not carry forward conflicting single-character writing advice"} {
		if !strings.Contains(prompt, required) {
			t.Fatalf("missing %q", required)
		}
	}
}

func TestStorytellerNarrativePersonsRespectParticipation(t *testing.T) {
	project := model.NewProject("Inn")
	project.Settings.CardType = "storyteller"
	project.Settings.StorytellerUserRole = "director"
	for _, person := range []string{"first", "second", "third"} {
		project.Settings.NarrativePerson = person
		prompt := BuildPrompt(TemplateRequest{Template: "generate_card", Project: project})
		if !strings.Contains(prompt, "Narrative person: "+map[string]string{"first": "first person", "second": "second person", "third": "third person"}[person]) {
			t.Fatal("lost selected person")
		}
		for _, forbidden := range []string{"I/me for {{char}}", "address {{user}} as you", "avoid omniscient claims about {{user}}"} {
			if strings.Contains(prompt, forbidden) {
				t.Fatalf("single-character person rule leaked: %s", forbidden)
			}
		}
	}
}

func TestMVUInspectionIncludesInitialAndOpeningContext(t *testing.T) {
	project := model.NewProject("Inspection")
	project.Card.Data.Description = "detective state"
	project.Card.Data.Scenario = "archive scenario"
	project.Card.Data.FirstMes = "opening trust ten"
	project.Card.Data.AlternateGreetings = []string{"alternate trust twenty"}
	project.Lorebook.Entries = []model.LorebookEntry{
		{ID: 1, Comment: "[initvar] Initial Variables (keep disabled)", Content: `{"trust":10}`, Enabled: false},
		{ID: 2, Comment: "[mvu_update] policies", Content: "trust increases after evidence"},
		{ID: 3, Comment: "custom state", Content: `{"metadata_only":true}`, Extensions: map[string]any{"st_card_writer": map[string]any{"kind": "mvu_initial_variables"}}},
		{ID: 4, Comment: "[InitialVariables]", Content: `{"legacy_state":1}`},
		{ID: 5, Comment: "relationship stages", Content: "trusted ally means trust above forty"},
	}
	prompt := BuildPrompt(TemplateRequest{Template: "mvu", Locale: "en", Project: project})
	for _, required := range []string{"trust", "metadata_only", "legacy_state", "opening trust ten", "alternate trust twenty", "archive scenario", "detective state", "exact evidence", "semantic concerns", "nontrivial variable policy", "trusted ally means trust above forty"} {
		if !strings.Contains(prompt, required) {
			t.Errorf("missing MVU context or rule %q", required)
		}
	}
}

func TestMVUInspectionDisclosesIncompleteCoverage(t *testing.T) {
	project := model.NewProject("Large inspection")
	project.Lorebook.Entries = []model.LorebookEntry{{ID: 1, Comment: "[initvar]", Content: strings.Repeat("x", 90000)}}
	prompt := formatMVUContext(project)
	if !strings.Contains(prompt, "another pass is needed") || !strings.Contains(prompt, "TRUNCATED_FOR_MODEL_LIMIT") {
		t.Fatal("truncated inspection must disclose omitted content")
	}
}

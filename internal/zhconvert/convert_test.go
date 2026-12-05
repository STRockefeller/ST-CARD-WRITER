package zhconvert

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"st-card-writer/internal/model"
)

func TestConversionPreservesInteractiveContracts(t *testing.T) {
	for _, mode := range []string{"s2t", "t2s"} {
		project := model.NewProject("汉字转换")
		project.Card.Data.Description = "请阅读这里的说明。"
		project.Card.Data.FirstMes = "```html\n<div title=\"开局\" onclick=\"if (1 > 0) 开启仙途()\">请点击这里开始</div>\n<script>const 名称 = '开局世界书'; function 开启仙途() { play('https://example.com/音乐.mp3'); }</script>\n<style>.标题::before {content:'开局'}</style>\n```"
		project.Card.Data.AlternateGreetings = []string{"[重塑仙缘]"}
		project.Card.Data.Extensions = map[string]any{"regex_scripts": []any{map[string]any{"findRegex": `\[重塑仙缘\]`, "replaceString": "<audio src='https://example.com/音乐.mp3'></audio>"}}}
		project.Lorebook.Entries = []model.LorebookEntry{
			{ID: 231, Comment: "[initvar] 初始", Content: "世界:\n  当前时间: 未知\n  当前地点: 无\n"},
			{ID: 227, Comment: "[mvu_update]", Content: "主角.灵力: 战斗后减少"},
			{ID: 228, Comment: "变量列表", Content: "{{getvar::stat_data.主角.灵力}}"},
			{ID: 10, Comment: "叙述", Content: "请阅读这里。<%= getvar('stat_data.主角.灵力') %> `主角.灵力` https://example.com/开局"},
		}
		original, _ := json.Marshal(project.Card.Data.Extensions)
		before := project.Card.Data.FirstMes
		state := append([]model.LorebookEntry(nil), project.Lorebook.Entries...)
		if err := ConvertProject(&project, mode); err != nil {
			t.Fatal(err)
		}
		if project.Card.Data.AlternateGreetings[0] != "[重塑仙缘]" {
			t.Fatal("regex trigger was translated")
		}
		for _, technical := range []string{"<script>const 名称 = '开局世界书'; function 开启仙途() { play('https://example.com/音乐.mp3'); }</script>", "<style>.标题::before {content:'开局'}</style>", `title="开局" onclick="if (1 > 0) 开启仙途()"`} {
			if !strings.Contains(project.Card.Data.FirstMes, technical) {
				t.Fatalf("changed executable HTML: %s", technical)
			}
		}
		for i := 0; i < 3; i++ {
			if !reflect.DeepEqual(state[i], project.Lorebook.Entries[i]) {
				t.Fatal("MVU contract changed")
			}
		}
		after, _ := json.Marshal(project.Card.Data.Extensions)
		if string(original) != string(after) {
			t.Fatal("runtime assets changed")
		}
		if mode == "s2t" {
			if project.Card.Data.FirstMes == before || !strings.Contains(project.Card.Data.FirstMes, "請點擊這裏開始") {
				t.Fatal("visible HTML text was not converted")
			}
			if !strings.Contains(project.Lorebook.Entries[3].Content, "請閱讀這裏") {
				t.Fatal("prose was not converted")
			}
		}
	}
}

func TestConversionProtectsCodeAndReferences(t *testing.T) {
	project := model.NewProject("test")
	project.Card.Data.Description = "请阅读。{{getvar::世界.当前时间}}\n```json\n{\"灵力\":10}\n```\n```js\nconst 开局 = '重塑仙缘';\n```\n<% const 时间 = getvar('stat_data.世界.当前时间'); %>"
	before := protectedText.FindAllString(project.Card.Data.Description, -1)
	if err := ConvertProject(&project, "s2t"); err != nil {
		t.Fatal(err)
	}
	after := protectedText.FindAllString(project.Card.Data.Description, -1)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("code, macros, or EJS was changed")
	}
	if !strings.HasPrefix(project.Card.Data.Description, "請閱讀") {
		t.Fatal("prose was not converted")
	}
}

// Opt-in full-card reproduction, without checking a user's downloaded card into
// the repository. Set ST_CARD_TEST_JSON to the decoded V2 card JSON.
func TestDownloadedCardConversion(t *testing.T) {
	path := os.Getenv("ST_CARD_TEST_JSON")
	if path == "" {
		t.Skip("set ST_CARD_TEST_JSON for full-card reproduction")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var card model.Card
	if err := json.Unmarshal(raw, &card); err != nil {
		t.Fatal(err)
	}
	project := model.NewProject("External MVU")
	project.Card = card
	if card.Data.CharacterBook != nil {
		book, _ := json.Marshal(card.Data.CharacterBook)
		if err := json.Unmarshal(book, &project.Lorebook); err != nil {
			t.Fatal(err)
		}
	}
	beforeExtensions, _ := json.Marshal(card.Data.Extensions)
	beforeGreetings := append([]string(nil), card.Data.AlternateGreetings...)
	script := regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script\s*>`)
	beforeScripts := script.FindAllString(card.Data.FirstMes, -1)
	if err := ConvertProject(&project, "s2t"); err != nil {
		t.Fatal(err)
	}
	afterExtensions, _ := json.Marshal(project.Card.Data.Extensions)
	if string(beforeExtensions) != string(afterExtensions) {
		t.Fatal("runtime extensions changed")
	}
	if !reflect.DeepEqual(beforeScripts, script.FindAllString(project.Card.Data.FirstMes, -1)) {
		t.Fatal("opening JavaScript changed")
	}
	if !reflect.DeepEqual(beforeGreetings, project.Card.Data.AlternateGreetings) {
		t.Fatal("opening trigger changed")
	}
	if project.Card.Data.FirstMes == card.Data.FirstMes {
		t.Fatal("visible opening text was not converted")
	}
	for i, entry := range project.Lorebook.Entries {
		if technicalEntry(entry) && entry.Content != card.Data.CharacterBook.Entries[i].Content {
			t.Fatalf("technical entry %d changed", entry.ID)
		}
	}
	// Exercise the exact opening-to-regex boundary that produced the black screen.
	scripts, _ := project.Card.Data.Extensions["regex_scripts"].([]any)
	matched := false
	for _, value := range scripts {
		asset, _ := value.(map[string]any)
		if asset["findRegex"] != `\[重塑仙缘\]` {
			continue
		}
		pattern := regexp.MustCompile(asset["findRegex"].(string))
		if len(project.Card.Data.AlternateGreetings) == 0 || !pattern.MatchString(project.Card.Data.AlternateGreetings[0]) {
			t.Fatal("creation-screen regex no longer matches the opening")
		}
		page, _ := asset["replaceString"].(string)
		if !strings.Contains(page, "<audio") && !strings.Contains(page, "new Audio") {
			t.Fatal("creation-screen music asset missing")
		}
		matched = true
	}
	if !matched {
		t.Fatal("expected creation-screen trigger asset in reproduction card")
	}

	t.Logf("full card: %d entries; opening scripts, trigger, runtime assets and MVU contracts preserved", len(project.Lorebook.Entries))
}

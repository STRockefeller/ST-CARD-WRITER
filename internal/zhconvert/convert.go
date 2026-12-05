package zhconvert

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/liuzl/gocc"

	"st-card-writer/internal/model"
)

func ConvertProject(project *model.Project, mode string) error {
	if mode != "s2t" && mode != "t2s" {
		return errors.New("unsupported Chinese conversion mode")
	}
	converter, err := gocc.New(mode)
	if err != nil {
		return err
	}
	plain := func(value string) string {
		if value == "" {
			return value
		}
		next, err := converter.Convert(value)
		if err != nil {
			return value
		}
		return next
	}
	// Runtime assets in extensions are not translated. Preserve their exact
	// Chinese identifiers in the text that those assets consume as well.
	identifiers := runtimeIdentifiers(project)
	convert := func(value string) string { return convertText(value, plain, identifiers) }

	data := &project.Card.Data
	data.Name = convert(data.Name)
	data.Description = convert(data.Description)
	data.Personality = convert(data.Personality)
	data.Scenario = convert(data.Scenario)
	data.FirstMes = convert(data.FirstMes)
	data.MesExample = convert(data.MesExample)
	data.CreatorNotes = convert(data.CreatorNotes)
	data.SystemPrompt = convert(data.SystemPrompt)
	data.PostHistoryInstructions = convert(data.PostHistoryInstructions)
	data.Creator = convert(data.Creator)
	data.CharacterVersion = convert(data.CharacterVersion)
	data.AlternateGreetings = convertStrings(data.AlternateGreetings, convert)
	data.Tags = convertStrings(data.Tags, convert)
	if data.CharacterBook != nil {
		convertBook(data.CharacterBook, convert)
	}

	project.Title = convert(project.Title)
	convertBook(&project.Lorebook, convert)
	return nil
}

func convertBook(book *model.CharacterBook, convert func(string) string) {
	book.Name = convert(book.Name)
	book.Description = convert(book.Description)
	for index := range book.Entries {
		entry := &book.Entries[index]
		// MVU state keys, enums and policies form a contract with external
		// scripts/schema. Translating only one side silently breaks that contract.
		if technicalEntry(*entry) {
			continue
		}
		entry.Keys = convertStrings(entry.Keys, convert)
		entry.SecondaryKeys = convertStrings(entry.SecondaryKeys, convert)
		entry.Content = convert(entry.Content)
		entry.Comment = convert(entry.Comment)
	}
}

func technicalEntry(entry model.LorebookEntry) bool {
	comment := strings.ToLower(entry.Comment)
	metadata, _ := entry.Extensions["st_card_writer"].(map[string]any)
	return strings.Contains(comment, "[initvar]") || strings.Contains(comment, "[initialvariables]") ||
		strings.Contains(comment, "[mvu_update]") || strings.Contains(comment, "变量列表") || strings.Contains(comment, "變數列表") ||
		metadata["kind"] == "mvu_initial_variables" || metadata["kind"] == "mvu_update_rules"
}

// Keep executable/template syntax byte-for-byte. HTML code fences are handled
// specially so visible text can still be converted without touching attributes,
// event handlers, scripts, styles, or EJS expressions.
var protectedText = regexp.MustCompile("(?is)```[^\\r\\n]*\\r?\\n.*?(?:```|$)|~~~[^\\r\\n]*\\r?\\n.*?(?:~~~|$)|<script\\b[^>]*>.*?(?:</script\\s*>|$)|<style\\b[^>]*>.*?(?:</style\\s*>|$)|<!--.*?-->|<%.*?%>|</?[a-zA-Z](?:[^>\\\"']|\\\"[^\\\"]*\\\"|'[^']*')*>|\\{\\{.*?\\}\\}|`[^`\\r\\n]*`|\\[[^]\\r\\n]+\\]|https?://[^\\s<>\\\"']+|(?:stat_data|display_data)(?:\\.[\\p{L}\\p{N}_$]+)+")

func convertText(value string, plain func(string) string, identifiers []string) string {
	// A trie-backed replacer protects all identifiers in one pass. Sentinels
	// are chosen outside the input, then restored after converting whole prose
	// spans, avoiding one converter call per protected character.
	prefix := "\x00ST_CARD_CONVERSION_"
	for strings.Contains(value, prefix) {
		prefix += "_"
	}
	protectPairs, restorePairs := []string{}, []string{}
	for i, term := range identifiers {
		token := prefix + strconv.Itoa(i) + "\x00"
		protectPairs = append(protectPairs, term, token)
		restorePairs = append(restorePairs, token, term)
	}
	protect, restore := strings.NewReplacer(protectPairs...), strings.NewReplacer(restorePairs...)
	convertProse := func(prose string) string {
		return restore.Replace(plain(protect.Replace(prose)))
	}

	var result strings.Builder
	start := 0
	for _, match := range protectedText.FindAllStringIndex(value, -1) {
		result.WriteString(convertProse(value[start:match[0]]))
		token := value[match[0]:match[1]]
		lineEnd := strings.IndexByte(token, '\n')
		if strings.HasPrefix(token, "```") && lineEnd >= 0 && strings.EqualFold(strings.TrimSpace(token[3:lineEnd]), "html") {
			end := strings.LastIndex(token, "```")
			if end > lineEnd {
				result.WriteString(token[:lineEnd+1])
				result.WriteString(convertText(token[lineEnd+1:end], plain, identifiers))
				result.WriteString(token[end:])
			} else {
				result.WriteString(token)
			}
		} else {
			result.WriteString(token)
		}
		start = match[1]
	}
	result.WriteString(convertProse(value[start:]))
	return result.String()
}

// Exact quoted strings from scripts/regex assets often name worldbooks, entries,
// variable paths, enums, and trigger messages. Retain those identifiers wherever
// prose references them; ordinary text outside those contracts is convertible.
var quotedIdentifier = regexp.MustCompile(`"([^"\r\n]+)"|'([^'\r\n]+)'`)
var chineseText = regexp.MustCompile(`[\p{Han}]`)

func runtimeIdentifiers(project *model.Project) []string {
	terms := map[string]bool{}
	collect := func(text string) {
		for _, match := range quotedIdentifier.FindAllStringSubmatch(text, -1) {
			term := match[1]
			if term == "" {
				term = match[2]
			}
			if chineseText.MatchString(term) {
				terms[term] = true
			}
		}
	}
	var visit func(any)
	visit = func(value any) {
		switch v := value.(type) {
		case string:
			collect(v)
		case map[string]any:
			for _, child := range v {
				visit(child)
			}
		case []any:
			for _, child := range v {
				visit(child)
			}
		}
	}
	visit(project.Card.Data.Extensions)
	visit(project.Card.Extensions)
	visit(project.Lorebook.Extensions)
	for _, text := range append([]string{project.Card.Data.FirstMes}, project.Card.Data.AlternateGreetings...) {
		for _, block := range protectedText.FindAllString(text, -1) {
			if strings.Contains(strings.ToLower(block), "<script") || strings.Contains(block, "<%") {
				collect(block)
			}
		}
	}
	result := make([]string, 0, len(terms))
	for term := range terms {
		result = append(result, term)
	}
	sort.Slice(result, func(i, j int) bool {
		if len(result[i]) == len(result[j]) {
			return result[i] < result[j]
		}
		return len(result[i]) > len(result[j])
	})
	return result
}

func convertStrings(values []string, convert func(string) string) []string {
	if values == nil {
		return nil
	}
	next := make([]string, len(values))
	for index, value := range values {
		next[index] = convert(value)
	}
	return next
}

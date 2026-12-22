package parser

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"
)

var (
	stateBlockRe = regexp.MustCompile(`(?s)<script[^>]*data-state="[^"]*"[^>]*>(.*?)</script>`)
	tagRe        = regexp.MustCompile(`(?s)<[^>]+>`)
	spaceRe      = regexp.MustCompile(`\s+`)
)

// ExtractStateBlocks returns the raw inner JSON of every embedded page-state
// script tag.
func ExtractStateBlocks(page []byte) [][]byte {
	matches := stateBlockRe.FindAllSubmatch(page, -1)
	out := make([][]byte, 0, len(matches))
	for _, m := range matches {
		if len(m) > 1 {
			out = append(out, m[1])
		}
	}
	return out
}

// FindStateData finds the first state block whose "data" object satisfies
// match and returns the raw JSON of that data object.
func FindStateData(page []byte, match func(data json.RawMessage) bool) (json.RawMessage, bool) {
	for _, block := range ExtractStateBlocks(page) {
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(block, &env); err != nil || len(env.Data) == 0 {
			continue
		}
		trimmed := strings.TrimSpace(string(env.Data))
		if !strings.HasPrefix(trimmed, "{") {
			continue
		}
		if match(env.Data) {
			return env.Data, true
		}
	}
	return nil, false
}

// StripHTML converts a fragment of HTML to single-line plain text.
func StripHTML(s string) string {
	if s == "" {
		return ""
	}
	// Turn block-level and line-break tags into newlines/spaces before stripping.
	replacer := strings.NewReplacer(
		"</li>", "\n", "</p>", "\n", "<br>", "\n", "<br/>", "\n", "<br />", "\n",
	)
	s = replacer.Replace(s)
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(spaceRe.ReplaceAllString(line, " "))
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	return strings.Join(cleaned, "\n")
}

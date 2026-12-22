package parser

import (
	"regexp"
	"strings"
)

// Category is a category link parsed from the site's mega menu.
type Category struct {
	ID   string
	Slug string
	Name string
}

var categoryLinkRe = regexp.MustCompile(`(?s)href="/([a-z0-9-]+)/(\d{2}|\d{4}|\d{6})/"[^>]*>(.*?)</a>`)

// ParseCategories extracts category links from the site's navigation menu and
// deduplicates them by numeric ID. It keeps even-length IDs only (2, 4 or 6
// digits), matching the site's hierarchical category numbering.
func ParseCategories(page []byte) []Category {
	matches := categoryLinkRe.FindAllSubmatch(page, -1)
	byID := make(map[string]Category, len(matches))
	order := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 4 {
			continue
		}
		slug := string(m[1])
		id := string(m[2])
		name := cleanText(string(m[3]))
		name = strings.TrimSpace(strings.TrimPrefix(name, "Se alt i "))
		if name == "" || id == "" || slug == "" || !containsLetter(name) {
			continue
		}
		existing, ok := byID[id]
		if !ok {
			byID[id] = Category{ID: id, Slug: slug, Name: name}
			order = append(order, id)
			continue
		}
		// Prefer the shorter meaningful label and a canonical slug.
		if len(name) < len(existing.Name) {
			existing.Name = name
			existing.Slug = slug
			byID[id] = existing
		}
	}
	out := make([]Category, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}

func containsLetter(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r >= 'À' {
			return true
		}
	}
	return false
}

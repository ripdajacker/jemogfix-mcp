package parser

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// DirectoryStore is a store entry parsed from the store directory page.
type DirectoryStore struct {
	Slug      string
	Name      string
	Address   string
	ZipCode   string
	City      string
	Phone     string
	Latitude  float64
	Longitude float64
	DriveIn   bool
	CityStore bool
	URL       string
	MapURL    string
}

var (
	storeH3Re      = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	storeLinkRe    = regexp.MustCompile(`(?s)href="/butikker-og-aabningstider/([a-z0-9-]+)/"[^>]*>\s*Butiksinfo\s*</a>`)
	storeMapRe     = regexp.MustCompile(`maps\.google\.com/\?q=(-?[0-9.]+),(-?[0-9.]+)`)
	storePhoneRe   = regexp.MustCompile(`(?s)<p>\s*tlf\.\s*([^<]+?)\s*</p>`)
	storePlainPRe  = regexp.MustCompile(`(?s)<p>([^<]+?)</p>`)
	zipCityRe      = regexp.MustCompile(`^(\d{4})\s+(.+)$`)
	whitespaceOnly = regexp.MustCompile(`\s+`)
)

// ParseStoreDirectory parses the store list page
// (/butikker-og-aabningstider/) into store entries.
func ParseStoreDirectory(page []byte) []DirectoryStore {
	const marker = "store-list-module__store"
	chunks := strings.Split(string(page), marker)
	if len(chunks) < 2 {
		return nil
	}
	var stores []DirectoryStore
	for _, chunk := range chunks[1:] {
		// Keep processing bounded to the current store card when possible.
		store, ok := parseStoreChunk(chunk)
		if ok {
			stores = append(stores, store)
		}
	}
	return stores
}

func parseStoreChunk(chunk string) (DirectoryStore, bool) {
	var st DirectoryStore

	m := storeH3Re.FindStringSubmatch(chunk)
	if len(m) < 2 {
		return st, false
	}
	name := cleanText(m[1])
	if name == "" {
		return st, false
	}
	lowerName := strings.ToLower(name)
	st.DriveIn = strings.Contains(lowerName, "med drive in")
	st.CityStore = strings.Contains(lowerName, "jem & fix city") || strings.Contains(lowerName, " city ")
	name = strings.TrimSpace(strings.ReplaceAll(name, " - med drive in", ""))
	st.Name = name

	if lm := storeLinkRe.FindStringSubmatch(chunk); len(lm) >= 2 {
		st.Slug = lm[1]
		st.URL = "/butikker-og-aabningstider/" + st.Slug + "/"
	}
	if st.Slug == "" {
		return st, false
	}

	if mm := storeMapRe.FindStringSubmatch(chunk); len(mm) >= 3 {
		st.Latitude, _ = strconv.ParseFloat(mm[1], 64)
		st.Longitude, _ = strconv.ParseFloat(mm[2], 64)
		st.MapURL = "http://maps.google.com/?q=" + mm[1] + "," + mm[2]
	}

	if pm := storePhoneRe.FindStringSubmatch(chunk); len(pm) >= 2 {
		st.Phone = cleanText(pm[1])
	}

	var plain []string
	for _, pm := range storePlainPRe.FindAllStringSubmatch(chunk, -1) {
		if len(pm) < 2 {
			continue
		}
		text := cleanText(pm[1])
		if text == "" || strings.HasPrefix(strings.ToLower(text), "tlf") {
			continue
		}
		plain = append(plain, text)
	}
	if len(plain) > 0 {
		st.Address = plain[0]
	}
	if len(plain) > 1 {
		if zm := zipCityRe.FindStringSubmatch(plain[1]); len(zm) == 3 {
			st.ZipCode = zm[1]
			st.City = zm[2]
		} else {
			st.City = plain[1]
		}
	}
	return st, true
}

func cleanText(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(whitespaceOnly.ReplaceAllString(s, " "))
}

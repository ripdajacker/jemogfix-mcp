package testutil

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jesenko/jemogfix-mcp/internal/config"
)

// RecordedRequest is an outbound request captured by the fixture server.
type RecordedRequest struct {
	Method    string
	Path      string
	UserAgent string
	Body      string
}

// FixtureServer serves recorded jemogfix.dk fixtures for tests.
type FixtureServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []RecordedRequest
}

// NewFixtureServer starts an httptest server backed by testdata/fixtures.
func NewFixtureServer(t *testing.T) *FixtureServer {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	fixtureDir := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fixtures")
	fixtures := make(map[string][]byte)
	for _, name := range []string{
		"stores.html", "store.html", "product.html", "category.html",
		"search_products.json", "product_9066015.json", "stock_product.json",
		"storeinfos.json", "cat_filters.json", "autosuggest.json", "schedule_25.json",
	} {
		b, err := os.ReadFile(filepath.Join(fixtureDir, name))
		if err != nil {
			t.Fatalf("read fixture %s: %v", name, err)
		}
		fixtures[name] = b
	}

	fs := &FixtureServer{}
	fs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		fs.mu.Lock()
		fs.requests = append(fs.requests, RecordedRequest{
			Method:    r.Method,
			Path:      r.URL.RequestURI(),
			UserAgent: r.UserAgent(),
			Body:      string(bodyBytes),
		})
		fs.mu.Unlock()

		write := func(name string, contentType string) {
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write(fixtures[name])
		}
		jsonFile := func(name string) { write(name, "application/json") }
		htmlFile := func(name string) { write(name, "text/html; charset=utf-8") }

		switch {
		case r.URL.Path == "/api/search/products/" && r.Method == http.MethodPost:
			jsonFile("search_products.json")
		case r.URL.Path == "/api/search/product/" && r.Method == http.MethodPost:
			if strings.Contains(string(bodyBytes), "9066015") {
				jsonFile("product_9066015.json")
			} else {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"title":"","erpItemNo":""}`))
			}
		case r.URL.Path == "/api/search/ProductsByCategoryAndFilters/":
			jsonFile("cat_filters.json")
		case r.URL.Path == "/api/stock/product/":
			jsonFile("stock_product.json")
		case r.URL.Path == "/api/store/GetStoreInfos":
			jsonFile("storeinfos.json")
		case r.URL.Path == "/api/schedules/GetStoreSchedule":
			jsonFile("schedule_25.json")
		case r.URL.Path == "/api/search/autosuggest/":
			jsonFile("autosuggest.json")
		case r.URL.Path == "/butikker-og-aabningstider/":
			htmlFile("stores.html")
		case strings.HasPrefix(r.URL.Path, "/butikker-og-aabningstider/"):
			htmlFile("store.html")
		case r.URL.Path == "/":
			htmlFile("category.html")
		case strings.HasPrefix(r.URL.Path, "/skruer-til-akustikpanel"):
			htmlFile("product.html")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fs.Server.Close)
	return fs
}

// Requests returns a copy of recorded requests.
func (f *FixtureServer) Requests() []RecordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]RecordedRequest, len(f.requests))
	copy(out, f.requests)
	return out
}

// Config returns a test configuration pointing at the fixture server.
func (f *FixtureServer) Config() config.Config {
	return config.Config{
		BaseURL:      f.Server.URL,
		UserAgent:    config.DefaultUserAgent,
		Language:     1,
		DefaultStore: 0,
		RateLimit:    1000,
		Burst:        100,
		Timeout:      5 * time.Second,
		Retries:      0,
		CategoryTTL:  time.Hour,
		SearchTTL:    time.Minute,
		ProductTTL:   time.Minute,
		StockTTL:     time.Minute,
		StoreTTL:     time.Hour,
		ScheduleTTL:  time.Hour,
	}
}

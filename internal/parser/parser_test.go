package parser

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestParseStoreDirectory(t *testing.T) {
	stores := ParseStoreDirectory(fixture(t, "stores.html"))
	if len(stores) < 90 {
		t.Fatalf("expected at least 90 stores, got %d", len(stores))
	}
	var vejle *DirectoryStore
	hasCityStore := false
	for i := range stores {
		st := &stores[i]
		if st.Slug == "" || st.Name == "" || st.Latitude == 0 || st.Longitude == 0 {
			t.Errorf("incomplete store entry: %+v", *st)
		}
		if st.CityStore {
			hasCityStore = true
		}
		if st.Slug == "vejle" {
			vejle = st
		}
	}
	if !hasCityStore {
		t.Error("expected at least one CITY store to be flagged")
	}
	if vejle == nil {
		t.Fatal("Vejle store not found")
	}
	if vejle.Name != "Vejle" {
		t.Errorf("Vejle name = %q, want %q", vejle.Name, "Vejle")
	}
	if vejle.ZipCode != "7120" || vejle.City != "Vejle" {
		t.Errorf("Vejle zip/city = %q/%q, want 7120/Vejle", vejle.ZipCode, vejle.City)
	}
	if !vejle.DriveIn {
		t.Error("Vejle should be flagged as drive-in")
	}
	if vejle.Phone == "" {
		t.Error("Vejle phone is empty")
	}
	if math.Abs(vejle.Latitude-55.732036) > 1e-5 || math.Abs(vejle.Longitude-9.600156) > 1e-5 {
		t.Errorf("Vejle coords = %f,%f", vejle.Latitude, vejle.Longitude)
	}
}

func TestParseCategories(t *testing.T) {
	cats := ParseCategories(fixture(t, "category.html"))
	if len(cats) < 400 {
		t.Fatalf("expected >=400 categories, got %d", len(cats))
	}
	byID := map[string]Category{}
	for _, c := range cats {
		byID[c.ID] = c
	}
	skruer, ok := byID["140809"]
	if !ok {
		t.Fatal("category 140809 (Skruer) not found")
	}
	if skruer.Name != "Skruer" || skruer.Slug != "skruer" {
		t.Errorf("140809 = %+v, want Skruer/skruer", skruer)
	}
	if got := byID["14"]; got.Name != "Byggematerialer" {
		t.Errorf("14 = %q, want Byggematerialer", got.Name)
	}
	for _, c := range cats {
		if strings.HasPrefix(c.Name, "Se alt i") {
			t.Errorf("category name not cleaned: %+v", c)
		}
		if len(c.ID)%2 != 0 || len(c.ID) < 2 || len(c.ID) > 6 {
			t.Errorf("unexpected category ID length: %+v", c)
		}
	}
}

func TestFindStateDataStoreNumber(t *testing.T) {
	page := fixture(t, "store.html")
	data, ok := FindStateData(page, func(raw json.RawMessage) bool {
		return strings.Contains(string(raw), `"storeAspect4Number"`)
	})
	if !ok {
		t.Fatal("storeAspect4Number state block not found")
	}
	var st struct {
		StoreAspect4Number int `json:"storeAspect4Number"`
	}
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if st.StoreAspect4Number != 25 {
		t.Errorf("storeAspect4Number = %d, want 25", st.StoreAspect4Number)
	}
}

func TestFindProductPageState(t *testing.T) {
	page := fixture(t, "product.html")
	data, ok := FindStateData(page, func(raw json.RawMessage) bool {
		s := string(raw)
		return strings.Contains(s, `"erpItemNo"`) &&
			strings.Contains(s, `"description"`) &&
			strings.Contains(s, `"brandTitle"`) &&
			strings.Contains(s, `"images"`)
	})
	if !ok {
		t.Fatal("product state block not found")
	}
	var p struct {
		ERPItemNo  string `json:"erpItemNo"`
		BrandTitle string `json:"brandTitle"`
		Title      string `json:"title"`
		Categories string `json:"categories"`
	}
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if p.ERPItemNo != "9066015" {
		t.Errorf("erpItemNo = %q, want 9066015", p.ERPItemNo)
	}
	if p.BrandTitle != "FibroTech" {
		t.Errorf("brandTitle = %q, want FibroTech", p.BrandTitle)
	}
	if !strings.Contains(p.Categories, "140809#Skruer") {
		t.Errorf("categories = %q, expected to include Skruer", p.Categories)
	}
	if p.Title == "" {
		t.Error("title is empty")
	}
}

func TestStripHTML(t *testing.T) {
	in := `<ul><li>Skruer til <b>montering</b></li><li>Pakke med 100 stk.</li></ul>`
	got := StripHTML(in)
	wantLines := []string{"Skruer til montering", "Pakke med 100 stk."}
	for _, want := range wantLines {
		if !strings.Contains(got, want) {
			t.Errorf("StripHTML() = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "<") {
		t.Errorf("StripHTML() still contains HTML: %q", got)
	}
}

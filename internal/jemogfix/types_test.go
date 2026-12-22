package jemogfix

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestRawProductConversion(t *testing.T) {
	var raw RawProduct
	if err := json.Unmarshal(readFixture(t, "product_9066015.json"), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	p := raw.ToProduct("https://www.jemogfix.dk", "2026-12-22T00:00:00Z")
	if p.ERPItemNo != "9066015" || p.ERPGroupNo != "4109" {
		t.Fatalf("item/group = %s/%s", p.ERPItemNo, p.ERPGroupNo)
	}
	if p.Price.Formatted != "39,95" || math.Abs(p.Price.AmountInclVAT-39.95) > 1e-9 || p.Price.Unit != "pk." {
		t.Errorf("unexpected price: %+v", p.Price)
	}
	if p.Price.Currency != "DKK" {
		t.Errorf("currency = %q", p.Price.Currency)
	}
	if p.URL != "https://www.jemogfix.dk/skruer-til-akustikpanel-sort-4-x-25-mm-100-stk/4109/9066015/" {
		t.Errorf("url = %q", p.URL)
	}
	if len(p.Stocks) == 0 {
		t.Error("expected stocks to be populated")
	}
}

func TestSearchResponseConversion(t *testing.T) {
	var resp SearchProductsResponse
	if err := json.Unmarshal(readFixture(t, "search_products.json"), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Products.TotalCount != 1366 {
		t.Errorf("totalCount = %d, want 1366", resp.Products.TotalCount)
	}
	if len(resp.Products.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(resp.Products.Items))
	}
	first := resp.Products.Items[0].ToProduct("https://www.jemogfix.dk", "now")
	foundStore := false
	for _, s := range first.Stocks {
		if s.Channel == "store" && s.StoreNumber == 25 {
			foundStore = true
			if s.Amount <= 0 || !s.InStock {
				t.Errorf("store 25 stock should be in stock: %+v", s)
			}
			if s.Shelf == "" {
				t.Errorf("expected shelf location for store stock: %+v", s)
			}
		}
	}
	if !foundStore {
		t.Errorf("expected a store stock line for store 25, got %+v", first.Stocks)
	}
}

func TestParseCategoryString(t *testing.T) {
	cats := ParseCategoryString("14#Byggevarer;14#Byggevarer;1404#Gulv, loft & vægge;140809#Skruer")
	if len(cats) != 3 {
		t.Fatalf("got %d categories, want 3 (deduplicated): %+v", len(cats), cats)
	}
	if cats[2].ID != "140809" || cats[2].Name != "Skruer" {
		t.Errorf("last category = %+v", cats[2])
	}
}

func TestScheduleDecode(t *testing.T) {
	var sched ScheduleResponse
	if err := json.Unmarshal(readFixture(t, "schedule_25.json"), &sched); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(sched.GeneralOpeningHours.Schedules) != 7 {
		t.Errorf("general schedules = %d, want 7", len(sched.GeneralOpeningHours.Schedules))
	}
	if len(sched.SpecialOpeningHours.Schedules) != 3 {
		t.Errorf("special schedules = %d, want 3", len(sched.SpecialOpeningHours.Schedules))
	}
	if sched.TodayCalcSchedule == nil || sched.TodayCalcSchedule.DayEnum != 1 {
		t.Errorf("todayCalcSchedule = %+v", sched.TodayCalcSchedule)
	}
}

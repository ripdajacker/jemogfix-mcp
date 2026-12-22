package service

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/jesenko/jemogfix-mcp/internal/config"
	"github.com/jesenko/jemogfix-mcp/internal/testutil"
)

func newTestService(t *testing.T) (*Service, *testutil.FixtureServer) {
	t.Helper()
	fs := testutil.NewFixtureServer(t)
	return New(fs.Config()), fs
}

func TestSearchProducts(t *testing.T) {
	svc, fs := newTestService(t)
	ctx := context.Background()

	out, err := svc.SearchProducts(ctx, SearchProductsParams{Query: "skruer", StoreNumber: 25, Limit: 2})
	if err != nil {
		t.Fatalf("SearchProducts: %v", err)
	}
	if out.TotalCount != 1366 {
		t.Errorf("total count = %d, want 1366", out.TotalCount)
	}
	if len(out.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(out.Items))
	}
	if out.Items[0].Price.AmountInclVAT <= 0 {
		t.Errorf("expected positive price, got %+v", out.Items[0].Price)
	}
	if out.ObservedAt == "" || out.SourceURL == "" {
		t.Errorf("expected observed_at and source_url, got %q / %q", out.ObservedAt, out.SourceURL)
	}
	hasStore25 := false
	for _, s := range out.Items[0].Stocks {
		if s.Channel == "store" && s.StoreNumber == 25 {
			hasStore25 = true
		}
	}
	if !hasStore25 {
		t.Errorf("expected store 25 stock in first item: %+v", out.Items[0].Stocks)
	}

	// In-stock filtering keeps only items in stock at store 25.
	filtered, err := svc.SearchProducts(ctx, SearchProductsParams{Query: "skruer", StoreNumber: 25, Limit: 2, InStockOnly: true})
	if err != nil {
		t.Fatalf("SearchProducts(in stock): %v", err)
	}
	if len(filtered.Items) == 0 {
		t.Fatal("expected at least one in-stock item")
	}
	for _, it := range filtered.Items {
		if !summaryInStock(it, 25) {
			t.Errorf("item %s should be in stock at store 25", it.ERPItemNo)
		}
	}

	// Verify the request carried the configured browser User-Agent and POST body.
	var foundSearch bool
	for _, r := range fs.Requests() {
		if strings.HasPrefix(r.Path, "/api/search/products/") && r.Method == "POST" {
			foundSearch = true
			if r.UserAgent != config.DefaultUserAgent {
				t.Errorf("User-Agent = %q, want %q", r.UserAgent, config.DefaultUserAgent)
			}
			if !strings.Contains(r.UserAgent, "Chrome/") {
				t.Errorf("User-Agent should look like a browser UA, got %q", r.UserAgent)
			}
			if !strings.Contains(r.Body, `"query":"skruer"`) || !strings.Contains(r.Body, `"storeNumber":25`) {
				t.Errorf("unexpected POST body: %s", r.Body)
			}
		}
	}
	if !foundSearch {
		t.Error("expected a POST to /api/search/products/")
	}

	if _, err := svc.SearchProducts(ctx, SearchProductsParams{}); err == nil {
		t.Error("expected error when neither query nor category_id is given")
	}
	if _, err := svc.SearchProducts(ctx, SearchProductsParams{Query: "skruer", Sort: "bogus"}); err == nil {
		t.Error("expected error for invalid sort")
	}
}

func TestGetProduct(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	out, err := svc.GetProduct(ctx, GetProductParams{ERPItemNo: "9066015", StoreNumber: 25})
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	p := out.Product
	if p.ERPItemNo != "9066015" || p.ERPGroupNo != "4109" {
		t.Errorf("item/group = %q/%q", p.ERPItemNo, p.ERPGroupNo)
	}
	if p.Title == "" || !strings.Contains(p.Title, "Skruer") {
		t.Errorf("title = %q", p.Title)
	}
	if math.Abs(p.Price.AmountInclVAT-39.95) > 1e-9 {
		t.Errorf("price = %+v", p.Price)
	}
	if p.Brand != "FibroTech" {
		t.Errorf("brand = %q, want FibroTech", p.Brand)
	}
	if !strings.Contains(p.Description, "Skruer til montering") {
		t.Errorf("description not populated from product page: %q", p.Description)
	}
	if len(p.Categories) == 0 {
		t.Error("expected categories from product page")
	}
	if p.URL == "" || !strings.HasPrefix(p.URL, "http") {
		t.Errorf("url = %q", p.URL)
	}
	if len(out.StoreStock) != 1 {
		t.Fatalf("store stock = %d entries, want 1", len(out.StoreStock))
	}
	ss := out.StoreStock[0]
	if ss.StoreNumber != 25 || ss.Amount != 5 || !ss.InStock {
		t.Errorf("unexpected store stock: %+v", ss)
	}
	if ss.Shelf != "Sektion 21, Reol 422" {
		t.Errorf("shelf = %q, want Sektion 21, Reol 422", ss.Shelf)
	}

	if _, err := svc.GetProduct(ctx, GetProductParams{ERPItemNo: "0000000"}); err == nil {
		t.Error("expected not-found error for unknown item")
	}
	if _, err := svc.GetProduct(ctx, GetProductParams{}); err == nil {
		t.Error("expected error for empty item number")
	}
}

func TestBrowseCategory(t *testing.T) {
	svc, _ := newTestService(t)
	out, err := svc.BrowseCategory(context.Background(), BrowseCategoryParams{
		CategoryID: "140809", StoreNumber: 25, Sort: "price_asc", Limit: 2,
	})
	if err != nil {
		t.Fatalf("BrowseCategory: %v", err)
	}
	if out.TotalCount != 261 {
		t.Errorf("total count = %d, want 261", out.TotalCount)
	}
	if len(out.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(out.Items))
	}
	if out.Items[0].ERPItemNo != "9040723" {
		t.Errorf("first item = %s, want 9040723", out.Items[0].ERPItemNo)
	}
	if out.Items[0].Price.AmountInclVAT != 11.95 {
		t.Errorf("first price = %+v", out.Items[0].Price)
	}

	if _, err := svc.BrowseCategory(context.Background(), BrowseCategoryParams{CategoryID: "abc"}); err == nil {
		t.Error("expected error for non-numeric category_id")
	}
}

func TestListCategories(t *testing.T) {
	svc, _ := newTestService(t)
	out, err := svc.ListCategories(context.Background())
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if out.Count < 400 {
		t.Errorf("category count = %d, expected >= 400", out.Count)
	}
	if len(out.Categories) < 8 {
		t.Errorf("root categories = %d, expected >= 8", len(out.Categories))
	}
	sub, ok := FindSubtree(out.Categories, "140809")
	if !ok || len(sub) != 1 || sub[0].Name != "Skruer" {
		t.Fatalf("FindSubtree(140809) = %+v, ok=%v", sub, ok)
	}
	if !strings.HasSuffix(sub[0].URL, "/skruer/140809/") {
		t.Errorf("category url = %q", sub[0].URL)
	}
	trimmed := TrimCategories(out.Categories, 1)
	for _, n := range trimmed {
		if len(n.Children) != 0 {
			t.Errorf("TrimCategories(depth 1) left children on %s", n.ID)
		}
	}
}

func TestCheckStock(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	out, err := svc.CheckStock(ctx, CheckStockParams{
		Items:               []StockItemRef{{ERPItemNo: "9066015", Quantity: 1}},
		StoreNumber:         25,
		IncludeAlternatives: true,
	})
	if err != nil {
		t.Fatalf("CheckStock: %v", err)
	}
	if len(out.Stores) != 1 || out.Stores[0].StoreNumber != 25 {
		t.Fatalf("stores = %+v", out.Stores)
	}
	if !strings.Contains(out.Stores[0].Name, "Vejle") {
		t.Errorf("store name = %q", out.Stores[0].Name)
	}
	if len(out.Items) != 1 {
		t.Fatalf("items = %d", len(out.Items))
	}
	item := out.Items[0]
	if !item.Sufficient || item.Title == "" || item.ERPGroupNo != "4109" {
		t.Errorf("unexpected item: %+v", item)
	}
	if len(item.Results) != 1 || item.Results[0].Amount != 5 || item.Results[0].Shelf != "Sektion 21, Reol 422" {
		t.Errorf("unexpected results: %+v", item.Results)
	}

	// Quantity above local stock should not be sufficient.
	short, err := svc.CheckStock(ctx, CheckStockParams{
		Items:               []StockItemRef{{ERPItemNo: "9066015", Quantity: 10}},
		StoreNumber:         25,
		IncludeAlternatives: false,
	})
	if err != nil {
		t.Fatalf("CheckStock(qty 10): %v", err)
	}
	if short.Items[0].Sufficient {
		t.Error("expected Sufficient=false when local stock (5) < quantity (10)")
	}

	// Postcode/city mode checks nearest stores.
	near, err := svc.CheckStock(ctx, CheckStockParams{
		Items:               []StockItemRef{{ERPItemNo: "9066015", Quantity: 1}},
		Near:                "7120",
		MaxStores:           1,
		IncludeAlternatives: false,
	})
	if err != nil {
		t.Fatalf("CheckStock(near): %v", err)
	}
	if len(near.Stores) != 1 || near.Stores[0].StoreNumber != 25 {
		t.Errorf("near stores = %+v, want store 25", near.Stores)
	}

	if _, err := svc.CheckStock(ctx, CheckStockParams{Items: []StockItemRef{{ERPItemNo: "9066015"}}}); err == nil {
		t.Error("expected error when no store or near location is given")
	}
	if _, err := svc.CheckStock(ctx, CheckStockParams{}); err == nil {
		t.Error("expected error when items is empty")
	}
}

func TestFindStores(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	out, err := svc.FindStores(ctx, FindStoresParams{Query: "Vejle", Limit: 1, IncludeHours: true})
	if err != nil {
		t.Fatalf("FindStores: %v", err)
	}
	if len(out.Stores) != 1 {
		t.Fatalf("stores = %d, want 1", len(out.Stores))
	}
	st := out.Stores[0]
	if st.Slug != "vejle" || st.StoreNumber != 25 || st.ZipCode != "7120" || !st.DriveIn {
		t.Errorf("unexpected store: %+v", st)
	}
	if st.TodayHours != "08:00-19:00" {
		t.Errorf("today hours = %q", st.TodayHours)
	}
	if st.IsOpenNow == nil || !*st.IsOpenNow {
		t.Errorf("is open now = %v, want true", st.IsOpenNow)
	}

	// Postal code query ranks the matching zip first.
	zipOut, err := svc.FindStores(ctx, FindStoresParams{Query: "7120", Limit: 1})
	if err != nil {
		t.Fatalf("FindStores(zip): %v", err)
	}
	if len(zipOut.Stores) != 1 || zipOut.Stores[0].Slug != "vejle" {
		t.Errorf("zip search got %+v", zipOut.Stores)
	}

	// Coordinate search computes distance.
	lat, lng := 55.732036, 9.600156
	coordOut, err := svc.FindStores(ctx, FindStoresParams{Latitude: &lat, Longitude: &lng, Limit: 1, IncludeHours: false})
	if err != nil {
		t.Fatalf("FindStores(coords): %v", err)
	}
	if len(coordOut.Stores) != 1 || coordOut.Stores[0].Slug != "vejle" {
		t.Fatalf("coord search got %+v", coordOut.Stores)
	}
	if coordOut.Stores[0].DistanceKm == nil || *coordOut.Stores[0].DistanceKm > 0.1 {
		t.Errorf("distance = %v, want ~0", coordOut.Stores[0].DistanceKm)
	}
}

func TestGetStoreHours(t *testing.T) {
	svc, _ := newTestService(t)
	out, err := svc.GetStoreHours(context.Background(), GetStoreHoursParams{Store: "vejle"})
	if err != nil {
		t.Fatalf("GetStoreHours: %v", err)
	}
	if out.StoreNumber != 25 || out.Slug != "vejle" {
		t.Errorf("store identity = %d/%q", out.StoreNumber, out.Slug)
	}
	if len(out.General) != 7 {
		t.Fatalf("general hours = %d, want 7", len(out.General))
	}
	if out.General[0].Day != "Mandag" || out.General[0].Opens != "08:00" || out.General[0].Closes != "19:00" || out.General[0].Closed {
		t.Errorf("Monday hours = %+v", out.General[0])
	}
	if len(out.Special) != 3 {
		t.Fatalf("special hours = %d, want 3", len(out.Special))
	}
	if out.Special[0].Label != "24-26/12" || !out.Special[0].Closed {
		t.Errorf("first special hours = %+v", out.Special[0])
	}
	if out.Special[1].Opens != "08:00" || out.Special[1].Closes != "15:00" || out.Special[1].Closed {
		t.Errorf("second special hours = %+v", out.Special[1])
	}
	if out.TodayHours != "08:00-19:00" || out.IsOpenNow == nil || !*out.IsOpenNow {
		t.Errorf("today status = %q / %v", out.TodayHours, out.IsOpenNow)
	}

	// Numeric store reference should work too.
	byNum, err := svc.GetStoreHours(context.Background(), GetStoreHoursParams{Store: "25"})
	if err != nil {
		t.Fatalf("GetStoreHours(25): %v", err)
	}
	if byNum.StoreNumber != 25 {
		t.Errorf("store number = %d", byNum.StoreNumber)
	}
}

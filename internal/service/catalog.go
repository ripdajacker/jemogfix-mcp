package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jesenko/jemogfix-mcp/internal/jemogfix"
	"github.com/jesenko/jemogfix-mcp/internal/parser"
)

// SearchProducts searches the catalog via POST /api/search/products/. If only
// category_id is provided it delegates to BrowseCategory.
func (s *Service) SearchProducts(ctx context.Context, p SearchProductsParams) (SearchProductsOutput, error) {
	p.Query = strings.TrimSpace(p.Query)
	p.CategoryID = strings.TrimSpace(p.CategoryID)
	if p.Query == "" && p.CategoryID == "" {
		return SearchProductsOutput{}, errors.New("query or category_id is required")
	}
	store := effectiveStore(p.StoreNumber, s.cfg.DefaultStore)
	page := p.Page
	if page < 1 {
		page = 1
	}
	limit := clampLimit(p.Limit, 10, 50)
	sortKey, err := parseSort(p.Sort)
	if err != nil {
		return SearchProductsOutput{}, err
	}

	if p.Query == "" && p.CategoryID != "" {
		catOut, err := s.BrowseCategory(ctx, BrowseCategoryParams{
			CategoryID:  p.CategoryID,
			StoreNumber: store,
			MinPrice:    p.MinPrice,
			MaxPrice:    p.MaxPrice,
			Sort:        p.Sort,
			Page:        page,
			Limit:       limit,
		})
		if err != nil {
			return SearchProductsOutput{}, err
		}
		items := catOut.Items
		if p.InStockOnly {
			items = filterSummariesInStock(items, store)
		}
		return SearchProductsOutput{
			Query:       p.Query,
			CategoryID:  p.CategoryID,
			StoreNumber: store,
			InStockOnly: p.InStockOnly,
			Page:        page,
			PageSize:    limit,
			TotalCount:  catOut.TotalCount,
			Items:       items,
			ObservedAt:  catOut.ObservedAt,
			SourceURL:   s.client.BaseURL() + "/",
		}, nil
	}

	req := jemogfix.SearchProductsRequest{
		Query:       p.Query,
		Language:    s.cfg.Language,
		Page:        page - 1,
		PageSize:    limit,
		StartIndex:  (page - 1) * limit,
		StoreNumber: store,
		Sort:        sortKey,
		MinPrice:    p.MinPrice,
		MaxPrice:    p.MaxPrice,
	}
	if p.CategoryID != "" {
		req.CategoryNumbers = []string{p.CategoryID}
	}
	key := "search:" + mustJSON(req)
	resp, err := cachedValue(s, key, s.cfg.SearchTTL, func() (*jemogfix.SearchProductsResponse, error) {
		return s.client.SearchProducts(ctx, req)
	})
	if err != nil {
		return SearchProductsOutput{}, err
	}

	observed := s.observedAt()
	items := make([]jemogfix.ProductSummary, 0, len(resp.Products.Items))
	for _, rp := range resp.Products.Items {
		summary := rp.ToProduct(s.client.BaseURL(), observed).Summary()
		if p.InStockOnly && !summaryInStock(summary, store) {
			continue
		}
		items = append(items, summary)
	}
	return SearchProductsOutput{
		Query:       p.Query,
		CategoryID:  p.CategoryID,
		StoreNumber: store,
		InStockOnly: p.InStockOnly,
		Page:        page,
		PageSize:    limit,
		TotalCount:  resp.Products.TotalCount,
		Items:       items,
		ObservedAt:  observed,
		SourceURL:   s.client.BaseURL() + "/",
	}, nil
}

// GetProduct returns full product details, optionally enriched with stock at
// one store.
func (s *Service) GetProduct(ctx context.Context, p GetProductParams) (GetProductOutput, error) {
	erp := strings.TrimSpace(p.ERPItemNo)
	if erp == "" {
		return GetProductOutput{}, errors.New("erp_item_no is required")
	}
	raw, err := cachedValue(s, "product:"+erp, s.cfg.ProductTTL, func() (*jemogfix.RawProduct, error) {
		return s.client.SearchProduct(ctx, erp)
	})
	if err != nil {
		return GetProductOutput{}, err
	}

	observed := s.observedAt()
	prod := raw.ToProduct(s.client.BaseURL(), observed)

	page, pageErr := s.productPageDetails(ctx, erp, raw.URL)
	if pageErr == nil && page != nil {
		applyPageDetails(&prod, page)
	}

	out := GetProductOutput{Product: prod, ObservedAt: observed}
	if p.StoreNumber > 0 {
		out.StoreNumber = p.StoreNumber
		if lines, err := s.storeStockLines(ctx, prod.ERPGroupNo, prod.ERPItemNo, []int{p.StoreNumber}); err == nil {
			filtered := make([]jemogfix.StockLine, 0, 1)
			for _, l := range lines {
				if l.Channel == "store" && l.StoreNumber == p.StoreNumber {
					filtered = append(filtered, l)
				}
			}
			out.StoreStock = filtered
		}
	}
	return out, nil
}

func (s *Service) productPageDetails(ctx context.Context, erp, urlPath string) (*jemogfix.RawProductPage, error) {
	if urlPath == "" {
		return nil, errors.New("product has no page URL")
	}
	return cachedValue(s, "productpage:"+erp, s.cfg.ProductTTL, func() (*jemogfix.RawProductPage, error) {
		page, err := s.client.Page(ctx, urlPath)
		if err != nil {
			return nil, err
		}
		data, ok := parser.FindStateData(page, func(raw json.RawMessage) bool {
			return bytes.Contains(raw, []byte(`"erpItemNo"`)) &&
				bytes.Contains(raw, []byte(`"description"`)) &&
				bytes.Contains(raw, []byte(`"brandTitle"`)) &&
				bytes.Contains(raw, []byte(`"images"`))
		})
		if !ok {
			return nil, errors.New("product state block not found")
		}
		var rp jemogfix.RawProductPage
		if err := json.Unmarshal(data, &rp); err != nil {
			return nil, fmt.Errorf("decode product page state: %w", err)
		}
		return &rp, nil
	})
}

func applyPageDetails(p *jemogfix.Product, page *jemogfix.RawProductPage) {
	if page.Description != "" {
		p.Description = truncateRunes(parser.StripHTML(page.Description), 3000)
	}
	if page.BrandTitle != "" {
		p.Brand = page.BrandTitle
	}
	if cats := jemogfix.ParseCategoryString(page.Categories); len(cats) > 0 {
		p.Categories = cats
	}
	if len(page.Images) > 0 && page.Images[0].Image != "" {
		p.ImageURL = page.Images[0].Image
	}
	if p.ImageURL == "" && page.PrimaryImageURL != "" {
		p.ImageURL = page.PrimaryImageURL
	}
	p.ClickAndCollect = page.IsClickAndCollectActivated
	if page.IsAllowedInBasket {
		p.AllowedInBasket = true
	}
	if p.DeliveryTime == "" {
		p.DeliveryTime = page.DeliveryTime
	}
	if p.DeliveryType == "" {
		p.DeliveryType = page.DeliveryType
	}
	if p.ERPGroupNo == "" {
		p.ERPGroupNo = page.ERPGroupNo
	}
	if p.Title == "" && page.Title != "" {
		p.Title = page.Title
	}
}

// ListCategories returns the category hierarchy parsed from the site's mega
// menu.
func (s *Service) ListCategories(ctx context.Context) (ListCategoriesOutput, error) {
	cats, err := cachedValue(s, "categories:menu", s.cfg.CategoryTTL, func() ([]parser.Category, error) {
		page, err := s.client.Page(ctx, "/")
		if err != nil {
			return nil, err
		}
		parsed := parser.ParseCategories(page)
		if len(parsed) == 0 {
			return nil, errors.New("no categories found in site menu")
		}
		return parsed, nil
	})
	if err != nil {
		return ListCategoriesOutput{}, err
	}
	tree := buildCategoryTree(cats, s.client.BaseURL())
	return ListCategoriesOutput{
		Categories: tree,
		Count:      CountCategories(tree),
		ObservedAt: s.observedAt(),
	}, nil
}

// BrowseCategory lists products in a category via
// POST /api/search/ProductsByCategoryAndFilters/.
func (s *Service) BrowseCategory(ctx context.Context, p BrowseCategoryParams) (BrowseCategoryOutput, error) {
	cidStr := strings.TrimSpace(p.CategoryID)
	if cidStr == "" {
		return BrowseCategoryOutput{}, errors.New("category_id is required")
	}
	cid, err := strconv.Atoi(cidStr)
	if err != nil {
		return BrowseCategoryOutput{}, fmt.Errorf("category_id must be numeric, got %q", p.CategoryID)
	}
	store := effectiveStore(p.StoreNumber, s.cfg.DefaultStore)
	page := p.Page
	if page < 1 {
		page = 1
	}
	limit := clampLimit(p.Limit, 10, 50)
	sortKey, err := parseSort(p.Sort)
	if err != nil {
		return BrowseCategoryOutput{}, err
	}
	req := jemogfix.CategoryProductsRequest{
		CategoryNumber: cid,
		Language:       s.cfg.Language,
		Page:           page - 1,
		PageSize:       limit,
		StartIndex:     (page - 1) * limit,
		StoreNumber:    store,
		Sort:           sortKey,
		MinPrice:       p.MinPrice,
		MaxPrice:       p.MaxPrice,
	}
	key := "category:" + mustJSON(req)
	resp, err := cachedValue(s, key, s.cfg.SearchTTL, func() (*jemogfix.SearchProductsResponse, error) {
		return s.client.ProductsByCategory(ctx, req)
	})
	if err != nil {
		return BrowseCategoryOutput{}, err
	}
	observed := s.observedAt()
	items := make([]jemogfix.ProductSummary, 0, len(resp.Products.Items))
	for _, rp := range resp.Products.Items {
		items = append(items, rp.ToProduct(s.client.BaseURL(), observed).Summary())
	}
	return BrowseCategoryOutput{
		CategoryID:  cidStr,
		StoreNumber: store,
		Page:        page,
		PageSize:    limit,
		TotalCount:  resp.Products.TotalCount,
		Items:       items,
		ObservedAt:  observed,
		SourceURL:   s.client.BaseURL() + "/",
	}, nil
}

func summaryInStock(summary jemogfix.ProductSummary, store int) bool {
	if store > 0 {
		for _, l := range summary.Stocks {
			if l.Channel == "store" && l.StoreNumber == store {
				return l.InStock
			}
		}
		return false
	}
	for _, l := range summary.Stocks {
		if l.InStock {
			return true
		}
	}
	return false
}

func filterSummariesInStock(items []jemogfix.ProductSummary, store int) []jemogfix.ProductSummary {
	out := make([]jemogfix.ProductSummary, 0, len(items))
	for _, it := range items {
		if summaryInStock(it, store) {
			out = append(out, it)
		}
	}
	return out
}

func clampLimit(limit, def, max int) int {
	if limit <= 0 {
		return def
	}
	if limit > max {
		return max
	}
	return limit
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

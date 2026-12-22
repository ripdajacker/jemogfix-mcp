package jemogfix

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/jesenko/jemogfix-mcp/internal/httpclient"
)

// ErrNotFound is returned when a product lookup yields no product.
var ErrNotFound = errors.New("not found")

// Client wraps the jemogfix.dk JSON endpoints and public pages.
type Client struct {
	http     *httpclient.Client
	language int
}

// NewClient creates a new API client.
func NewClient(h *httpclient.Client, language int) *Client {
	if language == 0 {
		language = 1
	}
	return &Client{http: h, language: language}
}

// BaseURL returns the configured site base URL.
func (c *Client) BaseURL() string { return c.http.BaseURL() }

// SearchProductsRequest is the payload for /api/search/products/.
type SearchProductsRequest struct {
	Query           string   `json:"query"`
	Language        int      `json:"language"`
	Page            int      `json:"page"`
	PageSize        int      `json:"pageSize"`
	StartIndex      int      `json:"startIndex"`
	StoreNumber     int      `json:"storeNumber,omitempty"`
	Sort            int      `json:"sort,omitempty"`
	MinPrice        *float64 `json:"minPrice,omitempty"`
	MaxPrice        *float64 `json:"maxPrice,omitempty"`
	CategoryNumbers []string `json:"categoryNumbers,omitempty"`
	SoldIn          string   `json:"soldIn,omitempty"`
}

// CategoryProductsRequest is the payload for
// /api/search/ProductsByCategoryAndFilters/.
type CategoryProductsRequest struct {
	CategoryNumber int      `json:"categoryNumber"`
	Language       int      `json:"language"`
	Page           int      `json:"page"`
	PageSize       int      `json:"pageSize"`
	StartIndex     int      `json:"startIndex"`
	StoreNumber    int      `json:"storeNumber,omitempty"`
	Sort           int      `json:"sort,omitempty"`
	MinPrice       *float64 `json:"minPrice,omitempty"`
	MaxPrice       *float64 `json:"maxPrice,omitempty"`
}

// SearchProducts calls POST /api/search/products/.
func (c *Client) SearchProducts(ctx context.Context, req SearchProductsRequest) (*SearchProductsResponse, error) {
	if req.Language == 0 {
		req.Language = c.language
	}
	var resp SearchProductsResponse
	if err := c.http.PostJSON(ctx, "/api/search/products/", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ProductsByCategory calls POST /api/search/ProductsByCategoryAndFilters/.
func (c *Client) ProductsByCategory(ctx context.Context, req CategoryProductsRequest) (*SearchProductsResponse, error) {
	if req.Language == 0 {
		req.Language = c.language
	}
	var resp SearchProductsResponse
	if err := c.http.PostJSON(ctx, "/api/search/ProductsByCategoryAndFilters/", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SearchProduct looks up a single product by ERP item number via
// POST /api/search/product/.
func (c *Client) SearchProduct(ctx context.Context, erpNumber string) (*RawProduct, error) {
	body := map[string]any{
		"language":  c.language,
		"erpNumber": strings.TrimSpace(erpNumber),
	}
	var p RawProduct
	if err := c.http.PostJSON(ctx, "/api/search/product/", body, &p); err != nil {
		return nil, err
	}
	if p.ERPItemNo == "" && p.Title == "" {
		return nil, fmt.Errorf("product %q: %w", erpNumber, ErrNotFound)
	}
	return &p, nil
}

// Autosuggest calls POST /api/search/autosuggest/.
func (c *Client) Autosuggest(ctx context.Context, query string, storeNumber int) (*AutosuggestResponse, error) {
	body := map[string]any{
		"query":       query,
		"language":    c.language,
		"page":        0,
		"pageSize":    4,
		"storeNumber": storeNumber,
	}
	var resp AutosuggestResponse
	if err := c.http.PostJSON(ctx, "/api/search/autosuggest/", body, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetStockForProduct calls POST /api/stock/product/ for one item and a set of
// store numbers. The response includes physical store stock (with shelf
// location) plus online channel entries where available.
func (c *Client) GetStockForProduct(ctx context.Context, erpGroupNo, erpItemNo string, storeNumbers []int) ([]RawStock, error) {
	body := map[string]any{
		"erpGroupNo":          erpGroupNo,
		"erpItemNo":           erpItemNo,
		"language":            c.language,
		"aspect4StoreNumbers": storeNumbers,
	}
	var resp StockProductResponse
	if err := c.http.PostJSON(ctx, "/api/stock/product/", body, &resp); err != nil {
		return nil, err
	}
	if !resp.Success {
		return nil, fmt.Errorf("stock lookup failed for item %s", erpItemNo)
	}
	return resp.Stocks, nil
}

// GetStoreInfos calls GET /api/store/GetStoreInfos for the given store numbers.
func (c *Client) GetStoreInfos(ctx context.Context, storeNumbers []int) ([]RawStoreInfo, error) {
	if len(storeNumbers) == 0 {
		return nil, nil
	}
	parts := make([]string, 0, len(storeNumbers))
	for _, n := range storeNumbers {
		parts = append(parts, strconv.Itoa(n))
	}
	q := url.Values{}
	q.Set("aspect4StoreNumbers", strings.Join(parts, ","))
	var infos []RawStoreInfo
	if err := c.http.GetJSON(ctx, "/api/store/GetStoreInfos", q, &infos); err != nil {
		return nil, err
	}
	return infos, nil
}

// GetStoreSchedule calls GET /api/schedules/GetStoreSchedule?storeId=N.
func (c *Client) GetStoreSchedule(ctx context.Context, storeNumber int) (*ScheduleResponse, error) {
	q := url.Values{}
	q.Set("storeId", strconv.Itoa(storeNumber))
	var resp ScheduleResponse
	if err := c.http.GetJSON(ctx, "/api/schedules/GetStoreSchedule", q, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// Page fetches a public HTML page by path (e.g. "/butikker-og-aabningstider/").
func (c *Client) Page(ctx context.Context, path string) ([]byte, error) {
	return c.http.GetHTML(ctx, path)
}

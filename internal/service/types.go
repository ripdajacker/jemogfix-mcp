package service

import "github.com/jesenko/jemogfix-mcp/internal/jemogfix"

// CategoryNode is a category in the site's hierarchy.
type CategoryNode struct {
	ID       string         `json:"id"`
	Slug     string         `json:"slug"`
	Name     string         `json:"name"`
	URL      string         `json:"url"`
	Children []CategoryNode `json:"children,omitempty"`
}

// SearchProductsParams are inputs for product search.
type SearchProductsParams struct {
	Query       string
	CategoryID  string
	StoreNumber int
	InStockOnly bool
	MinPrice    *float64
	MaxPrice    *float64
	Sort        string
	Page        int // 1-based
	Limit       int
}

// SearchProductsOutput is the tool result for product search.
type SearchProductsOutput struct {
	Query       string                    `json:"query,omitempty"`
	CategoryID  string                    `json:"category_id,omitempty"`
	StoreNumber int                       `json:"store_number,omitempty"`
	InStockOnly bool                      `json:"in_stock_only,omitempty"`
	Page        int                       `json:"page"`
	PageSize    int                       `json:"page_size"`
	TotalCount  int                       `json:"total_count"`
	Items       []jemogfix.ProductSummary `json:"items"`
	ObservedAt  string                    `json:"observed_at"`
	SourceURL   string                    `json:"source_url"`
}

// GetProductParams are inputs for product details.
type GetProductParams struct {
	ERPItemNo   string
	StoreNumber int
}

// GetProductOutput is the tool result for product details.
type GetProductOutput struct {
	Product     jemogfix.Product     `json:"product"`
	StoreNumber int                  `json:"store_number,omitempty"`
	StoreStock  []jemogfix.StockLine `json:"store_stock,omitempty"`
	ObservedAt  string               `json:"observed_at"`
}

// ListCategoriesOutput is the result of listing categories.
type ListCategoriesOutput struct {
	Categories []CategoryNode `json:"categories"`
	Count      int            `json:"count"`
	ObservedAt string         `json:"observed_at"`
}

// BrowseCategoryParams are inputs for category browsing.
type BrowseCategoryParams struct {
	CategoryID  string
	StoreNumber int
	MinPrice    *float64
	MaxPrice    *float64
	Sort        string
	Page        int // 1-based
	Limit       int
}

// BrowseCategoryOutput is the result of browsing a category.
type BrowseCategoryOutput struct {
	CategoryID  string                    `json:"category_id"`
	StoreNumber int                       `json:"store_number,omitempty"`
	Page        int                       `json:"page"`
	PageSize    int                       `json:"page_size"`
	TotalCount  int                       `json:"total_count"`
	Items       []jemogfix.ProductSummary `json:"items"`
	ObservedAt  string                    `json:"observed_at"`
	SourceURL   string                    `json:"source_url"`
}

// StockItemRef identifies one product to stock-check.
type StockItemRef struct {
	ERPItemNo  string
	ERPGroupNo string
	Quantity   int
}

// CheckStockParams are inputs for stock checks.
type CheckStockParams struct {
	Items               []StockItemRef
	StoreNumber         int
	Near                string
	Latitude            *float64
	Longitude           *float64
	RadiusKm            *float64
	MaxStores           int
	IncludeAlternatives bool
}

// StoreRef is a short store reference used in stock results.
type StoreRef struct {
	StoreNumber int    `json:"store_number"`
	Name        string `json:"name,omitempty"`
	Address     string `json:"address,omitempty"`
	ZipCode     string `json:"zip_code,omitempty"`
	City        string `json:"city,omitempty"`
}

// StoreStockResult is a stock result for one product at one store.
type StoreStockResult struct {
	StoreNumber    int      `json:"store_number"`
	StoreName      string   `json:"store_name,omitempty"`
	DistanceKm     *float64 `json:"distance_km,omitempty"`
	InStock        bool     `json:"in_stock"`
	Amount         int      `json:"amount"`
	StatusCode     string   `json:"status_code,omitempty"`
	Section        int      `json:"section,omitempty"`
	Bookcase       int      `json:"bookcase,omitempty"`
	Shelf          string   `json:"shelf,omitempty"`
	LastUpdatedUTC string   `json:"last_updated_utc,omitempty"`
}

// StockItemResult is the stock-check result for one product.
type StockItemResult struct {
	ERPItemNo    string             `json:"erp_item_no"`
	ERPGroupNo   string             `json:"erp_group_no"`
	Title        string             `json:"title,omitempty"`
	URL          string             `json:"url,omitempty"`
	Quantity     int                `json:"quantity,omitempty"`
	Sufficient   bool               `json:"sufficient"`
	Results      []StoreStockResult `json:"results"`
	Alternatives []StoreStockResult `json:"alternatives,omitempty"`
}

// CheckStockOutput is the tool result for stock checks.
type CheckStockOutput struct {
	Stores     []StoreRef        `json:"stores"`
	Items      []StockItemResult `json:"items"`
	ObservedAt string            `json:"observed_at"`
}

// FindStoresParams are inputs for store lookup.
type FindStoresParams struct {
	Query        string
	Latitude     *float64
	Longitude    *float64
	Limit        int
	IncludeHours bool
}

// StoreResult is a store returned by find_stores.
type StoreResult struct {
	StoreNumber int      `json:"store_number,omitempty"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Address     string   `json:"address,omitempty"`
	ZipCode     string   `json:"zip_code,omitempty"`
	City        string   `json:"city,omitempty"`
	Phone       string   `json:"phone,omitempty"`
	Latitude    float64  `json:"latitude,omitempty"`
	Longitude   float64  `json:"longitude,omitempty"`
	DriveIn     bool     `json:"drive_in"`
	CityStore   bool     `json:"city_store"`
	URL         string   `json:"url"`
	MapURL      string   `json:"map_url,omitempty"`
	DistanceKm  *float64 `json:"distance_km,omitempty"`
	TodayHours  string   `json:"today_hours,omitempty"`
	IsOpenNow   *bool    `json:"is_open_now,omitempty"`
}

// FindStoresOutput is the tool result for store lookup.
type FindStoresOutput struct {
	Stores     []StoreResult `json:"stores"`
	ObservedAt string        `json:"observed_at"`
}

// GetStoreHoursParams are inputs for store opening hours.
type GetStoreHoursParams struct {
	Store string // numeric store number or store slug
}

// DayHours is one regular opening-hours entry.
type DayHours struct {
	Day     string `json:"day"`
	DayEnum int    `json:"day_enum"`
	Opens   string `json:"opens,omitempty"`
	Closes  string `json:"closes,omitempty"`
	Closed  bool   `json:"closed"`
}

// SpecialHours is one special/holiday opening-hours entry.
type SpecialHours struct {
	Label  string `json:"label"`
	Opens  string `json:"opens,omitempty"`
	Closes string `json:"closes,omitempty"`
	Closed bool   `json:"closed"`
}

// GetStoreHoursOutput is the tool result for store opening hours.
type GetStoreHoursOutput struct {
	StoreNumber int            `json:"store_number"`
	Slug        string         `json:"slug,omitempty"`
	Name        string         `json:"name,omitempty"`
	General     []DayHours     `json:"general_hours"`
	Special     []SpecialHours `json:"special_hours,omitempty"`
	TodayHours  string         `json:"today_hours,omitempty"`
	IsOpenNow   *bool          `json:"is_open_now,omitempty"`
	ObservedAt  string         `json:"observed_at"`
}

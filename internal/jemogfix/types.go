package jemogfix

import (
	"fmt"
	"strconv"
	"strings"
)

// ---- Raw API payloads ----

// RawPrice mirrors the price object returned by jemogfix.dk endpoints.
type RawPrice struct {
	PreviousPriceShow                bool    `json:"previousPriceShow"`
	PreviousPriceInclVatFormatted    string  `json:"previousPriceInclVatFormatted"`
	PriceInclVatFormatted            string  `json:"priceInclVatFormatted"`
	PriceUnitText                    string  `json:"priceUnitText"`
	PriceInclVatRichFormatted        string  `json:"priceInclVatRichFormatted"`
	HandlingPriceInclVat             float64 `json:"handlingPriceInclVat"`
	UnitPriceInclVat                 float64 `json:"unitPriceInclVat"`
	IsPriceCampaignEnabled           bool    `json:"isPriceCampaignEnabled"`
	CampaignEndDate                  string  `json:"campaignEndDate"`
	CampaignLowestPrice              any     `json:"campaignLowestPrice"`
	MultiPricesShow                  bool    `json:"multiPricesShow"`
	MultiPriceInclVatFormatted       string  `json:"multiPriceInclVatFormatted"`
	MultiPriceUnitText               string  `json:"multiPriceUnitText"`
	AlternativePriceShow             bool    `json:"alternativePriceShow"`
	AlternativePriceInclVatFormatted string  `json:"alternativePriceInclVatFormatted"`
	AlternativePriceUnitText         string  `json:"alternativePriceUnitText"`
}

// RawStock mirrors a stock entry from the product/search/stock endpoints.
type RawStock struct {
	Type               int    `json:"type"`
	StatusCode         string `json:"statusCode"`
	StoreNumber        int    `json:"storeNumber"`
	Section            int    `json:"section"`
	Bookcase           int    `json:"bookcase"`
	Amount             int    `json:"amount"`
	UseRealtimeStock   bool   `json:"useRealtimeStock"`
	LastUpdatedDateUTC string `json:"lastUpdatedDateUtc"`
	IsFastRunner       bool   `json:"isFastRunner"`
}

// RawProduct mirrors product objects from /api/search/product/ and
// /api/search/products/.
type RawProduct struct {
	Stocks               map[string]RawStock `json:"stocks"`
	Documents            []map[string]any    `json:"documents"`
	ProductID            string              `json:"productId"`
	Language             int                 `json:"language"`
	Title                string              `json:"title"`
	TitleOverview        string              `json:"titleOverview"`
	PrimaryImageURL      string              `json:"primaryImageUrl"`
	PrimaryImageThumbURL string              `json:"primaryImageThumbUrl"`
	URL                  string              `json:"url"`
	ERPItemNo            string              `json:"erpItemNo"`
	ERPItemGroup         string              `json:"erpItemGroup"`
	ERPGroupNo           string              `json:"erpGroupNo"`
	VariantGroupID       int                 `json:"variantGroupId"`
	DescriptionOverview  string              `json:"descriptionOverview"`
	Price                RawPrice            `json:"price"`
	Teaser               string              `json:"teaser"`
	UseRealtimeStock     bool                `json:"useRealtimeStock"`
	DeliveryType         string              `json:"deliveryType"`
	DeliveryTime         string              `json:"deliveryTime"`
	IsAllowedInBasket    bool                `json:"isAllowedInBasket"`
	FreeFreightType      int                 `json:"freeFreightType"`
}

// RawProductPage mirrors the embedded page state on a product detail page.
type RawProductPage struct {
	ERPItemNo                  string     `json:"erpItemNo"`
	ERPGroupNo                 string     `json:"erpGroupNo"`
	ProductID                  string     `json:"productId"`
	Title                      string     `json:"title"`
	TitleOverview              string     `json:"titleOverview"`
	URL                        string     `json:"url"`
	Description                string     `json:"description"`
	DescriptionOverview        string     `json:"descriptionOverview"`
	BrandTitle                 string     `json:"brandTitle"`
	Categories                 string     `json:"categories"`
	Images                     []RawImage `json:"images"`
	Teaser                     string     `json:"teaser"`
	DeliveryType               string     `json:"deliveryType"`
	DeliveryTime               string     `json:"deliveryTime"`
	IsAllowedInBasket          bool       `json:"isAllowedInBasket"`
	IsClickAndCollectActivated bool       `json:"isClickAndCollectActivated"`
	VariantGroupID             int        `json:"variantGroupId"`
	PrimaryImageURL            string     `json:"primaryImageUrl"`
	PrimaryImageThumbURL       string     `json:"primaryImageThumbUrl"`
}

// RawImage is an image entry from a product page state block.
type RawImage struct {
	Index           int    `json:"index"`
	Thumbnail       string `json:"thumbnail"`
	Image           string `json:"image"`
	FullscreenImage string `json:"fullscreenImage"`
}

// RawStoreInfo mirrors entries returned by /api/store/GetStoreInfos.
type RawStoreInfo struct {
	Phone         string `json:"phone"`
	StoreID       int    `json:"storeId"`
	Aspect4Number int    `json:"aspect4Number"`
	StoreURL      string `json:"storeUrl"`
	DriveIn       bool   `json:"driveIn"`
	CityStore     bool   `json:"cityStore"`
	Position      struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"position"`
	Title   string `json:"title"`
	Address string `json:"address"`
	ZipCode string `json:"zipCode"`
	City    string `json:"city"`
}

// ---- Domain models used in tool outputs ----

// Price is a normalized price in DKK including VAT.
type Price struct {
	AmountInclVAT     float64 `json:"amount_incl_vat"`
	Formatted         string  `json:"formatted"`
	Currency          string  `json:"currency"`
	Unit              string  `json:"unit,omitempty"`
	PreviousFormatted string  `json:"previous_formatted,omitempty"`
	Campaign          bool    `json:"campaign,omitempty"`
	CampaignEndDate   string  `json:"campaign_end_date,omitempty"`
}

// StockLine describes stock at a channel/store.
type StockLine struct {
	Channel        string `json:"channel"`
	StoreNumber    int    `json:"store_number,omitempty"`
	Amount         int    `json:"amount"`
	InStock        bool   `json:"in_stock"`
	StatusCode     string `json:"status_code,omitempty"`
	Section        int    `json:"section,omitempty"`
	Bookcase       int    `json:"bookcase,omitempty"`
	Shelf          string `json:"shelf,omitempty"`
	LastUpdatedUTC string `json:"last_updated_utc,omitempty"`
}

// CategoryRef is a category reference attached to a product.
type CategoryRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Document is a product document/manual reference.
type Document struct {
	Title string `json:"title,omitempty"`
	Type  string `json:"type,omitempty"`
	URL   string `json:"url,omitempty"`
}

// Product is the normalized product model.
type Product struct {
	ERPItemNo       string        `json:"erp_item_no"`
	ERPGroupNo      string        `json:"erp_group_no"`
	ProductID       string        `json:"product_id,omitempty"`
	Title           string        `json:"title"`
	URL             string        `json:"url"`
	Price           Price         `json:"price"`
	Brand           string        `json:"brand,omitempty"`
	Teaser          string        `json:"teaser,omitempty"`
	Description     string        `json:"description,omitempty"`
	Categories      []CategoryRef `json:"categories,omitempty"`
	ImageURL        string        `json:"image_url,omitempty"`
	DeliveryTime    string        `json:"delivery_time,omitempty"`
	DeliveryType    string        `json:"delivery_type,omitempty"`
	AllowedInBasket bool          `json:"allowed_in_basket"`
	VariantGroupID  int           `json:"variant_group_id,omitempty"`
	Documents       []Document    `json:"documents,omitempty"`
	Stocks          []StockLine   `json:"stocks,omitempty"`
	ClickAndCollect bool          `json:"click_and_collect,omitempty"`
	SourceURL       string        `json:"source_url"`
	ObservedAt      string        `json:"observed_at"`
}

// ProductSummary is a compact product representation for list results.
type ProductSummary struct {
	ERPItemNo  string      `json:"erp_item_no"`
	ERPGroupNo string      `json:"erp_group_no"`
	Title      string      `json:"title"`
	URL        string      `json:"url"`
	Price      Price       `json:"price"`
	Teaser     string      `json:"teaser,omitempty"`
	ImageURL   string      `json:"image_url,omitempty"`
	Stocks     []StockLine `json:"stocks,omitempty"`
}

// Summary converts a Product into a compact ProductSummary.
func (p Product) Summary() ProductSummary {
	return ProductSummary{
		ERPItemNo:  p.ERPItemNo,
		ERPGroupNo: p.ERPGroupNo,
		Title:      p.Title,
		URL:        p.URL,
		Price:      p.Price,
		Teaser:     p.Teaser,
		ImageURL:   p.ImageURL,
		Stocks:     p.Stocks,
	}
}

// ---- Conversions ----

// ToPrice normalizes a raw price object.
func (p RawPrice) ToPrice() Price {
	amount := p.HandlingPriceInclVat
	if amount == 0 {
		if f, err := strconv.ParseFloat(strings.ReplaceAll(p.PriceInclVatRichFormatted, ",", "."), 64); err == nil {
			amount = f
		}
	}
	out := Price{
		AmountInclVAT: amount,
		Formatted:     p.PriceInclVatFormatted,
		Currency:      "DKK",
		Unit:          p.PriceUnitText,
	}
	if p.PreviousPriceShow {
		out.PreviousFormatted = p.PreviousPriceInclVatFormatted
	}
	if p.IsPriceCampaignEnabled {
		out.Campaign = true
		out.CampaignEndDate = p.CampaignEndDate
	}
	return out
}

// ChannelName maps a stock type code to a readable channel name.
func ChannelName(t int) string {
	switch t {
	case 40:
		return "store"
	case 30:
		return "webshop"
	case 50:
		return "supplier"
	default:
		return fmt.Sprintf("type_%d", t)
	}
}

// ToStockLine normalizes a raw stock entry.
func (s RawStock) ToStockLine() StockLine {
	line := StockLine{
		Channel:        ChannelName(s.Type),
		StoreNumber:    s.StoreNumber,
		Amount:         s.Amount,
		InStock:        s.Amount > 0,
		StatusCode:     s.StatusCode,
		Section:        s.Section,
		Bookcase:       s.Bookcase,
		LastUpdatedUTC: s.LastUpdatedDateUTC,
	}
	if s.Type == 40 && (s.Section > 0 || s.Bookcase > 0) {
		line.Shelf = fmt.Sprintf("Sektion %d, Reol %d", s.Section, s.Bookcase)
	}
	return line
}

// StocksToLines converts the stocks map into a deterministic slice (store
// entries sorted by store number first, then other channels).
func StocksToLines(stocks map[string]RawStock) []StockLine {
	if len(stocks) == 0 {
		return nil
	}
	var storeLines, otherLines []StockLine
	for _, s := range stocks {
		line := s.ToStockLine()
		if s.Type == 40 {
			storeLines = append(storeLines, line)
		} else {
			otherLines = append(otherLines, line)
		}
	}
	sortStockLines(storeLines)
	sortStockLines(otherLines)
	return append(storeLines, otherLines...)
}

func sortStockLines(lines []StockLine) {
	for i := 1; i < len(lines); i++ {
		for j := i; j > 0; j-- {
			a, b := lines[j-1], lines[j]
			if a.StoreNumber < b.StoreNumber || (a.StoreNumber == b.StoreNumber && a.Channel <= b.Channel) {
				break
			}
			lines[j-1], lines[j] = b, a
		}
	}
}

// ParseCategoryString parses "14#Byggevarer;1404#Gulv...;140809#Skruer".
func ParseCategoryString(s string) []CategoryRef {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ";")
	seen := make(map[string]bool, len(parts))
	out := make([]CategoryRef, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, name, _ := strings.Cut(part, "#")
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, CategoryRef{ID: id, Name: strings.TrimSpace(name)})
	}
	return out
}

// ConvertDocuments converts raw document maps into Document entries.
func ConvertDocuments(raw []map[string]any) []Document {
	if len(raw) == 0 {
		return nil
	}
	out := make([]Document, 0, len(raw))
	for _, m := range raw {
		doc := Document{
			Title: firstString(m, "title", "name", "documentTitle", "heading"),
			Type:  firstString(m, "type", "documentType", "documentTypeName", "category"),
			URL:   firstString(m, "url", "fileUrl", "documentUrl", "link", "path"),
		}
		if doc.Title == "" && doc.Type == "" && doc.URL == "" {
			continue
		}
		out = append(out, doc)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// ToProduct normalizes a RawProduct into a Product.
func (r RawProduct) ToProduct(baseURL, observedAt string) Product {
	title := r.Title
	if title == "" {
		title = r.TitleOverview
	}
	url := r.URL
	if strings.HasPrefix(url, "/") {
		url = strings.TrimRight(baseURL, "/") + url
	}
	group := r.ERPGroupNo
	if group == "" {
		group = r.ERPItemGroup
	}
	p := Product{
		ERPItemNo:       r.ERPItemNo,
		ERPGroupNo:      group,
		ProductID:       r.ProductID,
		Title:           title,
		URL:             url,
		Price:           r.Price.ToPrice(),
		Teaser:          strings.TrimSpace(r.DescriptionOverview),
		Description:     strings.TrimSpace(r.DescriptionOverview),
		ImageURL:        r.PrimaryImageURL,
		DeliveryTime:    r.DeliveryTime,
		DeliveryType:    r.DeliveryType,
		AllowedInBasket: r.IsAllowedInBasket,
		VariantGroupID:  r.VariantGroupID,
		Documents:       ConvertDocuments(r.Documents),
		Stocks:          StocksToLines(r.Stocks),
		SourceURL:       url,
		ObservedAt:      observedAt,
	}
	if p.Teaser == "" {
		p.Teaser = strings.TrimSpace(r.Teaser)
	}
	return p
}

// ScheduleTime is an hour/minute pair in a store schedule.
type ScheduleTime struct {
	Hours   int `json:"hours"`
	Minutes int `json:"minutes"`
}

// ScheduleDay is one schedule entry (regular or special).
type ScheduleDay struct {
	DayEnum          int          `json:"dayEnum"`
	OpeningAt        ScheduleTime `json:"openingAt"`
	ClosingAt        ScheduleTime `json:"closingAt"`
	IsClosedWholeDay bool         `json:"isClosedWholeDay"`
	DayHeading       string       `json:"dayHeading"`
}

// ScheduleGroup is a group of schedule days.
type ScheduleGroup struct {
	Schedules       []ScheduleDay `json:"schedules"`
	ScheduleHeading string        `json:"scheduleHeading"`
}

// ScheduleResponse mirrors /api/schedules/GetStoreSchedule.
type ScheduleResponse struct {
	GeneralOpeningHours ScheduleGroup `json:"generalOpeningHours"`
	SpecialOpeningHours ScheduleGroup `json:"specialOpeningHours"`
	ServerTime          string        `json:"serverTime"`
	TodayCalcSchedule   *ScheduleDay  `json:"todayCalcSchedule"`
	NextDayCalcSchedule *ScheduleDay  `json:"nextDayCalcSchedule"`
	IsStoreVisible      bool          `json:"isStoreVisible"`
}

// SearchProductsResponse is the response from search/category endpoints.
type SearchProductsResponse struct {
	Products struct {
		Items      []RawProduct `json:"items"`
		TotalCount int          `json:"totalCount"`
	} `json:"products"`
	Categories []map[string]any `json:"categories"`
}

// AutosuggestResponse is the response from /api/search/autosuggest/.
type AutosuggestResponse struct {
	Products   []RawProduct     `json:"products"`
	Categories []map[string]any `json:"categories"`
	Brands     []map[string]any `json:"brands"`
	Contents   []map[string]any `json:"contents"`
	Documents  []map[string]any `json:"documents"`
}

// StockProductResponse is the response from /api/stock/product/.
type StockProductResponse struct {
	Success bool       `json:"success"`
	Stocks  []RawStock `json:"stocks"`
}

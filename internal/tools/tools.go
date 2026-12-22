package tools

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jesenko/jemogfix-mcp/internal/service"
)

// Register adds all Phase 1 tools to the MCP server.
func Register(server *mcp.Server, svc *service.Service) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(true)}

	// ---- search_products ----
	mcp.AddTool(server, &mcp.Tool{
		Name: "search_products",
		Description: "Search jemogfix.dk products (Danish: søg varer, find produkter). " +
			"Returns item numbers (erp_item_no), prices in DKK incl. VAT, product URLs and stock at an optional store. " +
			"Use for queries like 'skruer', 'gipsplader', 'maling' or 'havefliser'.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchProductsInput) (*mcp.CallToolResult, service.SearchProductsOutput, error) {
		out, err := svc.SearchProducts(ctx, service.SearchProductsParams{
			Query:       in.Query,
			CategoryID:  in.CategoryID,
			StoreNumber: derefInt(in.Store),
			InStockOnly: in.InStockOnly,
			MinPrice:    in.MinPrice,
			MaxPrice:    in.MaxPrice,
			Sort:        in.Sort,
			Page:        derefInt(in.Page),
			Limit:       derefInt(in.Limit),
		})
		return nil, out, err
	})

	// ---- get_product ----
	mcp.AddTool(server, &mcp.Tool{
		Name: "get_product",
		Description: "Get full details for one jem & fix product by item number (Danish: hent produkt, varedetaljer). " +
			"Returns title, price incl. VAT, brand, description, categories, documents, delivery info and product URL; " +
			"optionally adds live stock and shelf location for a store.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getProductInput) (*mcp.CallToolResult, service.GetProductOutput, error) {
		out, err := svc.GetProduct(ctx, service.GetProductParams{
			ERPItemNo:   in.ERPItemNo,
			StoreNumber: derefInt(in.Store),
		})
		return nil, out, err
	})

	// ---- list_categories ----
	mcp.AddTool(server, &mcp.Tool{
		Name: "list_categories",
		Description: "List jemogfix.dk categories as a tree (Danish: kategorier, varegrupper) with numeric IDs and URLs. " +
			"Use an ID with browse_category or search_products.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listCategoriesInput) (*mcp.CallToolResult, any, error) {
		out, err := svc.ListCategories(ctx)
		if err != nil {
			return nil, nil, err
		}
		nodes, ok := service.FindSubtree(out.Categories, in.ParentID)
		if !ok {
			return nil, nil, fmt.Errorf("category %q not found; call list_categories without parent_id to see valid IDs", in.ParentID)
		}
		depth := 2
		if in.Depth != nil {
			depth = *in.Depth
		}
		nodes = service.TrimCategories(nodes, depth)
		out.Categories = nodes
		out.Count = service.CountCategories(nodes)
		// The output type is `any` because the category tree is recursive;
		// generating a JSON schema for CategoryNode would hit a type cycle.
		return nil, out, nil
	})

	// ---- browse_category ----
	mcp.AddTool(server, &mcp.Tool{
		Name: "browse_category",
		Description: "Browse products in a jemogfix.dk category by numeric category ID (Danish: gennemse kategori). " +
			"Supports sorting, price filters, paging and optional store stock. Use list_categories to find IDs.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in browseCategoryInput) (*mcp.CallToolResult, service.BrowseCategoryOutput, error) {
		out, err := svc.BrowseCategory(ctx, service.BrowseCategoryParams{
			CategoryID:  in.CategoryID,
			StoreNumber: derefInt(in.Store),
			MinPrice:    in.MinPrice,
			MaxPrice:    in.MaxPrice,
			Sort:        in.Sort,
			Page:        derefInt(in.Page),
			Limit:       derefInt(in.Limit),
		})
		return nil, out, err
	})

	// ---- check_stock ----
	mcp.AddTool(server, &mcp.Tool{
		Name: "check_stock",
		Description: "Check live stock and shelf location (sektion/reol) for one or more products at a jem & fix store " +
			"(Danish: tjek lagerstatus, beholdning, findes varen i butikken). " +
			"Give a store number, or near (postal code/city) or latitude+longitude to check the nearest stores. " +
			"If out of stock at one store, nearby stores that have the item are suggested.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in checkStockInput) (*mcp.CallToolResult, service.CheckStockOutput, error) {
		items := make([]service.StockItemRef, 0, len(in.Items))
		for _, it := range in.Items {
			qty := derefInt(it.Quantity)
			if qty <= 0 {
				qty = 1
			}
			items = append(items, service.StockItemRef{
				ERPItemNo:  it.ERPItemNo,
				ERPGroupNo: it.ERPGroupNo,
				Quantity:   qty,
			})
		}
		includeAlternatives := true
		if in.IncludeAlternatives != nil {
			includeAlternatives = *in.IncludeAlternatives
		}
		out, err := svc.CheckStock(ctx, service.CheckStockParams{
			Items:               items,
			StoreNumber:         derefInt(in.Store),
			Near:                in.Near,
			Latitude:            in.Latitude,
			Longitude:           in.Longitude,
			RadiusKm:            in.RadiusKm,
			MaxStores:           derefInt(in.MaxStores),
			IncludeAlternatives: includeAlternatives,
		})
		return nil, out, err
	})

	// ---- find_stores ----
	mcp.AddTool(server, &mcp.Tool{
		Name: "find_stores",
		Description: "Find jem & fix stores by city, postal code, address or coordinates (Danish: find butik, åbningstider). " +
			"Returns store number, address, phone, drive-in/CITY flags, distance when coordinates are given, and today's hours/open-now status.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in findStoresInput) (*mcp.CallToolResult, service.FindStoresOutput, error) {
		includeHours := true
		if in.IncludeHours != nil {
			includeHours = *in.IncludeHours
		}
		out, err := svc.FindStores(ctx, service.FindStoresParams{
			Query:        in.Query,
			Latitude:     in.Latitude,
			Longitude:    in.Longitude,
			Limit:        derefInt(in.Limit),
			IncludeHours: includeHours,
		})
		return nil, out, err
	})

	// ---- get_store_hours ----
	mcp.AddTool(server, &mcp.Tool{
		Name: "get_store_hours",
		Description: "Get opening hours for a jem & fix store, including special/holiday hours (Danish: åbningstider, søndagsåbent, helligdage). " +
			"Pass a store number (e.g. '25') or store slug (e.g. 'vejle').",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getStoreHoursInput) (*mcp.CallToolResult, service.GetStoreHoursOutput, error) {
		out, err := svc.GetStoreHours(ctx, service.GetStoreHoursParams{Store: in.Store})
		return nil, out, err
	})
}

// ---- Input schemas ----

type searchProductsInput struct {
	Query       string   `json:"query,omitempty" jsonschema:"Search query in Danish or English, e.g. 'skruer', 'gipsplader' or 'havefliser'"`
	CategoryID  string   `json:"category_id,omitempty" jsonschema:"Optional numeric category ID to narrow results, e.g. '140809' for Skruer"`
	Store       *int     `json:"store,omitempty" jsonschema:"Optional store number (aspect4Number) for local stock, e.g. 25 for Vejle. Defaults to JEMOGFIX_DEFAULT_STORE"`
	InStockOnly bool     `json:"in_stock_only,omitempty" jsonschema:"Only return products in stock at the selected store (or any channel when no store is set)"`
	MinPrice    *float64 `json:"min_price,omitempty" jsonschema:"Minimum price in DKK incl. VAT"`
	MaxPrice    *float64 `json:"max_price,omitempty" jsonschema:"Maximum price in DKK incl. VAT"`
	Sort        string   `json:"sort,omitempty" jsonschema:"Sort order: relevance (default), price_asc, price_desc, name_asc, name_desc"`
	Page        *int     `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	Limit       *int     `json:"limit,omitempty" jsonschema:"Number of results to return (default 10, max 50)"`
}

type getProductInput struct {
	ERPItemNo string `json:"erp_item_no" jsonschema:"jem & fix item number (erpItemNo), e.g. '9066015'. Found in product URLs and search results."`
	Store     *int   `json:"store,omitempty" jsonschema:"Optional store number (aspect4Number) to include local stock and shelf location"`
}

type listCategoriesInput struct {
	ParentID string `json:"parent_id,omitempty" jsonschema:"Optional category ID to return only this subtree, e.g. '14'"`
	Depth    *int   `json:"depth,omitempty" jsonschema:"Tree depth to include (default 2; 0 = unlimited)"`
}

type browseCategoryInput struct {
	CategoryID string   `json:"category_id" jsonschema:"Numeric category ID, e.g. '140809' (use list_categories to find IDs)"`
	Store      *int     `json:"store,omitempty" jsonschema:"Optional store number (aspect4Number) for local stock"`
	MinPrice   *float64 `json:"min_price,omitempty" jsonschema:"Minimum price in DKK incl. VAT"`
	MaxPrice   *float64 `json:"max_price,omitempty" jsonschema:"Maximum price in DKK incl. VAT"`
	Sort       string   `json:"sort,omitempty" jsonschema:"Sort order: relevance (default), price_asc, price_desc, name_asc, name_desc"`
	Page       *int     `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	Limit      *int     `json:"limit,omitempty" jsonschema:"Number of results to return (default 10, max 50)"`
}

type stockItemInput struct {
	ERPItemNo  string `json:"erp_item_no" jsonschema:"jem & fix item number (erpItemNo)"`
	ERPGroupNo string `json:"erp_group_no,omitempty" jsonschema:"Optional item group number (erpGroupNo); resolved automatically when omitted"`
	Quantity   *int   `json:"quantity,omitempty" jsonschema:"Desired quantity (default 1)"`
}

type checkStockInput struct {
	Items               []stockItemInput `json:"items" jsonschema:"Products to check (at least one)"`
	Store               *int             `json:"store,omitempty" jsonschema:"Store number (aspect4Number) for a single-store check, e.g. 25 for Vejle"`
	Near                string           `json:"near,omitempty" jsonschema:"Postal code or city to check the nearest stores, e.g. '7120' or 'Vejle'"`
	Latitude            *float64         `json:"latitude,omitempty" jsonschema:"Latitude when searching near coordinates"`
	Longitude           *float64         `json:"longitude,omitempty" jsonschema:"Longitude when searching near coordinates"`
	RadiusKm            *float64         `json:"radius_km,omitempty" jsonschema:"Optional maximum distance in km when using near/latitude/longitude"`
	MaxStores           *int             `json:"max_stores,omitempty" jsonschema:"How many nearest stores to check in near mode (default 3, max 10)"`
	IncludeAlternatives *bool            `json:"include_alternatives,omitempty" jsonschema:"For a single-store check that is out of stock, also return nearby stores that have the item (default true)"`
}

type findStoresInput struct {
	Query        string   `json:"query,omitempty" jsonschema:"City, postal code, address or store name, e.g. 'Vejle' or '7120'"`
	Latitude     *float64 `json:"latitude,omitempty" jsonschema:"Latitude for nearest-store search"`
	Longitude    *float64 `json:"longitude,omitempty" jsonschema:"Longitude for nearest-store search"`
	Limit        *int     `json:"limit,omitempty" jsonschema:"Maximum stores to return (default 5, max 25)"`
	IncludeHours *bool    `json:"include_hours,omitempty" jsonschema:"Include today's opening hours and open-now status (default true)"`
}

type getStoreHoursInput struct {
	Store string `json:"store" jsonschema:"Store number (aspect4Number, e.g. '25') or store slug (e.g. 'vejle')"`
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func boolPtr(v bool) *bool { return &v }

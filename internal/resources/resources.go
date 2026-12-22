package resources

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jesenko/jemogfix-mcp/internal/service"
)

// Register adds resource templates for products and stores.
func Register(server *mcp.Server, svc *service.Service) {
	server.AddResourceTemplate(&mcp.ResourceTemplate{
		Name:        "product",
		Title:       "jem & fix product",
		Description: "Product details as JSON by item number (erpItemNo), e.g. jemogfix://product/9066015",
		MIMEType:    "application/json",
		URITemplate: "jemogfix://product/{erpItemNo}",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		id := strings.Trim(strings.TrimPrefix(req.Params.URI, "jemogfix://product/"), "/")
		if id == "" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		out, err := svc.GetProduct(ctx, service.GetProductParams{ERPItemNo: id})
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, out)
	})

	server.AddResourceTemplate(&mcp.ResourceTemplate{
		Name:        "store",
		Title:       "jem & fix store",
		Description: "Store details as JSON by store slug, e.g. jemogfix://store/vejle",
		MIMEType:    "application/json",
		URITemplate: "jemogfix://store/{slug}",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		slug := strings.Trim(strings.TrimPrefix(req.Params.URI, "jemogfix://store/"), "/")
		if slug == "" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		out, err := svc.StoreBySlug(ctx, slug)
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, out)
	})
}

func jsonResource(uri string, v any) (*mcp.ReadResourceResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{{
			URI:      uri,
			MIMEType: "application/json",
			Text:     string(b),
		}},
	}, nil
}

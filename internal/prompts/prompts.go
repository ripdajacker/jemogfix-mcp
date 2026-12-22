package prompts

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Register adds example prompt templates.
func Register(server *mcp.Server) {
	server.AddPrompt(&mcp.Prompt{
		Name:        "project-plan",
		Title:       "DIY project plan",
		Description: "Plan a DIY project with jem & fix products, prices and local stock.",
		Arguments: []*mcp.PromptArgument{
			{
				Name:        "project",
				Description: "The project to plan, e.g. 'bygge træterrasse på 20 m²' or 'opsætte gipsvæg'",
				Required:    true,
			},
			{
				Name:        "store",
				Description: "Optional store number (aspect4Number) or city/postal code for stock checks, e.g. '25' or 'Vejle'",
			},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		project := req.Params.Arguments["project"]
		store := req.Params.Arguments["store"]
		text := fmt.Sprintf(
			"Help me plan this DIY project with products from jem & fix (jemogfix.dk): %s.\n\n"+
				"Use the jemogfix tools: search_products to find matching products, get_product for details, "+
				"check_stock to verify stock and shelf location, and find_stores/get_store_hours for the store. "+
				"Present a shopping list with item numbers, quantities, prices in DKK incl. VAT, total, "+
				"product links, and stock status per item. Note that prices and stock can change.",
			project,
		)
		if store != "" {
			text += fmt.Sprintf("\n\nPreferred store / location for stock checks: %s.", store)
		}
		return &mcp.GetPromptResult{
			Description: "Plan a jem & fix DIY project",
			Messages: []*mcp.PromptMessage{{
				Role:    mcp.Role("user"),
				Content: &mcp.TextContent{Text: text},
			}},
		}, nil
	})
}

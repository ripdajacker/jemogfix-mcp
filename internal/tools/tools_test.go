package tools_test

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jesenko/jemogfix-mcp/internal/prompts"
	"github.com/jesenko/jemogfix-mcp/internal/resources"
	"github.com/jesenko/jemogfix-mcp/internal/service"
	"github.com/jesenko/jemogfix-mcp/internal/testutil"
	"github.com/jesenko/jemogfix-mcp/internal/tools"
)

func setupSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	fs := testutil.NewFixtureServer(t)
	svc := service.New(fs.Config())

	server := mcp.NewServer(&mcp.Implementation{Name: "jemogfix-mcp-test", Version: "test"}, nil)
	tools.Register(server, svc)
	resources.Register(server, svc)
	prompts.Register(server)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil {
		t.Fatal("nil tool result")
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}

func TestListTools(t *testing.T) {
	session := setupSession(t)
	res, err := session.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	want := []string{
		"search_products", "get_product", "list_categories",
		"browse_category", "check_stock", "find_stores", "get_store_hours",
	}
	got := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		got[tool.Name] = tool
		if tool.InputSchema == nil {
			t.Errorf("tool %s has nil input schema", tool.Name)
		}
	}
	for _, name := range want {
		if got[name] == nil {
			t.Errorf("missing tool %s", name)
		}
	}
	sp := got["search_products"]
	if sp == nil {
		t.Fatal("search_products tool not registered")
	}
	if !strings.Contains(sp.Description, "jemogfix.dk") {
		t.Errorf("search_products description missing site hint: %q", sp.Description)
	}
	if sp.Annotations == nil || !sp.Annotations.ReadOnlyHint {
		t.Errorf("search_products should be annotated read-only")
	}
}

func TestCallTools(t *testing.T) {
	session := setupSession(t)
	ctx := context.Background()

	// search_products
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_products",
		Arguments: map[string]any{"query": "skruer", "store": 25, "limit": 2},
	})
	if err != nil {
		t.Fatalf("CallTool search_products: %v", err)
	}
	if res.IsError {
		t.Fatalf("search_products returned error: %s", resultText(t, res))
	}
	text := resultText(t, res)
	if !strings.Contains(text, "9814257") && !strings.Contains(text, "Træskruer") {
		t.Errorf("unexpected search result text: %s", text[:min(len(text), 300)])
	}

	// get_product
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_product",
		Arguments: map[string]any{"erp_item_no": "9066015", "store": 25},
	})
	if err != nil {
		t.Fatalf("CallTool get_product: %v", err)
	}
	if res.IsError {
		t.Fatalf("get_product error: %s", resultText(t, res))
	}
	if text := resultText(t, res); !strings.Contains(text, "FibroTech") || !strings.Contains(text, "Sektion 21, Reol 422") {
		t.Errorf("get_product text missing expectations: %s", text[:min(len(text), 400)])
	}

	// browse_category
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "browse_category",
		Arguments: map[string]any{"category_id": "140809", "store": 25, "sort": "price_asc", "limit": 2},
	})
	if err != nil || res.IsError {
		t.Fatalf("browse_category error: %v / %s", err, resultText(t, res))
	}
	if text := resultText(t, res); !strings.Contains(text, "9040723") {
		t.Errorf("browse_category text missing first item: %s", text[:min(len(text), 300)])
	}

	// list_categories
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_categories",
		Arguments: map[string]any{"parent_id": "1408"},
	})
	if err != nil || res.IsError {
		t.Fatalf("list_categories error: %v / %s", err, resultText(t, res))
	}
	if text := resultText(t, res); !strings.Contains(text, "140809") || !strings.Contains(text, "Skruer") {
		t.Errorf("list_categories text missing 140809: %s", text[:min(len(text), 300)])
	}

	// check_stock
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "check_stock",
		Arguments: map[string]any{
			"items": []map[string]any{{"erp_item_no": "9066015", "quantity": 1}},
			"store": 25,
		},
	})
	if err != nil {
		t.Fatalf("CallTool check_stock: %v", err)
	}
	if res.IsError {
		t.Fatalf("check_stock error: %s", resultText(t, res))
	}
	if text := resultText(t, res); !strings.Contains(text, "Sektion 21, Reol 422") || !strings.Contains(text, `"sufficient":true`) {
		t.Errorf("check_stock text unexpected: %s", text[:min(len(text), 400)])
	}

	// find_stores
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "find_stores",
		Arguments: map[string]any{"query": "Vejle", "limit": 1},
	})
	if err != nil || res.IsError {
		t.Fatalf("find_stores error: %v / %s", err, resultText(t, res))
	}
	if text := resultText(t, res); !strings.Contains(text, `"store_number":25`) || !strings.Contains(text, "08:00-19:00") {
		t.Errorf("find_stores text unexpected: %s", text[:min(len(text), 400)])
	}

	// get_store_hours
	res, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_store_hours",
		Arguments: map[string]any{"store": "vejle"},
	})
	if err != nil || res.IsError {
		t.Fatalf("get_store_hours error: %v / %s", err, resultText(t, res))
	}
	if text := resultText(t, res); !strings.Contains(text, "24-26/12") || !strings.Contains(text, "Mandag") {
		t.Errorf("get_store_hours text unexpected: %s", text[:min(len(text), 400)])
	}

	// Missing required input should be a tool error.
	res, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_product", Arguments: map[string]any{}})
	if err == nil && (res == nil || !res.IsError) {
		t.Errorf("expected tool error for missing erp_item_no, got %+v", res)
	}
}

func TestResourcesAndPrompts(t *testing.T) {
	session := setupSession(t)
	ctx := context.Background()

	tmpls, err := session.ListResourceTemplates(ctx, &mcp.ListResourceTemplatesParams{})
	if err != nil {
		t.Fatalf("ListResourceTemplates: %v", err)
	}
	if len(tmpls.ResourceTemplates) < 2 {
		t.Errorf("resource templates = %d, want >= 2", len(tmpls.ResourceTemplates))
	}

	prod, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "jemogfix://product/9066015"})
	if err != nil {
		t.Fatalf("ReadResource product: %v", err)
	}
	if len(prod.Contents) == 0 || !strings.Contains(prod.Contents[0].Text, "FibroTech") {
		t.Errorf("product resource unexpected: %+v", prod.Contents)
	}

	store, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "jemogfix://store/vejle"})
	if err != nil {
		t.Fatalf("ReadResource store: %v", err)
	}
	if len(store.Contents) == 0 || !strings.Contains(store.Contents[0].Text, "7120") {
		t.Errorf("store resource unexpected: %+v", store.Contents)
	}

	promptsList, err := session.ListPrompts(ctx, &mcp.ListPromptsParams{})
	if err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if len(promptsList.Prompts) == 0 || promptsList.Prompts[0].Name != "project-plan" {
		t.Errorf("prompts = %+v", promptsList.Prompts)
	}
	got, err := session.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "project-plan",
		Arguments: map[string]string{"project": "bygge terrasse", "store": "Vejle"},
	})
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	if len(got.Messages) == 0 {
		t.Fatal("prompt returned no messages")
	}
	tc, ok := got.Messages[0].Content.(*mcp.TextContent)
	if !ok || !strings.Contains(tc.Text, "bygge terrasse") || !strings.Contains(tc.Text, "Vejle") {
		t.Errorf("prompt message unexpected: %+v", got.Messages[0].Content)
	}
}

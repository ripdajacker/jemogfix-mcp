# jemogfix-mcp

A [Model Context Protocol](https://modelcontextprotocol.io) (MCP) server for **[jemogfix.dk](https://www.jemogfix.dk)** — the Danish low-price DIY / building-supplies chain *jem & fix*.

Written in **Go** (single static binary), using the official MCP Go SDK (`github.com/modelcontextprotocol/go-sdk`).

It exposes read-only tools so an LLM can search products, get prices in DKK incl. VAT, check live store stock with shelf locations (sektion/reol), find stores and opening hours.

## Tools (Phase 1 — read-only)

| Tool | What it does |
|---|---|
| `search_products` | Search products by query (and optional category, price range, sort). Optional store stock. |
| `get_product` | Full product details by item number (`erp_item_no`): price, brand, description, categories, delivery info, product URL; optionally live stock + shelf location at a store. |
| `list_categories` | Category tree with numeric IDs and URLs (use IDs with `browse_category`). |
| `browse_category` | Products in a category with sorting, price filter, paging and optional store stock. |
| `check_stock` | Live stock and shelf location for one or more items at a store, or the nearest stores around a postal code/city or coordinates. Suggests nearby stores with stock when the selected store is out. |
| `find_stores` | Stores by city/postal/address/name or coordinates: address, phone, drive-in/CITY flags, distance, today's hours and open-now status. |
| `get_store_hours` | Weekly opening hours plus special/holiday hours for a store. |

Responses are concise JSON with `observed_at` timestamps and product source URLs. Prices/stock change frequently — treat results as snapshots.

**Resources:** `jemogfix://product/{erpItemNo}`, `jemogfix://store/{slug}`

**Prompt:** `project-plan` — plan a DIY project with products, prices and local stock.

## Configuration

Environment variables (flags also exist for `-default-store`, `-user-agent`, `-rate-limit`):

| Variable | Default | Description |
|---|---|---|
| `JEMOGFIX_DEFAULT_STORE` | *(none)* | Default store number (`aspect4Number`), e.g. `25` for Vejle. |
| `JEMOGFIX_USER_AGENT` | Chrome 131 desktop UA | User-Agent for outbound requests. |
| `JEMOGFIX_RATE_LIMIT` | `1.0` | Max outbound requests per second. |
| `JEMOGFIX_RATE_BURST` | `2` | Burst allowance for the rate limiter. |
| `JEMOGFIX_TIMEOUT_MS` | `20000` | HTTP timeout per request. |
| `JEMOGFIX_LANGUAGE` | `1` | Site language code (1 = Danish). |
| `JEMOGFIX_BASE_URL` | `https://www.jemogfix.dk` | Base URL (for testing). |

Default User-Agent:

```
Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
```

## Build & run

Requires Go 1.25+ (the Go toolchain may download it automatically).

```bash
go build -o bin/jemogfix-mcp ./cmd/jemogfix-mcp

# run over stdio (normally launched by an MCP client)
JEMOGFIX_DEFAULT_STORE=25 ./bin/jemogfix-mcp
```

### MCP client configuration

```json
{
  "mcpServers": {
    "jemogfix": {
      "command": "/absolute/path/to/jemogfix-mcp/bin/jemogfix-mcp",
      "args": ["-default-store", "25"]
    }
  }
}
```

Or via env:

```json
{
  "mcpServers": {
    "jemogfix": {
      "command": "/absolute/path/to/jemogfix-mcp/bin/jemogfix-mcp",
      "env": {
        "JEMOGFIX_DEFAULT_STORE": "25",
        "JEMOGFIX_RATE_LIMIT": "1"
      }
    }
  }
}
```

Store numbers (`aspect4Number`) are returned by `find_stores` (e.g. Vejle = `25`).

## Example questions the tools answer

- "Find billige træskruer på lager i Vejle, og hvor i butikken står de?"
- "Hvad koster gipsplader, og er de på lager i 7120?"
- "Åbningstider for jem & fix Vejle i julen"
- "Hvilke butikker ligger nær 8000 Aarhus C?"
- "Find en kompressor under 1500 kr. med pris per stk."

## Architecture

```
cmd/jemogfix-mcp/       entrypoint (stdio MCP server)
internal/
  config/               env/flag config, default User-Agent
  httpclient/           fetch wrapper: UA, headers, timeout, retry/backoff, circuit breaker
  ratelimit/            token-bucket rate limiter (x/time/rate)
  cache/                in-memory TTL cache
  jemogfix/             API client + raw/domain models + conversions
  parser/               embedded page-state JSON, store directory, category menu, HTML stripping
  service/              orchestration, caching, stock/store logic, output models
  tools/                MCP tool registration and schemas
  resources/            MCP resource templates (product, store)
  prompts/              MCP prompt templates
  testutil/             fixture HTTP server for tests
testdata/fixtures/      recorded HTML + JSON fixtures (offline tests)
```

Data sources used (the same JSON endpoints the site's own frontend calls):

- `POST /api/search/products/`, `POST /api/search/autosuggest/`
- `POST /api/search/product/`
- `POST /api/search/ProductsByCategoryAndFilters/`
- `POST /api/stock/product/` — live stock + shelf location (`section`, `bookcase`, `amount`, `lastUpdatedDateUtc`)
- `GET /api/store/GetStoreInfos`, `GET /api/schedules/GetStoreSchedule?storeId=N`
- Public pages: `/`, `/butikker-og-aabningstider/`, `/butikker-og-aabningstider/{slug}/`, product detail pages (embedded JSON state)

Caching (in-memory, per process): categories 24 h, stores 24 h, schedules 6 h, search/category results 10 min, product details 30 min, stock 5 min. Single-flight deduplicates concurrent identical requests.

## Testing

```bash
go test ./...
go test -race ./...
```

All tests run offline against recorded fixtures in `testdata/fixtures/` (parsers, conversions, service flows, and an in-memory MCP client/server integration test covering all 7 tools, resources and prompts).

## Compliance & etiquette

- The site's `robots.txt` disallows AI/LLM bots from query-string URLs (`/soeg/?*`, `?q=`, `?erpnumbers=`, `?section=`, `?questionId=`). This server never requests those URLs; it calls the site's own JSON endpoints and plain public pages (product URLs like `/{slug}/{categoryId}/{itemNo}/` have no query string).
- Outbound requests are rate limited (default 1 req/s, burst 2), cached, and retried with backoff on 429/5xx; a circuit breaker stops hammering the site after repeated failures.
- No official public API exists for third-party use. This project is intended for personal use; before public deployment, contact jem & fix A/S (kundeservice@jemfix.com) about permitted API/feed use.
- Read-only: no cart, checkout, account login, or shopping-list mutations. Product content belongs to jem & fix — outputs include short factual snippets and links to the product pages.

## Next steps (Phase 2+)

- Weekly offers ("Avisen") via the Tjek/Incito feed
- `build_shopping_list` (totals, single-store feasibility, deeplink) and project bundles
- Product documents/guides search
- Optional Streamable HTTP transport
- Opt-in shopping-list ("Huskeseddel") session-cookie tools

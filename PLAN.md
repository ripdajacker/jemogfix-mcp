# Plan: MCP server for jemogfix.dk (Go)

> **Status:** Phase 1 MVP implemented in Go — 7 read-only tools, resource templates, prompt, fixtures, tests. See `README.md`.

## 1. What jemogfix.dk actually offers (from inspection, Dec 2026)

jem & fix is a Danish low-price DIY / building-supplies chain (part of the Harald Nyborg group) with ~100+ physical stores, a webshop, click & collect, a weekly newspaper ("Avisen"), and a "Mit jem & fix" account area.

The site is server-rendered (Umbraco) with Vue islands. Every page embeds JSON state blocks, and the frontend calls its own JSON endpoints under `/api/...`. Verified data sources:

| Domain | Source | Notes |
|---|---|---|
| Product page | `GET /{slug}/{categoryId}/{erpItemNo}/` | Embedded JSON has title, price (DKK incl. VAT, campaign fields, unit), description, brand, categories, images, `variantGroupId`, delivery/click&collect flags, documents |
| Product by item no. | `POST /api/search/product/` body `{language, erpNumber}` | Lookup without knowing the slug |
| Search + autosuggest | `POST /api/search/products/`, `POST /api/search/autosuggest/` body `{query, language, page, pageSize, storeNumber, sort, minPrice, maxPrice, categoryNumbers, soldIn, ...}` | Returns products with per-store stock info; also `/api/search/documents/`, `/api/search/contents/` |
| Category browse | `GET /{category-slug}/{id}/`, filters via category page JSON; `POST /api/search/ProductsByCategoryAndFilters/` | ~10 top-level categories, numeric codes (e.g. `140809` Skruer) |
| Live stock | `POST /api/stock/live/item/` `{erpGroupNo, erpItemNo, stores:[aspect4Numbers]}`; `POST /api/stock/live/store/` `{store, products:[{erpGroupNo, erpItemNo}]}` | First is 1 product × N stores; second is N products × 1 store |
| Stock + shelf location | `POST /api/stock/product/` `{erpGroupNo, erpItemNo, language, aspect4StoreNumbers:[]}` | Returns `storeNumber, amount, section, bookcase, statusCode, type, lastUpdatedDateUtc` — i.e. exact shelf spot in each store |
| Nearest store with stock | `POST /api/stock/neareststore/` `{erpGroupNo, erpItemNo, language, aspect4StoreNumbers:[]}` | |
| Store directory | `GET /butikker-og-aabningstider/` + `/{store-slug}/` | Server-rendered: name, address, lat/lng, phone, drive-in / CITY flags; store number = `aspect4Number` (e.g. Vejle = 25) |
| Opening hours | `GET /api/schedules/GetStoreSchedule?storeId={aspect4Number}` | Weekly schedule + holiday/seasonal overrides |
| Store info(s) | `GET /api/store/GetStoreInfo(s)`, `GET /api/store/GetServerTime` | |
| Weekly ad ("Avisen") | `/avisen/` — tjek / Incito-powered, dealerId + public API key embedded in page state | Third-party feed; best handled via Tjek/Incito API rather than scraping images |
| Shopping list ("Huskeseddel") | `api/shoppinglist`, `api/shoppinglist/add`, `api/shoppinglist/setproductamount`, `api/shoppinglist/email` | Session-bound, mutating |
| Cart / checkout | `api/basket/*`, `/webshop/checkout/` | Session-bound, mutating, anti-forgery via `/api/Antiforgery/Get` |
| Account ("Mit jem & fix") | `api/StoreLogin/*` and account pages | No OAuth; cookie login |

### Constraints and risks observed

- **robots.txt explicitly disallows AI/LLM bots from query-string URLs**: `/soeg/?*`, `?q=`, `?erpnumbers=`, `?section=`, `?questionId=`. The MCP server must not scrape those HTML pages; it should call the same JSON endpoints the site's own frontend uses, sparingly.
- **No official public API or documented ToS for third-party use.** For anything beyond personal use, ask jem & fix / Harald Nyborg for permission or a partner feed.
- **Undocumented endpoints can change.** All calls need JSON content type and (at least) a normal UA/Referer; wrong params return 404/500/empty. Parser/contract tests are essential.
- **Dynamic data**: prices, campaigns and stock change; every answer must carry `observedAt` timestamps and product links.
- Some products are "Køb i butik" only, some delivery-only, some click & collect. Output must reflect that.
- Product descriptions/images are jem & fix content: return brief factual snippets and links, don't republish wholesale.

## 2. Product vision

A read-first MCP server that lets an LLM answer, in Danish or English:

- "What do I need at jem & fix to build a raised deck / hang a shelf, and what does it cost?"
- "Which of these items are on the shelf at my local store, and in which aisle/reol?"
- "Compare prices per unit across the 3 options."
- "Find the nearest store that has item X, and is it open today / on 24 Dec?"
- "What's on offer in this week's Avis?"

## 3. Architecture (Go)

Go 1.23+, official MCP Go SDK (`github.com/modelcontextprotocol/go-sdk/mcp`), stdlib `net/http` with `encoding/json`, `html` tokenizer or regex-free parsing for embedded JSON state blocks, `golang.org/x/time/rate` for rate limiting, `golang.org/x/sync/singleflight` for request coalescing. Single static binary, no runtime dependencies.

```
cmd/jemogfix-mcp/main.go     # flags/env, transport selection (stdio; optional HTTP)
internal/
  config/config.go           # env/flag config, defaults
  httpclient/client.go       # UA, Referer, timeouts, JSON, retry/backoff, circuit breaker
  ratelimit/limiter.go       # token bucket (~1 req/s, small burst)
  cache/cache.go             # TTL cache (in-memory + optional disk)
  jemogfix/
    search.go product.go stock.go store.go offers.go shoppinglist.go
    types.go                 # Product, Price, Category, Store, StockLevel, ShelfLocation, OpeningHours, Offer
  parser/
    pagestate.go             # parse <script type="application/json" data-state="..."> blocks
    storeDirectory.go        # store list page -> []Store
  service/
    catalog.go stock.go stores.go offers.go shoppinglist.go  # orchestration + normalization
  tools/
    register.go search.go product.go category.go stock.go store.go offers.go
  resources/register.go
testdata/fixtures/           # recorded HTML + JSON (sanitized); go:embed
internal/.../*_test.go       # fixture + contract tests; opt-in live smoke tests
```

### User-Agent

All outbound requests use a modern desktop browser User-Agent by default (configurable via `JEMOGFIX_USER_AGENT`), sending matching `Accept`, `Accept-Language: da-DK,da;q=0.9,en;q=0.8`, and a same-origin `Referer`:

```
Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
```

Note: browser-style UA affects bot filtering only; it does not lift the robots.txt restrictions above — the server still avoids the disallowed query-string URLs and keeps rate limits/caching.

Normalized models: `Product`, `Price` (amount incl. VAT, unit, campaign), `Category`, `Store` (aspect4Number, slug, name, address, lat/lng, phone, flags, hours), `StockLevel` (store, amount, status, lastUpdated, shelf {section, bookcase}), `OpeningHours` (week + overrides, computed open-now in Europe/Copenhagen), `Offer`.

Caching defaults: stores/hours 24 h (overrides 6 h), categories 24 h, search 10 min, product 30 min, stock 5 min (never cached across a "live" flag), weekly ad 30 min.

## 4. MCP surface

### Tools (v1 — read-only, public data)

| Tool | Input | Output |
|---|---|---|
| `search_products` | `query`, optional `category_id`, `store` (aspect4Number or postal code), `in_stock_only`, `min_price`, `max_price`, `sort`, `limit` | Ranked products: erpItemNo/erpGroupNo, title, price DKK incl. VAT + unit, brand, availability summary, url |
| `get_product` | `erp_item_no` (+ optional `store`) | Full product: title, price/campaign, description summary, brand, categories, variants, delivery/click&collect flags, documents, url |
| `list_categories` / `browse_category` | optional parent id; category id + filters/sort/page | Category tree / paged products |
| `check_stock` | `items[{erp_item_no, erp_group_no?}]`, `store` (or `near` postal/lat,lng + `radius_km`) | Per item: live amount per store, shelf location (section/reol), lastUpdated, nearest alternatives that have it |
| `find_stores` | `query` (city/postal) or `lat,lng`, `limit` | Stores with distance, address, phone, drive-in/CITY, today's hours, isOpenNow |
| `get_store_hours` | `store`, optional date range | Weekly hours + holiday/seasonal overrides |
| `get_weekly_offers` | optional `store`, `category`, page | Current Avis items (via Tjek/Incito), prices, validity dates (flag as Phase 2) |
| `build_shopping_list` | `items[{erp_item_no, qty}]` or `project` query | Consolidated list, prices, totals, per-store stock feasibility (single store vs split), store map links; text export / deeplink (Phase 2) |

Each tool: strict input validation (SDK typed structs + validation), concise structured JSON, explicit `observedAt`, `source_url`, and graceful "not found / endpoint unavailable" responses. Tool descriptions in Danish + English keywords (search works in Danish: "skruer", "fliser", "maling").

### Resources / prompts

- Resource templates: `jemogfix://store/{slug}`, `jemogfix://product/{erpItemNo}`, `jemogfix://offers/current`.
- Prompt examples: `project-plan` (break a DIY job into jem & fix items with stock check), `weekly-offers-menu`.

### v2 — opt-in stateful tools

- `set_default_store` (server-side config or client profile).
- Shopping list ("Huskeseddel") read/write via user-supplied session cookie; email export.
- No cart checkout / payment automation, ever. Account login tools only if explicitly desired and with credential-handling caveats.

## 5. Compliance & etiquette (build in from day 1)

- Do **not** request robots-disallowed URLs (`/soeg/?q=...`, `?erpnumbers=`, `?section=`, `?questionId=`). Use the JSON APIs the site itself uses.
- Polite client: browser UA via `JEMOGFIX_USER_AGENT` (default above), ~1 req/s cap, exponential backoff on 429/5xx, short timeouts, circuit breaker.
- Cache aggressively; batch stock checks (`/api/stock/live/store/` handles many items in one call).
- Attribute and link every product to jemogfix.dk; short snippets only; no image rehosting.
- Before public deployment: contact jem & fix A/S (kundeservice@jemfix.com) about permitted API/feed use.
- Tests run against recorded fixtures by default; live smoke tests are opt-in and rate-limited.

## 6. Milestones

**Phase 0 — spike (~1–2 days)**
- Capture fixtures (search, product page state, stock POSTs, store directory, schedule JSON).
- Verify parser + client functions against live site; document payload quirks (store numbers, `erpGroupNo` vs `erpItemNo`, grouping variants, product URL slug).

**Phase 1 — MVP (~1 week)**
- Repo scaffold (`go mod init`), config, HTTP client, rate limiter, cache, typed domain models.
- Tools: `search_products`, `get_product`, `list_categories`, `browse_category`, `check_stock`, `find_stores`, `get_store_hours`.
- Fixture + contract tests (`go test ./...`), README with example prompts and MCP client config, `.env.example`.
- Acceptance: 10 scripted questions (e.g. "find cheap wood screws in stock in Vejle with shelf location", "opening hours Vejle on 24 Dec") answered correctly, with timestamps and links, under rate limits.

**Phase 2 — richer answers (~1 week)**
- `get_weekly_offers` (Tjek/Incito), product documents/guides search, `build_shopping_list` (totals + store feasibility + deeplink), nearest-store-with-stock optimization, optional Streamable HTTP transport + scratch-based Docker image, Danish/English polish.

**Phase 3 — personalization & hardening**
- Opt-in session-cookie shopping list tools, saved store per client, eval suite, telemetry-free error metrics, live CI smoke test (scheduled, not per PR), parser regression alerts.

## 7. Open decisions

1. Tool language/descriptions: Danish only, English only, or bilingual? (Recommend bilingual descriptions, Danish data.)
2. Read-only v1 or include shopping list / cart writes with a user session cookie?
3. Local stdio only, or also remote Streamable HTTP with per-user default store?
4. Personal project vs public product? (Public ⇒ ask jem & fix for permission / official feed first.)
5. Include weekly Avis offers in v1 or defer to Phase 2?
6. Default store: env/config `DEFAULT_STORE` (e.g. `25` for Vejle) or postal-code lookup per call?

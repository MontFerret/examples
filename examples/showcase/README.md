# Showcase applications

These programs combine many language features and modules into small
applications. Build with `make build` and run from the repository root. The
three web showcases read the fixture server (see the
[HTTP README](../http/README.md#run-the-fixture-server)), and the dynamic
catalog also needs a browser (see the [browser README](../browser/README.md)).

## Multi-format ETL pipeline

[multi-format-etl/main.fql](multi-format-etl/main.fql) merges supplier stock
feeds that arrive in four formats into one offer table, checked against a
master catalog:

| Feed | Format | Quirks |
|---|---|---|
| `feeds/supplier-a.csv` | CSV | USD prices, a missing quantity, a repeated row |
| `feeds/supplier-b.xlsx` | XLSX | EUR prices, `kb 01`-style codes, a `n/a` price, a blank row, a stock of 0 |
| `feeds/supplier-c.xml` | XML | GBP prices in attributes and child elements |
| `feeds/supplier-d.json` | JSON | nested pricing, string numbers, `kb_01`-style codes, an unsupported currency |
| `catalog.toml` | TOML | products and exchange rates |

The pipeline runs in three steps:

1. Extract: each feed is mapped to one schema.
2. Normalize: SKUs, number types and currencies (converted to USD cents).
   Each record is either accepted or rejected with a reason.
3. Reconcile: offers are checked against the catalog. The result is the best
   in-stock offer per product, plus catalog products without offers and
   offered SKUs that are not in the catalog.

- Modules: CSV, XLSX, XML, TOML.
- Features: spread to concatenate sources, guard-only `match` for rejection
  reasons, and correlated subqueries.

```sh
./bin/ferret-examples run examples/showcase/multi-format-etl/main.fql
```

Expected output (abbreviated):

```
{"products":[{"sku":"KB-01","name":"Keyboard","category":"Peripherals","offers":3,"totalStock":40,"best":{"source":"supplier-d","price":44.1,"stock":5},"priceRange":[44.1,45.36]},…],"notInCatalog":["WB-06","XX-99"],"noOffers":["CB-04","SP-07"],"rejected":[…5 rows…],"sources":[{"source":"supplier-a","format":"csv","records":5,"accepted":3},…]}
```

The XLSX module reads the stock value 0 as `false`
([MontFerret/contrib#160](https://github.com/MontFerret/contrib/issues/160)).
`toStock` converts Booleans back to numbers until that is fixed.

## Application log analyzer

[log-analyzer/main.fql](log-analyzer/main.fql) reads two days of logs from
two sources:

- `logs/api.jsonl`: one JSON object per line, including a truncated line.
- `logs/worker.log`: plain text, parsed with a regular expression.

It maps both to one event shape and reports:

- the summary: events, failures, error rate, malformed lines, and request
  latency (mean, p50, p95, max)
- the severity distribution
- error categories, assigned by regular-expression rules
- the most frequent failures, with numbers masked so that "timeout after
  1000ms" and "timeout after 900ms" group together, and the services they
  affect
- per-service error rates
- hourly and daily aggregation

- Features: `encoding::json_parse` with `?`, a single-quoted regex with
  brackets matched by character classes, `datetime` parsing in two layouts,
  time windows, and `collect … into` with `limit`.
- Parameters: `from` and `to`, RFC 3339 timestamps; `to` is exclusive.

```sh
./bin/ferret-examples run examples/showcase/log-analyzer/main.fql --param from=2024-05-06T00:00:00Z --param to=2024-05-08T00:00:00Z
```

Expected output (abbreviated):

```
{"window":{…},"summary":{"events":17,"failures":8,"errorRate":47.06,"malformedLines":[{"file":"logs/api.jsonl","line":8}],"requestLatencyMs":{"mean":649,"p50":120,"p95":2150,"max":3000}},"severity":[{"level":"error","events":7},{"level":"info","events":7},…],"categories":[{"category":"database","failures":4},…],"topFailures":[{"message":"database timeout after Nms","occurrences":4,"services":["api","worker"]},…],"services":[…],"hourly":[…],"daily":[…]}
```

An empty window returns zeros and `"requestLatencyMs":null`.

Known issues: [ferret#1155](https://github.com/MontFerret/ferret/issues/1155)
(grouped loops iterate copies such as `window[*]`) and
[ferret#1159](https://github.com/MontFerret/ferret/issues/1159) (the worker
pattern avoids backslashes).

## Website audit

[website-audit/main.fql](website-audit/main.fql) audits the fixture site the
way a polite crawler would:

1. It reads robots.txt and checks every sitemap entry for the crawler name in
   `agent`. Disallowed pages are reported and never requested.
2. It streams the sitemap tree and audits at most `maxPages` permitted pages:
   title length, meta description, `h1` count, repeated `h2` headings, a
   canonical URL pointing elsewhere, and `noindex`. A page that fails to load
   is reported as unreachable.
3. It checks internal links found on those pages that were not audited
   themselves. Robots rules apply, and at most `maxLinks` requests are made.
   A REST client in `errorMode: "response"` reads each status.

- Modules: `web/robots`, `web/sitemap`, `web/html`, `net/rest`.
- Features: lazy streams with `limit`, block functions, mutable state,
  conditional issue lists, `on error` for missing pages.
- Parameters: `agent`, `maxPages`, `maxLinks`.

```sh
./bin/ferret-examples run examples/showcase/website-audit/main.fql --allow-loopback --param base=http://127.0.0.1:8080 --param agent=ferret-audit --param maxPages=11 --param maxLinks=40
```

Expected output (abbreviated):

```
{"agent":"ferret-audit","summary":{"audited":11,"healthy":5,"withIssues":6,"unreachable":1,"linksChecked":12,"brokenLinks":9},"skippedByRobots":["/shop/cart.html","/private/admin.html"],"pages":[{"path":"/","status":200,"title":"Ferret Supply Co. | Developer hardware","issues":[]},{"path":"/about.html","status":200,"title":"About us","issues":["missing meta description","duplicate h2"]},…],"linksNotChecked":["/private/admin.html"],"brokenLinks":[{"path":"/missing-promo.html","status":404,"foundOn":["/"]},…]}
```

With `--param agent=greedy-bot`, robots.txt disallows everything. The audit
requests only robots.txt and the sitemaps. The tests check the fixture's
request log to show that disallowed pages are never requested.

`limit` reads past its last item before stopping
([MontFerret/ferret#1169](https://github.com/MontFerret/ferret/issues/1169)).
For the sitemap stream, this downloads one more sitemap than needed. The
program ignores entries examined after the last audited page so the report
matches the budget.

## News digest

[news-digest/main.fql](news-digest/main.fql) builds a digest from the
fixture's news section:

1. It discovers articles from the news index links and the news sitemap,
   resolving relative links and dropping fragments.
2. It extracts content with `web::article::extract`. A missing page and a
   short promotional page are reported, not fatal.
3. It drops copies that share a canonical URL with another story.
4. It assigns each story to a section with fixed keyword rules, the first
   matching rule winning. No AI is involved.
5. It keeps stories published since `since` in the requested `sections`,
   newest first.

- Modules: `web/html`, `web/article`, `web/sitemap`.
- Parameters: `since` (RFC 3339), `sections` (JSON list) and `maxArticles`
  (a bound on pages fetched).

```sh
./bin/ferret-examples run examples/showcase/news-digest/main.fql --allow-loopback --param base=http://127.0.0.1:8080 --param since=2024-04-01T00:00:00Z --param 'sections=["security","releases","tutorials","community"]' --param maxArticles=10
```

Expected output (abbreviated):

```
{"since":"2024-04-01T00:00:00Z","stories":4,"timeline":[{"published":"2024-05-06T14:30:00Z","url":"/news/query-expressions.html","section":"tutorials"},…],"sections":[{"section":"security","items":[{"title":"Security advisory: firmware update for MN-03 monitors","author":"Chen Wei",…}]},…],"skipped":{"failed":["/news/retired-story.html"],"notArticles":["/news/sale-banner.html"],"duplicates":[{"url":"/news/ferret-2-released.html","copies":1}],"undated":[]}}
```

## Dynamic product catalog

[dynamic-catalog/main.fql](dynamic-catalog/main.fql) reads a storefront
that renders products with JavaScript, using the `cdp` browser driver:

1. It pages through the whole catalog with the Next button, up to `maxPages`
   pages. After each click it waits for the next page's cards to render.
2. It selects each category in `categories` and pages through the filtered
   results the same way.
3. It normalizes display prices (`$1,279.00`, `129.00 USD`,
   `Price on request`) and availability labels (`3 left`, `Sold out`,
   `Backorder`). It also computes discounts from crossed-out prices.
4. It reports duplicate listings, an availability breakdown, price
   statistics over unique products, sale items, low stock and unavailable
   products.

- Requirements: a browser registered with `--cdp` that can reach the fixture
  server.
- Parameters: `maxPages` and `categories` (JSON list).
- Features: block functions that click and wait, `for while` with page
  budgets, `waitfor value` on a readiness check, grouping and statistics.

```sh
./bin/ferret-examples run examples/showcase/dynamic-catalog/main.fql --cdp http://127.0.0.1:9222 --allow-loopback --param base=http://127.0.0.1:8080 --param maxPages=10 --param 'categories=["peripherals","audio"]'
```

Expected output (abbreviated):

```
{"crawl":{"pages":4,"visited":4,"listings":12,"products":10},"filters":[{"category":"peripherals","pages":2,"skus":["KB-01","MS-02","KB-01","WB-08"]},{"category":"audio","pages":1,"skus":["HD-05","SP-09","HD-05"]}],"duplicates":[{"sku":"KB-01","positions":[0,6]},{"sku":"HD-05","positions":[3,11]}],"availability":[…],"prices":{"min":9.75,"max":1279,"mean":239.9,"onRequest":["DK-06"]},"onSale":[{"sku":"LP-07","price":39,"discount":20}],"lowStock":[{"sku":"MN-03","left":3},{"sku":"MN-04","left":2}],"unavailable":["MS-02","DK-06","SP-09"],"skusSeen":10}
```

The program reads values before each grouped `collect`, and groups derived
lists ([MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155)).

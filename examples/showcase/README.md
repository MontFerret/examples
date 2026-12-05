# Showcase applications

These programs combine many language features and modules into small
applications. Build with `make build` and run from the repository root. The
three web showcases read the fixture server (see the
[HTTP README](../http/README.md#run-the-fixture-server)), and the dynamic
catalog also needs a browser (see the [browser README](../browser/README.md)).
Order processing runs on in-process SQLite. Data sync and the cached catalog
need the database services (see the [database README](../database/README.md#start-the-database-services)).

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

## Order processing

[order-processing/main.fql](order-processing/main.fql) is a small order
service on SQLite. It keeps products, stock, orders and order lines, and
processes a batch of requests from [requests.json](order-processing/requests.json):

1. **Validate** each request in FQL: an order id, an email-shaped customer,
   at least one line, no repeated SKU, known SKUs and positive whole
   quantities. Invalid requests never start a transaction.
2. **Place** each valid order in one transaction. The `orders` row is
   inserted first, so a duplicate order id fails on the primary key before
   any stock moves. Each line is a guarded `update … where stock >= ?`,
   which checks and reserves stock in one statement.
3. **Commit or roll back.** The order commits with its total, or the whole
   transaction rolls back with the reasons.

Orders run in sequence, so each sees the stock left by the previous ones.
The schema and catalog are created only when missing. A second run against
the same live database therefore sees the earlier orders: both created ids
collide and the grinder is sold out.

- Modules: `db/sqlite` only, so it is part of `make verify`.
- Parameters: `database` (a shared in-memory SQLite URI) and `requests`
  (a file beside the script).

```sh
./bin/ferret-examples run examples/showcase/order-processing/main.fql --param 'database=file:orders?mode=memory&cache=shared' --param requests=requests.json
```

```
{"results":[{"orderId":"A-1001","status":"created","totalCents":5250},{"orderId":"A-1002","status":"rolled back","reasons":["insufficient stock for KETTLE"]},{"orderId":"A-1003","status":"invalid","reasons":["customer email is required"]},{"orderId":"A-1004","status":"invalid","reasons":["unknown SKU TEAPOT","invalid quantity for BEAN-1KG"]},{"orderId":"A-1001","status":"rolled back","reasons":["duplicate order id"]},{"orderId":"A-1005","status":"created","totalCents":17800},{"orderId":"A-1006","status":"invalid","reasons":["a SKU appears more than once"]}],"summary":[…],"stock":[{"sku":"BEAN-1KG","stock":8},{"sku":"FILTER-100","stock":49},{"sku":"GRINDER","stock":0},{"sku":"KETTLE","stock":0}],"orders":[…]}
```

A-1002 reserved the grinder before the kettle failed. The rollback returned
the grinder, which A-1005 then bought. The test holds its own connection to
the shared database and checks stock, orders, lines and totals directly,
after each of two runs.

## Multi-source data synchronization

[data-sync/main.fql](data-sync/main.fql) merges customers from a billing CSV
and a signup JSON export into PostgreSQL:

1. **Stage** both files in an in-memory SQLite database.
2. **Normalize and merge** with SQL window functions: trim and case-fold
   values, keep one record per email, and prefer billing over signups.
3. **Validate** in FQL. Rejected records are reported with their source and
   line, and never written.
4. **Compare** with the destination table and classify each record as new,
   modified (with the changed fields) or unchanged.
5. **Apply** the changes with one parameterized upsert per record, in one
   PostgreSQL transaction, and record the run.

Replaying a batch writes nothing and records no run. The upsert's
`is distinct from` guard also keeps a concurrent replay harmless.

- Modules: `db/sqlite`, `db/postgres` and `csv`.
- Parameters: `postgres` and `batch` (`day1` or `day2`, a directory beside
  the script).
- State: `showcase_sync.customers` and `showcase_sync.runs` persist.

```sh
./bin/ferret-examples run examples/showcase/data-sync/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES" --param batch=day1
```

```
{"batch":"day1","staged":7,"candidates":6,"summary":{"new":4,"modified":0,"unchanged":0,"rejected":2},"changes":[…],"rejected":[{"source":"billing","line":5,"problems":["email is required"]},{"source":"signups","line":3,"problems":["email is malformed"]}],"applied":{"rowsWritten":4,"run":1},"destinationCount":4}
```

Then `batch=day2` reports one new and two modified customers, and repeating
either batch reports everything unchanged.

## Database-backed product catalog with Redis caching

[catalog-cache/main.fql](catalog-cache/main.fql) puts a cache-aside layer in
Redis in front of a PostgreSQL product table. It runs a list of operations
in order:

| Operation | What it does |
|---|---|
| `get` | Read Redis. On a miss, read PostgreSQL, normalize the row (decimal price to integer cents, tag array to a list), and cache the JSON with a 300-second TTL. Unknown products are not cached. |
| `update` | Write the price to PostgreSQL, then delete the cached copy. |
| `invalidate` | Delete the cached copy only. |

Each result names its source: `cache`, `database` or `missing`.

- Modules: `db/postgres` and `db/redis`.
- Parameters: `postgres`, `redis`, `prefix` and `operations` (a JSON list).

```sh
./bin/ferret-examples run examples/showcase/catalog-cache/main.fql --enable-postgres --enable-redis --param postgres="$EXAMPLES_POSTGRES" --param redis="$EXAMPLES_REDIS" --param prefix=demo --param 'operations=[{"op":"get","sku":"GRINDER"},{"op":"get","sku":"GRINDER"},{"op":"update","sku":"GRINDER","priceCents":7950},{"op":"get","sku":"GRINDER"}]'
```

On a cold cache:

```
{"results":[{"op":"get","sku":"GRINDER","source":"database","product":{"sku":"GRINDER","name":"Burr grinder","priceCents":8900,"tags":["equipment"]}},{"op":"get","sku":"GRINDER","source":"cache",…},{"op":"update","sku":"GRINDER","updated":1,"evicted":1},{"op":"get","sku":"GRINDER","source":"database","product":{…,"priceCents":7950,…}}],"sources":[…],"cached":[{"sku":"GRINDER","ttlBounded":true}]}
```

**Consistency limits.** PostgreSQL and Redis are separate systems, and no
transaction spans them:

- **Stale reads from outside writes.** A change made in the database
  directly, without going through `update`, stays invisible until the TTL
  expires or the key is invalidated. The verification demonstrates this.
- **Races between writers and readers.** If `update` fails after the
  database write and before the delete, the old value is served until the
  TTL. A reader that loads the old row just before an update can cache it
  just after the delete.
- **Bounded staleness.** The TTL bounds how long any of these lasts.
  Missing products are not cached, so they are always read from the
  database.

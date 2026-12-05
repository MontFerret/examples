# Showcase applications

These two programs combine many language features and modules into small
applications. Build with `make build` and run from the repository root.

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

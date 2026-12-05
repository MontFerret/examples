# Document processing

These examples read common document formats with Ferret's standard library
and the published Contrib modules that the runner registers (see the
[embedding guide](../../docs/embedding.md)).

| Module | Namespace | Input |
|---|---|---|
| CSV `v1.0.0-rc.20` | `csv::` | `decode` takes a String. `decode_stream` also takes the Binary from `io::fs::read`. |
| YAML `v1.0.0-rc.18` | `yaml::` | String or Binary |
| TOML `v1.0.0-rc.18` | `toml::` | String or Binary |
| XML `v1.0.0-rc.18` | `xml::` | String or Binary |
| XLSX `v1.0.0-rc.12` | `document::xlsx::` | A path, opened through the script's read-only filesystem |
| PDF `v1.0.0-rc.12` | `document::pdf::` | A path, opened through the script's read-only filesystem |
| Archive `v1.0.0-rc.7` | `archive::` | A path, opened through the script's read-only filesystem |

## Binary fixtures

The workbook, PDF and archives were generated once by a short Go program.
The workbook was written with excelize v2.11.1, and the archives with fixed
modification times (2024-05-01 12:00 UTC) and modes. The PDF is a minimal
hand-assembled text PDF. Their contents are described below, so expected
results can be checked without Ferret. The archive figures were also checked
with Python's `zipfile` and `tarfile`.

- `budget.xlsx`:
  - Sheet `Budget` has the columns Department, Category and Budget, with 5
    rows.
  - Sheet `Actuals` has the columns Date (a date-formatted cell),
    Department, Category, Amount and Note, with 9 rows.
  - `Actuals!G2` holds the formula `SUM(D2:D10)` with a cached value of
    27650.74.
- `invoice.pdf`: two pages. Page 1 has the invoice header (INV-2024-0042,
  2024-05-14, Globex Corporation) and two items. Page 2 has the third item,
  the subtotal, 20% tax and the total.
- `release.zip`: `release/` with `README.md` (39 bytes),
  `bin/tool` (26 bytes, mode 0755), `config/default.yaml` (23 bytes),
  `config/extra.yaml` (12 bytes) and `manifest.json` (265 bytes).
  `release.tar.gz` has the same files without `config/extra.yaml`.

## 1. CSV analytics

[csv-analytics/main.fql](csv-analytics/main.fql) aggregates a sales export
whose fields contain quoted commas and escaped quotes. It builds quarterly,
regional and per-rep reports. A row with no unit count is skipped and
reported.

- Features: `csv::decode_stream` with `inferTypes`, `datetime::quarter`,
  a reusable object-returning function spread into group rows, and nested
  `collect … aggregate`.
- Module: CSV.

```sh
./bin/ferret-examples run examples/documents/csv-analytics/main.fql
```

Expected output (abbreviated):

```
{"rows":10,"skipped":[{"date":"2024-08-21",…}],"total":{"orders":9,"units":47,"revenue":471.99},"byQuarter":[{"quarter":"2024-Q1","orders":4,"units":23,"revenue":95},…],"byRegion":[…],"reps":[…]}
```

## 2. JSON transformation

[json-transformation/main.fql](json-transformation/main.fql) restructures a
nested API response (store → departments → categories → products →
warehouses) in several ways:

- It flattens the products into rows that carry a breadcrumb path.
- It turns key/value attribute lists into objects.
- It re-keys the rows by SKU.
- It inverts the nesting into a per-warehouse view.

Missing sections such as `attributes` are handled.

Features: four nested `for` loops, optional chaining (`?.`) with `??`,
`object::from_entries`, and inline projections.

```sh
./bin/ferret-examples run examples/documents/json-transformation/main.fql
```

Expected output (abbreviated):

```
{"source":{"request":"r-7f3a","store":"Corner Electronics"},"products":[…],"bySku":{"KB-01":{"name":"Keyboard","price":49},…},"warehouses":[{"code":"AUS","units":2,"skus":["MN-03"]},{"code":"NYC","units":12,"skus":["KB-01"]},{"code":"SFO","units":8,"skus":["KB-01","MN-03"]}],"outOfStock":["MS-02","HD-05"],"emptyCategories":["Speakers"]}
```

## 3. YAML configuration

[yaml-config/main.fql](yaml-config/main.fql) reads a multi-document
deployment file with `yaml::decode_all`. It summarizes each deployment and
flags:

- mutable `latest` image tags
- containers without resource limits
- deployments with a single replica
- services that select no deployment, or a port that no container exposes

- Features: `yaml::decode_all`, flow and block YAML, defaults with `??`, and
  correlated lookups between documents.
- Module: YAML.

```sh
./bin/ferret-examples run examples/documents/yaml-config/main.fql
```

Expected output (abbreviated):

```
{"documents":5,"deployments":[{"name":"catalog","team":"commerce","replicas":3,…},…],"findings":{"latestTags":["registry.example.com/checkout:latest"],"missingLimits":["checkout/app","web/nginx"],"singleReplica":["checkout","web"],"brokenServices":[{"service":"search","reason":"no deployment"}]},"teams":["commerce","storefront"]}
```

## 4. TOML manifest analysis

[toml-manifest/main.fql](toml-manifest/main.fql) extracts package metadata
and dependencies:

- From `Cargo.toml`: registry, path and git sources, features, optional
  dependencies, and dev and build tables.
- From `pyproject.toml`: PEP 508 requirements with extras, version
  specifiers and environment markers, parsed with one regular expression.

- Features: `toml::decode`, dotted table names (`cargo["dev-dependencies"]`),
  type checks (`is_string`), `regex_find` groups, and spread over
  subqueries.
- Module: TOML.

```sh
./bin/ferret-examples run examples/documents/toml-manifest/main.fql
```

Expected output (abbreviated):

```
[{"manifest":"Cargo.toml","name":"ledger","version":"2.3.0",…,"dependencies":[{"name":"cc","kind":"build",…},…]},{"manifest":"pyproject.toml","name":"ledger-reports",…,"dependencies":[…,{"name":"httpx","group":"main","extras":["http2"],"version":">=0.27,<1.0","marker":null},…]}]
```

## 5. XML processing

[xml-processing/main.fql](xml-processing/main.fql) converts a book catalog
into JSON. It reads attributes, nested author lists with optional roles,
CDATA text and an invalid price. A recursive walk counts every element and
measures the nesting depth. The example also encodes a small XML index.

- Features: `xml::decode`, `root`, `children`, `attr`, `text` and `encode`,
  recursive functions, and spread of recursive results.
- Module: XML.

```sh
./bin/ferret-examples run examples/documents/xml-processing/main.fql
```

Expected output (abbreviated):

```
{"publisher":"Analytical Press","books":[{"id":"b1","title":"Notes on the Analytical Engine","authors":["Ada Lovelace"],"summary":"Includes the first published <algorithm> & commentary.",…},…],"structure":{"elements":26,"maxDepth":3,"counts":[…]},"index":"<index count=\"3\">…</index>"}
```

## 6. Excel analytics

[excel-analytics/main.fql](excel-analytics/main.fql) compares a budget sheet
with an actuals sheet. It reports utilization and status per line, spending
with no budget line, and monthly totals taken from date cells. It also
checks its computed total against the cached result of the workbook's
`SUM` formula.

- Features: `document::xlsx::open`, `sheet`, `sheets` and `get`;
  `query "A1:E50" in sheet with { headers: true, trimEmptyRows: true }`;
  DateTime cells.
- Module: XLSX.

```sh
./bin/ferret-examples run examples/documents/excel-analytics/main.fql
```

Expected output (abbreviated):

```
{"sheets":["Budget","Actuals"],"lines":[{"department":"Engineering","category":"Cloud","budget":12000,"actual":12500.75,"remaining":-500.75,"usedPercent":104,"status":"over"},…],"unbudgeted":[{"department":"Operations","category":"Travel","amount":450,"note":"not budgeted"}],"byMonth":[…],"totals":{"computed":27650.74,"reported":27650.74,"matches":true}}
```

The module needs an explicit A1 range and does not recalculate formulas.

## 7. PDF extraction

[pdf-extraction/main.fql](pdf-extraction/main.fql) extracts an invoice's
header fields, line items (which continue onto page 2) and totals from the
page text. It then recomputes every figure and checks it.

- Features: `document::pdf::open`, `pageCount`, `pages[*].text`,
  `regex_find`, and the quantified filter `[? all filter …]`.
- Module: PDF.

```sh
./bin/ferret-examples run examples/documents/pdf-extraction/main.fql
```

Expected output (abbreviated):

```
{"pages":2,"invoice":"INV-2024-0042","date":"2024-05-14","customer":"Globex Corporation","items":[…],"totals":{"subtotal":154.99,"tax":31,"total":185.99},"checks":{"linesMatchSubtotal":true,"quantitiesMatchAmounts":true,"taxMatchesRate":true,"totalMatches":true}}
```

Text extraction depends on how a PDF positions its text. The PDF module does
not expose document metadata.

## 8. Archive inventory

[archive-inventory/main.fql](archive-inventory/main.fql) lists a release
shipped as `.zip` and as `.tar.gz` without extracting either. It compares the
two archives and reads `manifest.json` from inside the zip. The manifest is
checked against the real entries: a missing file, a wrong size and an
unlisted file are reported.

- Features: `archive::list`, `archive::read(…, { as: "string" })`, and entry
  metadata (`size`, `compressedSize`, `mode`, `modTime`).
- Module: Archive.

```sh
./bin/ferret-examples run examples/documents/archive-inventory/main.fql
```

Expected output (abbreviated):

```
{"release":"tool 1.4.0","archives":[{"file":"release.zip","format":"zip","entries":8,"files":5,"directories":3,"bytes":365,"compressedBytes":279,…},{"file":"release.tar.gz","format":"tar.gz","entries":7,…}],"onlyInZip":["release/config/extra.yaml"],…,"manifest":{"listed":4,"missing":["release/LICENSE"],"wrongSize":[…],"unlisted":["release/config/extra.yaml"]},"timestamps":["2024-05-01T12:00:00Z"]}
```

Archive options reject unknown fields, so a script cannot raise the host's
entry-size limit.

## Known issues

- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  reports that group the same rows twice iterate a copy (`rows[*]`).
- [MontFerret/ferret#1159](https://github.com/MontFerret/ferret/issues/1159):
  backslash escapes are kept in string literals. The TOML example matches
  brackets with `[[]` and `[]]`.
- [MontFerret/ferret#1161](https://github.com/MontFerret/ferret/issues/1161):
  a grouped `collect` in a nested loop over `x ?? []` panics. The JSON
  example flattens the rows first and groups them in a separate loop.
- [MontFerret/contrib#160](https://github.com/MontFerret/contrib/issues/160):
  the XLSX module reads untyped numeric `0` and `1` cells as Booleans. The
  budget workbook has no such values. The multi-format showcase converts
  them explicitly.

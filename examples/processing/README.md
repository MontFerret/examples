# Data processing

These examples clean, validate, combine and summarize realistic records. Each
one is a directory with a `main.fql` and its input files. Build with
`make build` and run the commands from the repository root. Results are JSON
on stdout. Inputs are read with `io::fs::read`, which resolves paths from the
script's directory.

Ferret does not promise an object key order. Objects with more than eight
keys can print their keys in a different order on each run. Compare results
as JSON values, not as text.

## 1. Normalization

[normalization/main.fql](normalization/main.fql) turns a messy CSV export
into typed customer records. It trims and title-cases names, parses amounts
with thousands separators, tries several date layouts, and maps country
aliases to codes. Fields that are missing or that cannot be converted are
listed with their raw values.

Features: `csv::decode`, user functions, `split`/`join`, `datetime::parse`
with `?`, the first match from a subquery (`arrays::first`), and inline
filters (`[* filter …]`).

```sh
./bin/ferret-examples run examples/processing/normalization/main.fql
```

Expected output (abbreviated):

```
{"customers":[{"id":1,"name":"Ada Lovelace","email":"ada@example.com","signup":"2024-03-05","spend":1200.5,"country":"GB"},…],"issues":[{"id":2,"field":"email","problem":"missing","value":""},…],"completeRecords":1,"totalSpend":1542.5}
```

## 2. Validation

[validation/main.fql](validation/main.fql) checks sign-ups against rules
stored as data: required fields, email format, integer age with a minimum,
allowed values, and list types. Every failure is collected per record and
counted per rule.

- Features: `match` with object patterns and guards, `is_int`/`is_array`, the
  regular-expression operator `=~`, and `collect … with count into`.
- Parameter: `minAge` (required).

```sh
./bin/ferret-examples run examples/processing/validation/main.fql --param minAge=18
```

Expected output (abbreviated):

```
{"checked":6,"valid":["s1"],"invalid":[{"record":"s2","failures":[…]},…],"failuresByRule":[{"rule":"age.integer","failed":2},…]}
```

## 3. Reconciliation

[reconciliation/main.fql](reconciliation/main.fql) matches a ledger CSV
against a bank statement in JSON. Amounts are compared in integer cents and
dates within a tolerance. The report lists amount and date mismatches,
duplicate payments, and entries missing on either side.

- Features: grouping bank entries by normalized reference, a lookup object
  built with `object::from_entries`, `datetime::diff`, object spread
  (`{ ...issue }`), and `arrays::difference`.
- Parameter: `toleranceHours`.

```sh
./bin/ferret-examples run examples/processing/reconciliation/main.fql --param toleranceHours=48
```

Expected output:

```
{"matched":["INV-1001"],"discrepancies":[{"reference":"INV-1002","issue":"amount","ledger":75.5,"bank":75},{"reference":"INV-1003","issue":"date","hoursApart":154},{"reference":"INV-1005","issue":"duplicate","count":2}],"missingInBank":["INV-1004"],"missingInLedger":["FEE-APR"],"totals":{"ledger":565.6,"bank":538.5,"difference":27.1}}
```

## 4. Deduplication

[deduplication/main.fql](deduplication/main.fql) merges contacts from three
sources. Records match on a normalized email, or, when the email is missing,
on the last ten phone digits of a record that has one. Field values follow a
source trust order. Records with equal names but no shared identifier are
flagged for review instead of being merged.

Features: `regex_replace`, `??` chains, `collect … into`, sorting inside a
group, and dynamic member access (`.[field]`).

```sh
./bin/ferret-examples run examples/processing/deduplication/main.fql
```

Expected output (abbreviated):

```
{"records":8,"unique":5,"duplicatesRemoved":3,"contacts":[{"key":"ada@example.com","sources":["c1","c2","c3"],…},…],"needsReview":[{"name":"grace hopper","keys":["c8","grace@example.com"]}]}
```

## 5. ETL pipeline

[etl/main.fql](etl/main.fql) extracts orders (CSV), products (JSON) and
exchange rates (YAML), normalizes and validates each row, and loads a fact
table in USD cents. Rejected rows keep their line number and reason:
duplicate, invalid date, invalid quantity, unknown product, or unsupported
currency.

- Features: three decoders, a guard-only `match` for rejection rules,
  `arrays::slice` to detect repeats, and `collect … aggregate`.
- Modules: CSV, YAML.

```sh
./bin/ferret-examples run examples/processing/etl/main.fql
```

Expected output (abbreviated):

```
{"currency":"USD","loaded":4,"rejected":[{"line":4,"order":"O-3","reason":"unknown product"},…],"facts":[…],"byCategory":[{"category":"Displays","orders":1,"revenue":249.99},{"category":"Peripherals","orders":3,"revenue":192.5}],"total":442.49}
```

## 6. Log analytics

[log-analytics/main.fql](log-analytics/main.fql) parses an HTTP access log
with a regular expression. It groups requests by status class and by route
(numeric ids are replaced with `:id`), and finds slow requests and malformed
lines. Health checks are excluded.

- Features: `regex_find` with array destructuring (`let [a, b] = …`),
  `regex_replace`, `fmt`, `math::mean`, `math::median`, and
  `math::percentile`.
- Parameter: `slowMs`.

```sh
./bin/ferret-examples run examples/processing/log-analytics/main.fql --param slowMs=1000
```

Expected output (abbreviated):

```
{"lines":13,"parsed":12,"malformed":[{"line":8,…}],"statusClasses":[{"class":"2xx","requests":6},…],"routes":[{"route":"GET /api/orders","requests":4,"serverErrors":1,"avgMs":428,"maxMs":1250},…],"latency":{"median":120,"p90":1250}}
```

## 7. Financial transactions

[transactions/main.fql](transactions/main.fql) assigns bank transactions to
categories with case-insensitive glob rules (`like`). It builds monthly
income, spending and net totals with a per-category breakdown. Refunds reduce
spending.

- Features: `like(text, glob, true)`, `datetime::format` for month keys, and
  nested `collect`.
- Parameter: `month` (`2024-03`, `2024-04` or `all`).

```sh
./bin/ferret-examples run examples/processing/transactions/main.fql --param month=all
```

Expected output (abbreviated):

```
{"months":[{"month":"2024-03","income":3200,"spent":298.59,"net":2901.41,…},{"month":"2024-04","income":3200,"spent":1639.73,"net":1560.27,…}],"largestExpenses":[…],"uncategorized":["Unknown Vendor 991"]}
```

## 8. Time-series analysis

[time-series/main.fql](time-series/main.fql) converts readings that carry
different UTC offsets to UTC, drops invalid and duplicate readings, and
builds hourly buckets, including empty hours. It also finds gaps and
computes a three-point moving average.

- Features: `to_datetime(epochSeconds, "s")` for UTC conversion,
  `datetime::add`/`subtract`/`same`/`diff`, inclusive ranges (`0..hours`),
  `arrays::slice` windows, and grouping on a `DateTime` key.
- Parameter: `maxGapMinutes`.

```sh
./bin/ferret-examples run examples/processing/time-series/main.fql --param maxGapMinutes=30
```

Expected output (abbreviated):

```
{"readings":12,"invalid":1,"duplicates":1,"hourly":[{"hour":"08:00","count":4,"min":20,"max":23.5,"mean":21.75},…,{"hour":"10:00","count":0,"min":null,…},…],"gaps":[{"from":"09:45","to":"11:00","minutes":75}],"movingAverage":[…]}
```

## 9. Statistical analysis

[statistics/main.fql](statistics/main.fql) computes count, sum, mean, median,
p90, variance and standard deviation for a dataset. It also finds z-score
outliers and builds a histogram. Ints and floats mix freely and other values
are ignored. An empty dataset and a constant dataset are handled without NaN
or division by zero.

- Features: `math::mean`, `median`, `percentile`, `variance` and `stddev`,
  `typename`-style checks (`is_int`/`is_float`), and conditional
  subqueries.
- Parameter: `dataset` (`latency`, `constant` or `empty`).

```sh
./bin/ferret-examples run examples/processing/statistics/main.fql --param dataset=latency
```

Expected output: `{"dataset":"latency","count":10,"ignored":2,"min":11,"max":95,"sum":216,"mean":21.6,"median":13.5,"p90":23.9,"variance":600.59,"stddev":24.51,"outliers":[{"value":95,"z":3}],"histogram":[…]}`

`math::mean` and the other statistics return NaN for an empty list. JSON
cannot represent NaN ([ferret#1153](https://github.com/MontFerret/ferret/issues/1153)),
so the example checks the count first.

## 10. Dependency analysis

[dependencies/main.fql](dependencies/main.fql) reads a package manifest and
computes:

- direct and transitive dependencies
- the longest dependency chain
- missing packages
- packages that nothing reachable uses
- cycles
- packages shared by several dependents

Features: recursive functions with a visited list, spread in arrays
(`[...seen, dep]`), and optional chaining (`?.`) for undeclared packages.

```sh
./bin/ferret-examples run examples/processing/dependencies/main.fql
```

Expected output:

```
{"root":"app","direct":["config","http","logger"],"transitive":["config","crypto","format","http","logger","missing-lib","tls","yaml"],"depth":3,"missing":[{"package":"missing-lib","requiredBy":["yaml"]}],"unused":["legacy","plugin-a","plugin-b"],"cycles":["plugin-a","plugin-b"],"shared":[…]}
```

## 11. Data anonymization

[anonymization/main.fql](anonymization/main.fql) masks personal data in nested
user records:

- ids become salted SHA-256 pseudonyms
- names become initials
- emails and phone numbers are partly masked
- birth dates are reduced to the year
- streets are removed
- free-text notes are dropped

The output keeps every record's fields and list lengths, and the result
checks this itself. The same salt always gives the same pseudonyms.

- Features: `crypto::sha256`, block functions (`func f(x) { let …; return … }`),
  conditional object spread, `object::has_key`, and quantified comparison
  (`(…) all == true`).
- Parameter: `salt`.

```sh
./bin/ferret-examples run examples/processing/anonymization/main.fql --param salt=demo
```

Expected output (abbreviated):

```
{"users":[{"id":"a914152e640a","name":"A. L.","email":"a***@example.com","phone":"**********18","birthDate":"1815",…},…],"shapePreserved":true}
```

## 12. Change detection

[change-detection/main.fql](change-detection/main.fql) compares two catalog
snapshots by SKU. It reports added and removed records, and field-level
changes with dotted paths for nested objects. `49` and `49.0` compare as
equal.

- Features: recursive flattening, `for [key, value] in object::entries(…)`
  destructuring, `arrays::union`/`intersection`/`difference`, and deep `==`
  on arrays.
- Parameters: `before` and `after`, which are file names in the example
  directory. Paths outside the directory are rejected.

```sh
./bin/ferret-examples run examples/processing/change-detection/main.fql --param before=snapshot-v1.json --param after=snapshot-v2.json
```

Expected output (abbreviated):

```
{"added":["HD-05"],"removed":["CB-04"],"modified":[{"sku":"KB-01","changes":[{"field":"stock","before":120,"after":95}]},{"sku":"MN-03","changes":[…]}],"unchanged":1}
```

## Known Core issues

These examples target Ferret Core `v2.0.0-alpha.64`.

- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  a grouped `collect` overwrites the `let` it iterates. This is fixed on
  `main` but not released. Reports that group the same data more than once
  iterate a copy (`for item in rows[*]`) and say so in a comment.
- [MontFerret/ferret#1159](https://github.com/MontFerret/ferret/issues/1159):
  `"\\"`, `"\""` and `'\''` keep their backslash. Patterns use character
  classes such as `[.]` instead of escapes.
- [MontFerret/ferret#1160](https://github.com/MontFerret/ferret/issues/1160):
  inside `[* …]`, `. in list` is parsed as a property named `in`. The
  dependency example uses `arrays::contains(list, .)`.
- [MontFerret/ferret#1163](https://github.com/MontFerret/ferret/issues/1163):
  `to_int` and `to_float` fail on invalid input, although their comments say
  it becomes 0. The examples rely on the failure and recover with `?` or
  `on error return none`.
- Parameters are required. `@minAge ?? 18` fails when `minAge` is not
  passed, so the documented commands pass every parameter.

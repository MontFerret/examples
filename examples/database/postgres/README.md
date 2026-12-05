# PostgreSQL

These examples need a disposable PostgreSQL server. Start one with `make
database-services` and set `EXAMPLES_POSTGRES` as described in the
[database overview](../README.md#start-the-database-services). Every command
passes `--enable-postgres`. Without that flag `db::postgres` is not
registered.

- Module: `contrib/modules/db/postgres` (`db::postgres::`). Server:
  PostgreSQL 18.7.
- Connection: `db::postgres::open({ uri: @postgres })`. Structured options
  (`host`, `port`, `database`, `user`, `password`, `sslMode`) also work but
  cannot be mixed with `uri`. Unknown options are rejected.
- State: each example drops and recreates its own `ex_*` schema, so it can
  run again. The exceptions are incremental sync, which keeps `ex_sync`
  between runs on purpose, and the showcases.

These examples show where PostgreSQL differs from SQLite:

- numbered placeholders;
- `returning` instead of `lastInsertId`;
- exact `numeric` values;
- real Booleans and timestamps;
- a transaction that stays aborted after a failed statement.

## 1. Connecting and querying

[connecting/main.fql](connecting/main.fql) opens a connection, loads four
cities and queries them with `$1`, `$2` placeholders. A placeholder can
appear in any order. Unicode values round-trip. An unknown open option, a
missing parameter and invalid SQL are ordinary failures that `on error`
replaces. Unquoted column aliases are folded to lower case, so the example
quotes `"atLeast18"`.

```sh
./bin/ferret-examples run examples/database/postgres/connecting/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES"
```

```
{"loaded":4,"server":{"atLeast18":true,"schema":"public"},"between":["Madrid","Lisbon"],"portugal":2,"unicode":{"name":"São Paulo","population":11450000},"errors":["unknown option rejected","parameter $1 has no value","syntax error"],"closed":true}
```

State: `ex_connecting.cities` with four rows.

## 2. Generated identifiers

[generated-ids/main.fql](generated-ids/main.fql) uses an identity column
starting at 1000 and a sequence-backed default. `sql_exec` reports
`rowsAffected`, but `lastInsertId` is always `none` for PostgreSQL.
`insert … returning` with the `sql` dialect returns the generated values,
for one row or for many rows inserted with `unnest`.

```sh
./bin/ferret-examples run examples/database/postgres/generated-ids/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES"
```

```
{"executed":{"rowsAffected":1,"lastInsertId":null},"returned":{"id":1001,"code":"T-0002"},"batch":[{"id":1002,"code":"T-0003","title":"New laptop"},{"id":1003,"code":"T-0004","title":"Desk move"}],"updated":[{"id":1002,"title":"NEW LAPTOP"},{"id":1003,"title":"DESK MOVE"}],"total":4}
```

State: `ex_generated_ids.tickets` with four rows.

## 3. Customer reporting

[customer-reporting/main.fql](customer-reporting/main.fql) joins four tables
and aggregates revenue per customer and category since a date. `sum` and
`avg` over `numeric` arrive as exact decimal strings. FQL converts them to
integer cents, nests the categories under each customer, and ranks the
customers. A separate anti-join lists idle customers.

- Parameter: `since` (required), an ISO date.

```sh
./bin/ferret-examples run examples/database/postgres/customer-reporting/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES" --param since=2024-02-01
```

```
{"since":"2024-02-01","customers":[{"name":"Chen","tier":"pro","revenue":148.88,"categories":[{"category":"hardware","orders":1,"units":4,"revenue":"139.88","avgPrice":"34.97"},{"category":"service","orders":1,"units":1,"revenue":"9.00","avgPrice":"9.00"}]},{"name":"Ada","tier":"pro","revenue":108,"categories":[…]},{"name":"Brian","tier":"free","revenue":19.95,"categories":[…]}],"idle":["Dana"],"revenueType":"String","totalRevenue":276.83}
```

## 4. Native data types

[native-types/main.fql](native-types/main.fql) round-trips PostgreSQL types
and prints each Ferret type:

| Type | Ferret value |
|---|---|
| `bigint` (2^63−1) | `Int`, exact |
| `numeric(30,10)` | exact `String` |
| `double precision` | `Float` |
| `boolean` | `Boolean` |
| `bytea` | `Binary`, including the empty value |
| `timestamptz` and `date` | `DateTime` |
| `jsonb` | `Binary` (decoded with `to_string` and `encoding::json_parse`) |
| `uuid` | `String` |
| NULL | `none` |

A `DateTime` parameter binds as a timestamp. Timestamps arrive in the host's
local time zone, so the example compares instants with `datetime::diff`
instead of printing text. `0.1 + 0.2` is exact for `numeric` and not for
`float8`.

```sh
./bin/ferret-examples run examples/database/postgres/native-types/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES"
```

Expected output (abbreviated):

```
{"bigint":{"value":9223372036854775807,"type":"Int"},"numeric":{"value":"12345678901234567890.0123456789","type":"String"},…,"timestamptz":{"type":"DateTime","epochSeconds":1772600767,"sameInstant":true},"date":{"type":"DateTime","epochHours":492384},"jsonb":{"type":"Binary","decoded":{"tags":["a","b"]}},…,"arithmetic":{"exact":"0.3","approx":0.30000000000000004}}
```

## 5. Transactional ledger

[transactional-ledger/main.fql](transactional-ledger/main.fql) moves money
between accounts with double-entry bookkeeping. Each transfer locks both
accounts with `select … for update`, in a fixed order, and then either
commits two balance updates and two journal entries, or rolls back with a
reason. Afterwards the program checks the invariants:

- the total of all balances is unchanged;
- the journal nets to zero;
- each balance minus its journal entries equals its opening balance.

- Parameter: `transfers` (required), a JSON list of
  `{id, from, to, cents}`.

```sh
./bin/ferret-examples run examples/database/postgres/transactional-ledger/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES" --param 'transfers=[{"id":"t1","from":"savings","to":"rent","cents":95000},{"id":"t2","from":"cash","to":"rent","cents":60000},{"id":"t3","from":"cash","to":"nowhere","cents":100}]'
```

```
{"results":[{"id":"t1","status":"committed","reason":null},{"id":"t2","status":"rolled back","reason":"insufficient funds"},{"id":"t3","status":"rolled back","reason":"unknown account"}],"balances":[{"account":"cash","balance":500},{"account":"rent","balance":950},{"account":"savings","balance":250}],"invariants":{"totalCents":170000,"journalNet":0,"entries":2,"openingBalancesIntact":true}}
```

State: `ex_ledger.accounts` and `ex_ledger.entries` hold only the committed
transfers.

## 6. Constraint handling

[constraint-handling/main.fql](constraint-handling/main.fql) triggers unique
and foreign-key violations:

- **Outside a transaction**, each statement fails on its own, and
  `on conflict do nothing` avoids the error altogether.
- **Inside a transaction**, PostgreSQL aborts the whole transaction after
  the first failure. Catching the error in FQL does not restore it: the next
  statement fails too, and only `rollback` ends it.
- **With a savepoint**, `rollback to savepoint` discards only the failed
  statement, and the transaction commits.

```sh
./bin/ferret-examples run examples/database/postgres/constraint-handling/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES"
```

```
{"standalone":{"duplicateEmail":"unique violation","missingAuthor":"foreign key violation","skipped":0},"aborted":{"first":1,"failed":"unique violation","next":"transaction is aborted","rolledBack":true},"recovered":{"failed":"foreign key violation","post":1,"committed":true},"users":[{"id":1,"email":"ada@example.com"},{"id":20,"email":"grace@example.com"}],"posts":[{"id":1,"author":20,"title":"Notes on the engine"}]}
```

## 7. Incremental synchronization

[incremental-sync/main.fql](incremental-sync/main.fql) synchronizes a JSON
catalog into a table. FQL compares the file with one snapshot of the table
and classifies each product as insert, update or unchanged. One upsert
writes only the changes. Its `where … is distinct from` clause keeps a
replay from rewriting an identical row or bumping its version. Products
missing from the source are reported, never deleted.

- Parameter: `source` (required): `catalog-v1.json` or `catalog-v2.json`,
  read from the example directory.
- State: `ex_sync.products` persists between runs. Running the same file
  again reports everything unchanged and writes nothing.

```sh
./bin/ferret-examples run examples/database/postgres/incremental-sync/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES" --param source=catalog-v1.json
./bin/ferret-examples run examples/database/postgres/incremental-sync/main.fql --enable-postgres --param postgres="$EXAMPLES_POSTGRES" --param source=catalog-v2.json
```

On a fresh database, the second command prints:

```
{"source":"catalog-v2.json","summary":{"inserted":1,"updated":2,"unchanged":1},"changes":[{"sku":"CB-03","version":2},{"sku":"HD-04","version":1},{"sku":"KB-01","version":2}],"missingFromSource":[],"table":[…]}
```

## Known issues

- [MontFerret/contrib#172](https://github.com/MontFerret/contrib/issues/172):
  `json`, `jsonb` and `xml` arrive as `Binary`. Timestamps use the host's
  local time zone, and the numeric and array mappings are undocumented.
- [MontFerret/contrib#173](https://github.com/MontFerret/contrib/issues/173):
  the host cannot restrict connection destinations. The module is
  registered only with `--enable-postgres`.
- [MontFerret/ferret#1171](https://github.com/MontFerret/ferret/issues/1171):
  a connection stored in an array or object literal is never closed.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  customer reporting groups a copy (`rows[*]`).

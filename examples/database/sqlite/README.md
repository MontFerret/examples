# SQLite

SQLite runs inside the runner, so these examples need no service, network
or file access. Build with `make build` and run the commands from the
repository root. Results are JSON on stdout.

- Module: `contrib/modules/db/sqlite` (`db::sqlite::`), always registered.
- Policy: memory-only. `memory: true` opens a private database for the run.
  A `uri` with `mode=memory&cache=shared` names a database that several
  handles in the same process can share, but only while at least one handle
  is open. Paths and file URIs are rejected.
- State: every in-memory database disappears when its last handle closes.
  The only lasting effect of these examples is their output.

See the [database overview](../README.md) for dialects, binding,
transactions and types. Ferret does not promise an object key order, so
compare results as JSON values.

## 1. Getting started

[getting-started/main.fql](getting-started/main.fql) creates a database,
defines a table, inserts three books with bound parameters and reads them
back in SQL order.

- Features: `db::sqlite::open`/`close`, `sql_exec` metadata, `sql` rows, a
  `for` loop of inserts, `order by`.

```sh
./bin/ferret-examples run examples/database/sqlite/getting-started/main.fql
```

```
{"tableCreated":true,"insertedIds":[1,2,3],"books":[{"id":2,"title":"Structure and Interpretation of Computer Programs","year":1985},{"id":1,"title":"The Pragmatic Programmer","year":1999},{"id":3,"title":"The Go Programming Language","year":2015}],"closed":true}
```

## 2. Parameterized queries

[parameterized-queries/main.fql](parameterized-queries/main.fql) binds a
search value and compares `query`, `query one`, `query count` and
`query exists`. A hostile value such as `O'Brien; drop table people` is
matched as text, and the table survives. The modifiers post-process the
rows. They never add `limit` or `count(*)` to the SQL.

- Features: `?` placeholders, the four cardinality forms, `none` for no row.
- Parameter: `search` (required).

```sh
./bin/ferret-examples run examples/database/sqlite/parameterized-queries/main.fql --param "search=O'Brien; drop table people"
```

```
{"loaded":4,"matches":[{"id":2,"name":"O'Brien; drop table people"}],"london":["Ada","Alan"],"first":"Ada","paris":null,"londonCount":2,"parisExists":false,"peopleTotal":4}
```

## 3. CRUD operations

[crud/main.fql](crud/main.fql) inserts, updates, renames and deletes tasks,
and reports `rowsAffected` and `lastInsertId` for each statement.
`lastInsertId` is set only for `insert` and `replace`. A `delete ...
returning` runs with `sql` because `sql_exec` never returns rows.

- Features: a user function that wraps an insert, execution metadata,
  `returning`.

```sh
./bin/ferret-examples run examples/database/sqlite/crud/main.fql
```

```
{"created":[1,2,3,4],"updated":{"rowsAffected":2,"lastInsertId":null},"renamed":1,"deleted":2,"noMatch":0,"removed":[{"id":3,"title":"Order vegetarian catering"}],"remaining":[{"id":1,"title":"Write the report","status":"open","priority":2}]}
```

## 4. Customer analytics

[customer-analytics/main.fql](customer-analytics/main.fql) joins customers
and orders in SQL, with a left join so customers without orders still
appear. FQL then segments customers by spend, applies a runtime
order-count threshold, groups by region and picks the top customer.

- Features: SQL `group by` and `coalesce`, `object::merge`, `collect … into`,
  inline filters, `sort … limit`.
- Parameter: `minOrders` (required).

```sh
./bin/ferret-examples run examples/database/sqlite/customer-analytics/main.fql --param minOrders=2
```

```
{"seeded":[5,9],"inactive":["Dana"],"segments":[{"segment":"bronze","names":["Dana","Eli"]},{"segment":"gold","names":["Ada"]},{"segment":"silver","names":["Brian","Chen"]}],"regions":[{"region":"North","customers":["Ada"],"revenue":245.5},{"region":"South","customers":["Brian","Eli"],"revenue":90}],"topCustomer":{"name":"Ada","spend":245.5,"lastOrder":"2024-03-02"}}
```

## 5. Transactional inventory

[transactional-inventory/main.fql](transactional-inventory/main.fql)
reserves stock for every line of an order in one transaction. Each line is
a guarded `update … where quantity >= ?`, so checking and decrementing stock
is one atomic statement. If any line cannot be reserved, the transaction is
rolled back and no stock changes. Malformed requests are rejected before a
transaction starts.

- Features: `db::sqlite::begin`/`commit`/`rollback`, check constraints,
  validation with `is_int`/`is_float`, a block function.
- Parameter: `order` (required), a JSON list of `{sku, quantity}`.

```sh
./bin/ferret-examples run examples/database/sqlite/transactional-inventory/main.fql --param 'order=[{"sku":"PEN","quantity":3},{"sku":"INK","quantity":5}]'
```

```
{"order":{"status":"rejected","lines":[{"sku":"PEN","reserved":true},{"sku":"INK","reserved":false}]},"stock":[{"sku":"INK","quantity":4},{"sku":"PAD","quantity":0},{"sku":"PEN","quantity":10}],"reservations":[]}
```

With `quantity: 2` for INK the order is reserved: PEN drops to 7, INK to 2,
and two reservations are stored.

## 6. Transaction recovery

[transaction-recovery/main.fql](transaction-recovery/main.fql) shows four
failure paths on a shared-memory database:

1. A check constraint fails half way through a transfer, and an explicit
   rollback undoes the credit that already happened.
2. A duplicate-key insert fails but the transaction stays usable, so the
   next insert commits. This is SQLite behaviour; PostgreSQL differs.
3. A finished transaction rejects further queries.
4. Closing a connection with an open transaction rolls it back. A second
   handle keeps the shared database alive and checks the result.

- Features: `on error return`, `is_string`, block functions, a named
  shared-memory database.

```sh
./bin/ferret-examples run examples/database/sqlite/transaction-recovery/main.fql
```

```
{"transfer":{"debit":"check constraint failed","outcome":"rolled back"},"partial":{"bad":"duplicate key","inserted":1,"committed":true},"finished":"transaction is finished","abandoned":{"inserted":1,"closed":true},"accounts":[{"id":"alice","balance":100},{"id":"bob","balance":20},{"id":"carol","balance":5}]}
```

## 7. Database isolation

[database-isolation/main.fql](database-isolation/main.fql) shows how
handles relate to databases:

- Two `memory: true` handles do not see each other's tables.
- Two handles on the same shared URI do.
- A shared database disappears when its last handle closes.
- The memory-only policy rejects a file path and a file URI.

```sh
./bin/ferret-examples run examples/database/sqlite/database-isolation/main.fql
```

```
{"private":{"firstHasTable":true,"secondHasTable":false},"sharedRead":"visible to every handle","sharedAfterLastClose":false,"fileBacked":["rejected","rejected"]}
```

## 8. Native value conversion

[value-conversion/main.fql](value-conversion/main.fql) stores and reads back
several kinds of value, printing each one's Ferret type: an integer above
2^53, a negative real, Unicode and empty text, binary and empty binary, a
boolean, and NULLs. A boolean is stored as the integer 1. Timestamps are
kept as ISO 8601 text and parsed in FQL, because date columns cannot be read
yet.

```sh
./bin/ferret-examples run examples/database/sqlite/value-conversion/main.fql
```

Expected output (abbreviated):

```
{"inserted":8,"converted":[{"label":"large integer","int":{"value":9007199254740993,"type":"Int"},…},…,{"label":"empty binary",…,"blob":{"text":"","type":"Binary"}},{"label":"boolean true","int":{"value":1,"type":"Int"},…},…],"storage":[…],"largeIntegerExact":true,"timestamp":{"text":"2026-03-04T05:06:07Z","parsed":"DateTime"}}
```

## Known issues

- [MontFerret/contrib#170](https://github.com/MontFerret/contrib/issues/170):
  with `memory: true`, each pooled connection has its own database. While a
  transaction holds the first connection, a query on the parent handle runs
  on an empty database ("no such table"). The examples finish each
  transaction before using the parent handle again. With a shared-cache URI,
  a parent read during another handle's uncommitted write waits until the
  run's deadline instead of failing.
- [MontFerret/contrib#171](https://github.com/MontFerret/contrib/issues/171):
  DATE, DATETIME and TIMESTAMP columns fail with `unsupported SQLite value
  type time.Time`, and `DateTime` parameters are rejected. Store ISO 8601
  text.
- [MontFerret/ferret#1172](https://github.com/MontFerret/ferret/issues/1172):
  `a ? b : c ? d : e` groups from the left. Customer analytics parenthesizes
  the nested branch.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  customer analytics groups a copy (`segmented[*]`).

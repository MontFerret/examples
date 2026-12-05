# Databases

These examples read and write relational and key-value databases from FQL.
SQL and Redis commands do the storage work, and FQL validates, combines and
reshapes the results.

- [SQLite](sqlite/README.md): runs in process with in-memory databases. No
  service is needed, so these examples are part of `make verify`.
- [PostgreSQL](postgres/README.md): a server reached over the network. Enable
  it with `--enable-postgres`.
- [Redis](redis/README.md): a server reached over the network. Enable it with
  `--enable-redis`.

The [showcase](../showcase/README.md) section has three larger database
programs: order processing, multi-source synchronization and a cached
product catalog.

## Start the database services

The PostgreSQL and Redis examples need disposable servers. With Docker:

```sh
make database-services
```

This starts PostgreSQL 18.7 and Redis 8.12.1 from pinned images. Both listen
on loopback only, keep no data on disk, and are removed when you press
Ctrl+C. The credentials are synthetic fixture values from
[scripts/database.env](../../scripts/database.env). In another terminal:

```sh
export EXAMPLES_POSTGRES='postgres://ferret:fixture-only-password@127.0.0.1:5432/examples?sslmode=disable'
export EXAMPLES_REDIS='redis://127.0.0.1:6379/0'
```

The commands in the subcategory READMEs use these variables.

> [!WARNING]
> Never point the examples at a database you care about. Each PostgreSQL
> example drops and recreates its own `ex_*` schema, and the Redis examples
> delete the keys they write under the prefix you pass.

## SQL and FQL responsibilities

Let the database do what it does best: joins over indexed columns,
aggregation, constraints, transactions and atomic updates. Use FQL for what
comes after: validating input, comparing data from several sources,
grouping for presentation, and decisions that depend on runtime parameters.
[customer-analytics](sqlite/customer-analytics/main.fql) and
[customer-reporting](postgres/customer-reporting/main.fql) show the split.

## Query and execution dialects

Every database query is a Ferret query expression:

```fql
let rows = query `select id, name from users where city = ?` in db using sql with { params: ["London"] }
let one  = query one `select name from users where id = ?` in db using sql with { params: [1] }
let n    = query count `select id from users` in db using sql
let any  = query exists `select id from users where admin` in db using sql
let meta = query one `update users set active = false where id = ?` in db using sql_exec with { params: [1] }
```

| Dialect | Module | Runs | Returns |
|---|---|---|---|
| `sql` | SQLite, PostgreSQL | a statement that produces rows | one object per row, keyed by column name |
| `sql_exec` | SQLite, PostgreSQL | a statement for its effect | `[{rowsAffected, lastInsertId}]` and never rows, even with `returning` |
| `redis` | Redis | read-only commands only | the reply |
| `redis_exec` | Redis | any command | the reply |

`query one`, `query count` and `query exists` do not rewrite your SQL. The
module runs the whole statement, loads every row, and then Ferret takes the
first row, counts the rows, or checks that there is at least one. Use SQL
`limit`, `count(*)` or `exists` when the table is large. Results are loaded
in full, not streamed. Use `order by` whenever the order matters.

The `redis` dialect checks each command against the server's `COMMAND`
metadata and rejects any command that is not marked read-only. `ping` is
not marked read-only, for example. Use `redis_exec` for writes and
administrative commands.

## Parameter binding

- **SQL** uses positional parameters only: `?` in SQLite and `$1`, `$2`, … in
  PostgreSQL, passed as `with { params: [...] }`. Every value is bound
  separately, so quotes or semicolons in a value never change the statement
  ([parameterized-queries](sqlite/parameterized-queries/main.fql)). Values are
  scalars. Pass a list as one PostgreSQL array or JSON literal.
- **Redis** uses named bindings, `$name`, passed as `with { name: ... }`:
  - A standalone `$name` is one argument, whatever it contains: spaces,
    quotes, `$`, Unicode or line breaks.
  - Text around a binding, as in `user:$id`, builds a single argument.
  - `$keys...` spreads a list into separate arguments.
  - Single or double quotes keep literal whitespace together.
  - `\$` is a literal dollar sign.

  The template is compiled into an argument list, never into a command
  string ([key-value](redis/key-value/main.fql)).

## Transactions, ownership and cleanup

`db::sqlite::begin(db)` and `db::postgres::begin(db)` return a transaction
handle that accepts the same queries as the connection. `commit` or
`rollback` ends it, and a finished transaction rejects further use.

Connections and transactions are host resources owned by the execution that
opened them. When the run ends, whether it succeeded, failed or was
cancelled, Ferret closes them. An open transaction is then rolled back, and
the connection pool is closed. The examples still call `commit`, `rollback`
and sometimes `close` explicitly, because a program should say what it
means. `close` can be called more than once.

A connection passed in by the host is borrowed, and the run does not close
it. The lifecycle tests in
[internal/runtime](../../internal/runtime/sqlite_lifecycle_test.go) check
every case against the database itself: persisted rows, released locks,
server connection counts and Redis client lists.

PostgreSQL and SQLite behave differently after a failed statement inside a
transaction:

- **SQLite** keeps the transaction usable
  ([transaction-recovery](sqlite/transaction-recovery/main.fql)).
- **PostgreSQL** aborts it. Catching the error with `on error` does not make
  it usable again: every later statement fails, and only `rollback` ends it
  cleanly. A savepoint lets you undo just the failed statement
  ([constraint-handling](postgres/constraint-handling/main.fql)).

Nothing in FQL retries a write automatically. Retrying a non-idempotent
statement is an application decision. The sync examples are written so that
running them again is safe.

## Native type conversion

| Database value | SQLite | PostgreSQL | Redis |
|---|---|---|---|
| NULL / nil | `none` | `none` | `none` |
| integer | `Int`, exact to 64 bits | `Int` | `Int` |
| floating point | `Float` | `Float` (`double precision`) | `Float` (RESP3 double) |
| decimal | n/a | `numeric` → exact decimal `String` | n/a |
| boolean | stored as `Int` 0/1 | `Boolean` | `Boolean` (RESP3) |
| text | `String` | `String` (also `uuid`, arrays as literals) | `String` (bulk strings too) |
| binary | `Binary` | `Binary` (`bytea`, and also `json`, `jsonb`, `xml`) | `String` |
| date / time | error (use ISO 8601 text) | `DateTime` in the host's local zone | n/a |
| map / array | n/a | n/a | `Object` / `Array` |

JSON output cannot tell `Int` from `Float` or `String` from `Binary`. The
[SQLite](sqlite/value-conversion/main.fql) and
[PostgreSQL](postgres/native-types/main.fql) conversion examples print
`typename(...)` next to each value.

## Security boundaries

| Transport | What restricts it |
|---|---|
| SQLite | The host registers it with `WithMemoryOnly()`, so `path` and file-backed `uri` values are rejected. File access would otherwise bypass Ferret's rooted, read-only filesystem, because the module opens OS paths directly. |
| PostgreSQL | Nothing in Ferret. The module connects to any host, port or unix socket the program names. Ferret's HTTP network policy and `--allow-loopback` do **not** apply. The module is registered only with `--enable-postgres`. |
| Redis | The same as PostgreSQL (`redis://` and `rediss://` URLs only). Registered only with `--enable-redis`. |

The host cannot restrict where PostgreSQL or Redis connect
([MontFerret/contrib#173](https://github.com/MontFerret/contrib/issues/173)).
Enable these modules only for programs you trust, and run them where only
the intended servers are reachable. The verification uses isolated
containers. Connection URLs are passed as parameters and are never logged
by the runner, and connection errors do not include the password. The
FQL source line shown in an error is the program's own text, so keep
credentials in parameters, not in source.

## Known issues

These are defects in the modules or in Core, found while building these examples:

- [MontFerret/ferret#1171](https://github.com/MontFerret/ferret/issues/1171):
  handles stored in an array or object literal are never closed, which
  leaks connections. The examples bind each handle to its own `let`.
- [MontFerret/ferret#1167](https://github.com/MontFerret/ferret/issues/1167):
  a Redis `options { timeout }` deadline fails the whole run instead of
  reaching `on error`.
- [MontFerret/contrib#170](https://github.com/MontFerret/contrib/issues/170):
  `memory: true` SQLite databases are per pooled connection. Do not query the
  parent handle while a transaction is open.
- [MontFerret/contrib#171](https://github.com/MontFerret/contrib/issues/171):
  SQLite DATE, DATETIME and TIMESTAMP columns cannot be read.
- [MontFerret/contrib#172](https://github.com/MontFerret/contrib/issues/172):
  PostgreSQL `json`, `jsonb` and `xml` arrive as `Binary`.
- [MontFerret/contrib#173](https://github.com/MontFerret/contrib/issues/173):
  no destination policy for PostgreSQL and Redis.
- [MontFerret/ferret#1172](https://github.com/MontFerret/ferret/issues/1172):
  chained `?:` groups from the left. Parenthesize nested branches.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  a grouped `collect` overwrites the `let` it iterates. The examples group a
  copy (`rows[*]`).
- [MontFerret/ferret#1159](https://github.com/MontFerret/ferret/issues/1159):
  `\"` and `\\` keep their backslash in string literals. The examples use
  backtick strings or parameters for such values.

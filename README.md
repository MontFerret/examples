# Ferret Examples

Run small FQL programs and explore how Ferret v2 handles parameters, collections,
local files, web APIs, HTML pages, browsers, and functions supplied by an
application.

## Build and run

Build and run from a clone of this repository with Go 1.26 or later.

```sh
make build
./bin/ferret-examples run examples/basics/hello.fql
./bin/ferret-examples run examples/basics/parameters.fql --param name=Ada
```

Each successful run prints a JSON result. Repeat `--param key=value` for
multiple parameters. Valid JSON values keep their type, and other values
become strings. Quote values for your shell, for example `--param 'items=[1,2]'`.
Use `--timeout 10s` to set a deadline. The runner has no default execution
deadline.

## Examples

The examples form a learning path. Each category README explains what an
example teaches, its parameters, and its expected output.

1. [Basics](examples/basics/README.md): values and parameters, a shopping
   cart, pattern matching, defaults, functions, recursion, error handling, and
   mutable state.
2. Data: [filter.fql](examples/data/filter.fql) and
   [group.fql](examples/data/group.fql) introduce filtering, sorting, and
   grouping.
3. [Collections](examples/collections/README.md): ranking, joins, grouped
   reports, pagination, normalization, search, and matrices.
4. Files: [csv/main.fql](examples/data/csv/main.fql) reads a sibling file and
   decodes CSV.
5. Embedding: [host-function.fql](examples/advanced/host-function.fql) calls the
   host function `demo::greet`.
6. [Data processing](examples/processing/README.md): normalization,
   validation, reconciliation, deduplication, ETL, logs, transactions,
   time series, statistics, dependencies, anonymization, and change detection.
7. [Files and configuration](examples/files/README.md): inventory,
   classification, duplicate files, configuration merging and validation, and
   a project analyzer.
8. [Documents](examples/documents/README.md): CSV, JSON, YAML, TOML, XML,
   Excel, PDF, and archives.
9. [HTTP and REST](examples/http/README.md): requests, reusable REST
   clients, pagination, aggregation, request bodies, error handling, retries,
   and content negotiation.
10. [Static scraping](examples/scraping/README.md): HTML parsing, CSS and
    XPath selection, query expressions, product and table extraction,
    articles, links, robots.txt, and sitemaps.
11. [Browser automation](examples/browser/README.md): JavaScript-rendered
    pages, waiting, forms, navigation, infinite scrolling, network events,
    cookies, frames, screenshots, and PDFs.
12. [Databases](examples/database/README.md): SQLite, PostgreSQL and Redis
    queries, parameter binding, transactions and rollback, constraints,
    type conversion, upserts, sorted sets, expiring sessions, and streams.
13. [Showcase](examples/showcase/README.md): a multi-format ETL pipeline, an
    application log analyzer, a website audit, a news digest, a dynamic
    product catalog, order processing, multi-source data synchronization,
    and a cached product catalog.

Pass any source file to `run` using a relative or absolute path. Relative FQL
file reads resolve from the script's directory, so you can keep assets beside
the script.

## Web examples

The HTTP, scraping and browser examples read a local fixture website instead
of the internet. Start it with `make fixtures` (http://127.0.0.1:8080), then
pass its address:

```sh
./bin/ferret-examples run examples/http/rest-client/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

- Ferret's network policy denies loopback by default. `--allow-loopback`
  opens 127.0.0.1 and ::1 only; private and link-local networks stay denied.
- `--cdp <url>` registers a browser driver for a **dedicated** Chromium
  endpoint, and `--browser-origin <origin>` restricts it to the listed
  origins. Without `--cdp`, no browser is used. Ordinary examples run without
  Chrome or Chromium installed.
- `make verify-browser` runs the browser examples in Docker against a pinned
  Chromium image.

Use static parsing for server-rendered HTML. Use the browser when content is
built by JavaScript or needs clicks, navigation or cookies.

## Database examples

SQLite examples run in process with in-memory databases and need nothing
else. File-backed SQLite is disabled. PostgreSQL and Redis are network
capabilities that the runner registers only on request:

```sh
make database-services
./bin/ferret-examples run examples/database/redis/leaderboard/main.fql --enable-redis --param redis=redis://127.0.0.1:6379/0 --param prefix=demo
```

`--enable-postgres` and `--enable-redis` let a program connect to **any**
PostgreSQL or Redis server it names. Ferret's network policy and
`--allow-loopback` do not cover them. Use them only with trusted programs
and disposable servers. `make verify-database` runs the database tests
against pinned containers. See the [database README](examples/database/README.md).

## Connect a Wire client

```sh
./bin/ferret-examples serve --wire-addr 127.0.0.1:9137
./bin/ferret-examples run examples/data/group.fql --wire
```

The app reports the listening address on stderr. If you omit `--wire-addr`, the
OS chooses a free port on loopback. Use `serve` to keep the endpoint open for a
client, or `run --wire` to expose it only during the local invocation. A short
query may finish before you can connect. Wire clients can run or debug their
own FQL sessions. Stop a running command with Ctrl+C.

Wire is intended for trusted local development. The [embedding guide](docs/embedding.md)
covers the runtime configuration, adding examples, and running a client.

- [Ferret documentation](https://ferretlang.org/docs/)
- [Wire integration](https://github.com/MontFerret/wire)
- [Official Ferret CLI](https://github.com/MontFerret/cli)

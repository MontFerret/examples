# Ferret Examples

Run small FQL programs and explore how Ferret v2 handles parameters, collections,
local files, and functions supplied by an application.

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
9. [Showcase](examples/showcase/README.md): a multi-format ETL pipeline and an
   application log analyzer.

Pass any source file to `run` using a relative or absolute path. Relative FQL
file reads resolve from the script's directory, so you can keep assets beside
the script.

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

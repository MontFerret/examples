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

| Category | Example | Demonstrates |
| --- | --- | --- |
| Basics | [hello.fql](examples/basics/hello.fql) | Returning a value |
| Basics | [parameters.fql](examples/basics/parameters.fql) | Reading `@name` with `--param name=Ada` |
| Data | [filter.fql](examples/data/filter.fql) | Filtering, sorting, and projecting a collection |
| Data | [group.fql](examples/data/group.fql) | Grouping records and summing values |
| Data | [csv/main.fql](examples/data/csv/main.fql) | Reading a sibling file and decoding CSV |
| Advanced | [host-function.fql](examples/advanced/host-function.fql) | Calling the host function `demo::greet` |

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

# Embedding Ferret in Go

## Compose the Native engine

[internal/runtime/engine.go](../internal/runtime/engine.go) is the composition
point. `runtime.New(root, log, config)` builds a `Host` that owns one Native
engine and the HTML drivers registered in it. It calls `ferret.New`, inherits
the full Native standard library, and registers published Contrib modules
through a single `WithModules` call:

| Module | Version | Namespace |
|---|---|---|
| `contrib/modules/csv` | `v1.0.0-rc.20` | `csv::` |
| `contrib/modules/yaml` | `v1.0.0-rc.18` | `yaml::` |
| `contrib/modules/toml` | `v1.0.0-rc.18` | `toml::` |
| `contrib/modules/xml` | `v1.0.0-rc.18` | `xml::` |
| `contrib/modules/archive` | `v1.0.0-rc.7` | `archive::` |
| `contrib/modules/document/xlsx` | `v1.0.0-rc.12` | `document::xlsx::` |
| `contrib/modules/document/pdf` | `v1.0.0-rc.12` | `document::pdf::` |
| `contrib/modules/net/rest` | `v1.0.0-rc.15` | `net::rest::` |
| `contrib/modules/web/html` | `v1.0.0-rc.30` | `web::html::` (plus legacy global names) |
| `contrib/modules/web/article` | `v1.0.0-rc.19` | `web::article::` |
| `contrib/modules/web/robots` | `v1.0.0-rc.18` | `web::robots::` |
| `contrib/modules/web/sitemap` | `v1.0.0-rc.18` | `web::sitemap::` |
| `contrib/modules/db/sqlite` | `v1.0.0-rc.16` | `db::sqlite::` (memory-only) |
| `contrib/modules/db/postgres` | `v1.0.0-rc.13` | `db::postgres::` (only with `Config.Postgres`) |
| `contrib/modules/db/redis` | `v1.0.0-rc.6` | `db::redis::` (only with `Config.Redis`) |

Each constructor returns a Native module that registers its own namespaces
during engine bootstrap. The archive, XLSX and PDF modules open files by path
through the session's Ferret filesystem. They therefore read only below the
session root, and the read-only policy applies to them as well. The archive
module's 64 MiB entry and buffer limits and the PDF module's 64 MiB buffer
limit are the module defaults, and FQL options cannot raise them. The XLSX
module brings in excelize, which requires newer `golang.org/x/net`,
`golang.org/x/text` and `golang.org/x/crypto` than the CSV and YAML modules.

The standard library's `io::fs` can read and write files but cannot list
directories or read file metadata
([MontFerret/ferret#1162](https://github.com/MontFerret/ferret/issues/1162)).
The application does not add a host function for this. The filesystem
examples read a manifest of paths instead.

## Network access and HTML drivers

`runtime.Config` carries the host capabilities that local and Wire sessions
share. The CLI builds it once per command from `--allow-loopback`, `--cdp`
and `--browser-origin`, so a Wire client gets the same network policy and
drivers as `run`.

- **Core network policy.** `ferret.WithNetworkOptions` configures the engine's
  network service, which the engine owns and closes. Ferret's default policy
  denies loopback, private and link-local addresses. `AllowLoopback` adds
  `WithAllowLocalhost(true)` and nothing else. `io::net::http` and
  `net::rest` use this service.
- **Memory driver.** The static HTML driver has its own HTTP client, so the
  engine policy does not reach it. The host gives it a transport whose dialer
  applies the same address rules to every resolved connection, including
  redirects. The transport does not read proxy settings from the
  environment. It also disables the driver's automatic retries so that
  request counts stay deterministic. It is the default HTML driver.
- **CDP driver.** It is registered only when `CDPAddress` is set. There is no
  default endpoint, so the runner never attaches to a personal browser.
  `BrowserOrigins` enables the driver's origin allowlist, which uses
  browser-wide `Fetch` interception. This restricts the whole endpoint, so
  use a dedicated browser. It is request interception, not network isolation:
  WebSockets and some background traffic are not covered.
- **Sitemap module.** `web::sitemap` uses its own HTTP client and ignores the
  engine policy
  ([MontFerret/contrib#163](https://github.com/MontFerret/contrib/issues/163)).
  The host does not wrap it, so the gap stays visible. Treat sitemap URLs as
  reachable from the host until it is fixed.

## Database modules

All three database modules are published Contrib modules registered in
`runtime.New`, with no wrapper or abstraction around them. `run` and `serve`
build the same `runtime.Config`, so a Wire client gets exactly the database
capabilities of a local run.

- **SQLite** is always registered with `sqlitemodule.New(WithMemoryOnly())`.
  It uses the pure-Go modernc.org/sqlite driver, so the build stays free of
  cgo. The module opens `path` and file `uri` values through the operating
  system, not through the session's Ferret filesystem. The memory-only
  policy is therefore what keeps the rooted, read-only filesystem boundary
  intact. It rejects both forms.
- **PostgreSQL and Redis** are added in a second `WithModules` call only
  when `Config.Postgres` or `Config.Redis` is set (`--enable-postgres`,
  `--enable-redis`). Neither module offers a destination policy, and Core's
  network policy covers HTTP only. Once registered, a program can reach any
  server it names, including loopback, private addresses and PostgreSQL
  unix sockets
  ([MontFerret/contrib#173](https://github.com/MontFerret/contrib/issues/173)).
  The host does not intercept `open`. The boundary is the opt-in flag plus
  the environment the runner is placed in. The verification uses isolated
  containers that share one network namespace.
- **Credentials** arrive as session parameters. The runner never logs
  parameters. Module errors name the user and database but not the
  password, and a test checks this.

### Database handle lifetime

Connections and transactions are `runtime.Resource` values. The session
that opened them owns them, and the VM closes them when execution ownership
ends, on success, failure or cancellation. Closing a connection rolls back
its open transactions. A handle the host creates and passes in as a
parameter is borrowed: the VM uses it and never closes it.
[sqlite_lifecycle_test.go](../internal/runtime/sqlite_lifecycle_test.go)
and [database_lifecycle_test.go](../internal/runtime/database_lifecycle_test.go)
check all of this through database-side evidence:

- persisted rows;
- whether a table lock can be taken;
- `pg_stat_activity` backends tagged with `application_name`;
- Redis `CLIENT LIST` entries tagged with `client_name`.

Covered cases include explicit and implicit cleanup, cancellation during
`pg_sleep`, `blpop` and an unbounded SQLite query, finished-transaction
reuse, repeated runs on one engine, evaluation counts at each optimization
level, and concurrent local and Wire sessions.

One gap is recorded rather than worked around. A handle stored in an array
or object literal is never closed
([MontFerret/ferret#1171](https://github.com/MontFerret/ferret/issues/1171)),
and `TestDatabaseCollectionHandleLeakIsRecorded` fails once that changes. An
operation-local Redis timeout ends the whole session
([MontFerret/ferret#1167](https://github.com/MontFerret/ferret/issues/1167)).

### Driver lifetime

The HTML module never closes drivers. `Host.Close` closes the engine first,
after the CLI has settled all local and Wire work, and then closes each
driver. Closing the CDP driver releases its connections and, with an origin
policy, the browser-wide interception. It does not close the browser, which
the host does not own.

Pages are owned by the session that opened them. The VM closes them when the
session ends, whether it succeeded, failed or was cancelled. The browser
tests check that no fixture page remains open after each run.
`cdp.WithManagedPageCleanup` is not used: it disposes every page the driver
owns at once, including pages of concurrent Wire sessions.

## Host functions and shared configuration

`WithFunctionsRegistrar` adds `demo::greet` to the same library. The function
receives the invocation context and a Ferret value. It checks cancellation,
validates the argument as a string, and returns a Ferret string or an error. A
function that uses a host service should pass this context into its I/O and
coordinate any mutable state across sessions.

The engine owns its rooted, read-only Ferret filesystem. Its default root is
the directory from which the CLI was started. The CLI routes Ferret logs to
stderr. The logger writer can be shared by concurrent local and remote
sessions. Add engine-level configuration in this constructor so both paths
receive it.

## Own a local invocation

[internal/runtime/run.go](../internal/runtime/run.go) loads the actual source
bytes and uses the absolute filename as source identity. It compiles a Native
plan, creates a session with parameter bindings and JSON output, runs it, and
calls `Collect` on the returned output. The result of `Run` indicates admission.
`Collect` observes terminal execution, encoding, and resource cleanup errors.
Keep the invocation context alive through collection and close the output,
session, and plan in that order. The CLI reports cleanup failures alongside
execution failures and writes detached JSON after cleanup succeeds.

Local sessions override the filesystem root with the directory of the
absolute path used to open the script. A symlinked script uses the directory
containing the supplied path. Relative script paths resolve from the process
working directory and relative Ferret file reads resolve from the session
root. The application never changes the process working directory.

## Serve the same engine through Wire

[internal/runtime/wire.go](../internal/runtime/wire.go) borrows the engine with
`uapi.Wrap(engine, version)` and gives the adapter to the official Wire
server. The wrapper exposes the portable Unified API while local execution
uses Native methods. Wire can compile, run, and debug through this adapter.
The endpoint reports the linked Core version. A remote debugging session is a
new session created from the client's source and breakpoint requests. A local
invocation started by `run --wire` has its own independent session.

Wire listens on loopback. For example, start `ferret-examples serve` and pass
the reported `host:port` to the official Go Wire client using
`client.New(ctx, address, client.WithInsecure())`. Use a bounded startup
context and close the client and all handles it opens. See the Wire client
repository for execution and debugger examples.

Remote sessions use the engine's launch-directory filesystem root unless the
client supplies a Unified API session root on the host. They inherit its
read-only policy. Local `--param`, `--timeout`, and the local source directory
apply only to the local session. Wire accepts trusted local clients. Loopback
and the read-only Ferret filesystem are host defaults. The runtime has no
authentication or isolation guarantee for untrusted code.

The CLI waits for Wire's accept loop before starting local execution.
Cancellation from SIGINT or SIGTERM, a serving failure, or local completion
ends hosting. The host cancels outstanding local work, invokes Wire
`Shutdown` to stop remote admission and settle remote resources, and joins
both the local invocation and the serving goroutine before closing the
engine. Wire's 30-second grace period governs transport shutdown. If that
period expires, the CLI records the failure and continues waiting for
Wire-owned cleanup before releasing the engine.

## Add an example

Put an independent script under the closest category in `examples/` and
link it in the README with any required parameters. For a multi-file example,
use a directory with a documented entry file such as `main.fql` and put assets
beside it or below it. Adding scripts and fixtures requires no Go changes to
the runtime. Add a case with independently written expected JSON to the
example tests in `internal/cli`, and document the example in its category
README.

Web examples take the fixture server's address as `@base`. Add pages and API
routes to [internal/fixture](../internal/fixture) and keep their data small
and fixed. Tests start the fixture on an ephemeral loopback port and can
assert on its request log, for example to prove that a disallowed page was
never requested. Browser examples also get a case in
[browser_examples_test.go](../internal/cli/browser_examples_test.go), which
runs only with `-tags browser` and fails without a browser. For tests that
exercise ongoing work, use a cancellable query such as
[wait.fql](../internal/runtime/testdata/wait.fql).

Database examples take their connection as `@postgres` or `@redis` and a
Redis key prefix as `@prefix`. SQLite examples need no service and get a
case in `sqlite_examples_test.go`. PostgreSQL and Redis examples get a case
in [database_examples_test.go](../internal/cli/database_examples_test.go),
which runs only with `-tags database`. Check persisted state with the
fixture's own client, not only the program's output.

## Verification

`make verify` runs formatting, vet (including the browser and database build
tags), build, tests and race tests without a browser, database server or
internet access. It includes the SQLite examples, the order-processing
showcase and the SQLite lifecycle tests.

`make verify-browser` runs
[scripts/verify-browser.sh](../scripts/verify-browser.sh). The script:
1. starts the pinned `ghcr.io/montferret/chromium` image,
2. runs `go test -race -tags browser` in a Go container that shares the
   browser container's network namespace, so the browser reaches the
   fixture server on 127.0.0.1,
3. removes the browser container on exit.

CI runs it as a separate job.

`make verify-database` runs
[scripts/verify-database.sh](../scripts/verify-database.sh). The script:
1. starts the PostgreSQL and Redis images pinned by digest in
   [scripts/database.env](../scripts/database.env), with synthetic
   credentials and no persistent storage;
2. runs `go test -race -tags database -run '^TestDatabase'` in a Go container
   that shares the PostgreSQL container's network namespace (Redis joins
   it too), so both servers are on 127.0.0.1 and nothing is published on
   the host;
3. removes both containers on exit.

The tests poll each server for readiness for up to 60 seconds and fail if it
never answers. Nothing is skipped. Each test creates its own
`fe_test_<random>` database and drops only a name it created and that
matches that pattern. Each test also reserves a `fe-test-<random>` Redis key
prefix and deletes only keys under it. Helpers live in
[internal/fixture/database](../internal/fixture/database). `make
database-services` starts the same images on loopback for running the
examples by hand. CI runs the database tests as a separate job.

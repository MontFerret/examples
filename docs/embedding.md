# Embedding Ferret in Go

## Compose the Native engine

[internal/runtime/engine.go](../internal/runtime/engine.go) is the composition
point. It calls `ferret.New`, inherits the full Native standard library, and
registers published Contrib modules through a single `WithModules` call:

| Module | Version | Namespace |
|---|---|---|
| `contrib/modules/csv` | `v1.0.0-rc.20` | `csv::` |
| `contrib/modules/yaml` | `v1.0.0-rc.18` | `yaml::` |
| `contrib/modules/toml` | `v1.0.0-rc.18` | `toml::` |
| `contrib/modules/xml` | `v1.0.0-rc.18` | `xml::` |
| `contrib/modules/archive` | `v1.0.0-rc.7` | `archive::` |
| `contrib/modules/document/xlsx` | `v1.0.0-rc.12` | `document::xlsx::` |
| `contrib/modules/document/pdf` | `v1.0.0-rc.12` | `document::pdf::` |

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

For future HTTP servers, event-driven examples, or browser workflows, document
their external requirements, which host modules they need, how to stop them,
and how they release open services or subscriptions. Keep the initial examples
runnable offline. For tests that exercise ongoing work, use a cancellable
query such as [wait.fql](../internal/runtime/testdata/wait.fql).

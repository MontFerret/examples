# Files and configuration

These examples inspect files and merge or validate configuration. The runner
gives every script a read-only filesystem rooted at the script's directory.
Scripts can read files beside them or below them, and nothing else. A path
such as `../../../go.mod` fails with `path escapes from parent`. No example
needs write access, and none weakens this policy.

## Why a manifest?

Ferret Core `v2.0.0-alpha.64` provides `io::fs::read` and `io::fs::write`
only. FQL has no way to list a directory, check whether a file exists or read
metadata ([MontFerret/ferret#1162](https://github.com/MontFerret/ferret/issues/1162)).
The inventory, classification and duplicate examples therefore read
[workspace.json](workspace.json), a list of paths below
[workspace/](workspace). The project analyzer reads `project/files.txt`, which
has the shape of `git ls-files` output.

Each file is then read for real:

- `length()` of its content gives its size in bytes.
- `crypto::sha256` of its content gives its hash.
- `on error return none` or `?` turns a missing or out-of-root path into a
  reported entry instead of a failure.

Modification times and file modes are not available.

The workspace fixtures use LF line endings (see `.gitattributes`). The tests
compare sizes from `wc -c` and hashes from `shasum -a 256`.

## 1. Directory inventory

[inventory.fql](inventory.fql) lists every readable file in the manifest with
its directory, name, extension, depth and size. It also reports the
unreadable entries: one file that does not exist and one path outside the
script's directory.

Features: `path::join`/`dir`/`base`/`ext`, `length` of Binary content, and
`collections::count_distinct`.

```sh
./bin/ferret-examples run examples/files/inventory.fql
```

Expected output (abbreviated):

```
{"files":[{"path":"README.md","dir":".","name":"README.md","ext":".md","depth":0,"bytes":55},…],"unreadable":["src/removed.js","../../../go.mod"],"summary":{"files":13,"bytes":656,"directories":7,"emptyFiles":2}}
```

## 2. File classification

[classification.fql](classification.fql) groups files by kind and by size
class. The kind comes from the extension, refined by name patterns, so
`*.test.*` files are tests.

Features: guard-only `match`, `like` on file names, and grouping with
`into` and `with count into`.

```sh
./bin/ferret-examples run examples/files/classification.fql
```

Expected output (abbreviated):

```
{"byKind":[{"kind":"image","files":2,"bytes":198,…},{"kind":"documentation","files":3,"bytes":155,…},…],"bySize":[{"size":"empty","files":2},{"size":"medium","files":4},{"size":"small","files":7}]}
```

## 3. Duplicate file detection

[duplicates.fql](duplicates.fql) hashes each file's content and groups equal
hashes. It keeps the copy listed first in the manifest and reports the bytes
the other copies waste. Empty files share a hash but are listed separately
as placeholders.

Features: `crypto::sha256` on Binary, `collect … into` with `filter`, and
`arrays::slice`.

```sh
./bin/ferret-examples run examples/files/duplicates.fql
```

Expected output (abbreviated):

```
{"scanned":13,"groups":[{"sha256":"96686f02fad4","bytes":99,"keep":"assets/logo.svg","remove":["assets/logo-old.svg"],"wastedBytes":99},…],"wastedBytes":171,"emptyFiles":["assets/placeholder.txt","notes.txt"]}
```

## 4. Configuration merging

[config-merge/main.fql](config-merge/main.fql) layers four sources, in this
order:

1. YAML defaults
2. A TOML file for the chosen environment
3. JSON overrides
4. A parameter object

Nested objects merge, and lists and scalars are replaced. For every final
value, the result also records which layer supplied it.

- Features: `object::merge_deep` over a list, recursive path flattening,
  `arrays::last` over the layers that define a path.
- Modules: YAML, TOML.
- Parameters: `env` (`production` or `staging`) and `overrides` (a JSON
  object, or `{}`).

```sh
./bin/ferret-examples run examples/files/config-merge/main.fql --param env=production --param 'overrides={"service":{"timeout":"10s"}}'
```

Expected output (abbreviated):

```
{"config":{"service":{"name":"catalog","port":80,"timeout":"10s"},"database":{"host":"db.internal","port":5432,"pool":{"min":2,"max":50}},"logging":{"level":"warn","format":"json"},"features":["search"]},"origins":{"service.port":"env/production.toml","service.timeout":"--param overrides",…}}
```

## 5. Configuration validation

[config-validation/main.fql](config-validation/main.fql) validates a YAML file
against a schema. The schema covers required keys, types (from `typename`),
ranges, patterns, allowed values and the types of list items. A file that is
not valid YAML is reported as a `parse` failure. A missing file is an error.

- Features: recursive path lookup, a guard-only `match` that returns the
  first failing check, `regex_test`, `fmt`, and `on error return none`.
- Module: YAML.
- Parameter: `file` (`valid.yaml`, `invalid.yaml` or `broken.yaml`).

```sh
./bin/ferret-examples run examples/files/config-validation/main.fql --param file=invalid.yaml
```

Expected output (abbreviated):

```
{"file":"invalid.yaml","valid":false,"errors":[{"path":"service.name","rule":"pattern","actual":"Catalog API"},{"path":"service.port","rule":"type","actual":"8080"},…,{"path":"features[1]","rule":"type","actual":42}]}
```

## 6. Project analyzer

[project-analyzer/main.fql](project-analyzer/main.fql) inspects a small
project that has a TypeScript client, a Rust service and a Go tool. It
reports:

- languages and line counts
- `TODO` and `FIXME` markers with their line numbers
- the dependencies declared in `package.json` (parsed as JSON),
  `Cargo.toml` (decoded with the TOML module) and `go.mod` (parsed with
  regular expressions)

- Features: nested loops over file lines, `regex_find` groups, `rtrim`, and
  spread to combine dependency lists.
- Module: TOML.

```sh
./bin/ferret-examples run examples/files/project-analyzer/main.fql
```

Expected output (abbreviated):

```
{"summary":{"files":9,"lines":65,"todos":3,"dependencies":10},"languages":[{"language":"Go","files":2,"lines":15},…],"todos":[{"file":"service/src/main.rs","line":5,"kind":"TODO",…},…],"manifests":[…]}
```

`project/tools/go.mod` makes the fixture's Go tool a separate module, so the
repository's own `go build ./...` and `go vet ./...` do not compile it.

## Known Core issues

- [MontFerret/ferret#1162](https://github.com/MontFerret/ferret/issues/1162):
  there is no directory listing, existence check or file metadata, so these
  examples use a manifest.
- [MontFerret/ferret#1150](https://github.com/MontFerret/ferret/issues/1150):
  a `sort` after an inner `filter` that rejects rows never finishes. The
  project analyzer sorts the outer loop.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  reports that group the same `let` twice iterate a copy (`files[*]`).

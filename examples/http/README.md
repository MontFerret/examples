# HTTP and REST APIs

These examples call a JSON API with the Core standard library
(`io::net::http`) and with the Contrib REST module (`net::rest`). They all
read a local fixture server, so they are deterministic and run offline.

## Run the fixture server

Start the fixture server in one terminal. It listens on loopback only and
stops on Ctrl+C.

```sh
make fixtures                                   # http://127.0.0.1:8080
go run ./cmd/ferret-fixtures --addr 127.0.0.1:0 # or pick a free port
```

Then build and run an example from the repository root in another terminal:

```sh
make build
./bin/ferret-examples run examples/http/basic-requests/main.fql \
  --allow-loopback --param base=http://127.0.0.1:8080
```

Every example needs two arguments:

- `--allow-loopback` lets the runner reach 127.0.0.1. Ferret's default
  network policy denies loopback, private and link-local addresses. The flag
  opens loopback only.
- `--param base=…` is the fixture's base URL, without a trailing slash.

Results go to stdout as JSON. Object key order is not guaranteed, so compare
results as JSON values. The fixture's `Date` header and port differ between
runs, and the examples avoid printing them.

## Low-level HTTP and REST queries

`io::net::http::get`, `post`, `put`, `delete` and `do` send one request and
return the response body as binary. The program decodes it. These functions
do not expose the status code or headers, and a 404 still returns its body
([MontFerret/ferret#1170](https://github.com/MontFerret/ferret/issues/1170)).

`net::rest::client` creates a reusable client with a base URL, default
headers, encodings, a timeout, a response mode and an error mode. Resources
are read with query expressions:

| Form | Result |
|---|---|
| `query "/path" in api` | A list. An array body yields one item per element; any other body is one item. |
| `query one "/path" in api` | The first result, or `none`. |
| `query count "/path" in api` | The number of results. |
| `query exists "/path" in api` | Whether there is at least one result. |
| `api[~ "/path"]` | Shortcut for a plain `query` without `with` or `options`. |
| `… with { method, query, headers, body }` | Request data. |
| `… options { timeout, response, responseEncoding, errorMode }` | Execution settings. |

A path that starts with `/` replaces the path of `baseUrl`, following normal
URL resolution, so these examples use the server root as `baseUrl`.

## 1. Basic requests

[basic-requests/main.fql](basic-requests/main.fql) sends GET requests with
the standard library. It decodes a JSON body, sends custom headers that the
fixture echoes back, follows a redirect, reads a 404 body and splits a
plain-text report into lines.

- Features: user-defined function, request objects with headers, string
  functions.
- Modules: Core only.

```sh
./bin/ferret-examples run examples/http/basic-requests/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"user":{"id":1,"name":"Ada Lovelace","team":"research"},"headers":{"Accept":"application/json","X-Request-Id":"req-42"},"redirectedTo":"Ada Lovelace","missing":{"error":"not_found","status":404},"reportLines":["Quarterly report","Orders: 6","Revenue: 1312.47"]}
```

## 2. REST client

[rest-client/main.fql](rest-client/main.fql) configures one client and
uses every query cardinality, the shortcut, and `response: "full"` for the
status and headers.

- Modules: `net/rest`.

```sh
./bin/ferret-examples run examples/http/rest-client/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"productNames":["Mechanical keyboard","Wireless mouse","27-inch monitor","Studio headset","USB-C cable"],"first":"Ada Lovelace","productCount":5,"hasOrders":true,"farIdHasOrders":false,"shortcut":"ada@example.test","full":{"ok":true,"status":200,"contentType":"application/json","sentHeaders":{"X-Client":"ferret-examples"}}}
```

## 3. Parameterized queries

[parameterized-queries/main.fql](parameterized-queries/main.fql) turns
program parameters into query strings with `with.query` and per-request
headers. A helper function merges each filter with a page size.

- Parameters: `role`, `team`, `search`.
- Modules: `net/rest`.

```sh
./bin/ferret-examples run examples/http/parameterized-queries/main.fql --allow-loopback --param base=http://127.0.0.1:8080 --param role=engineer --param team=platform --param search=e
```

```
{"role":"engineer","byRole":["Brian Kernighan","Chen Wei","Eve Torres"],"byRoleAndTeam":["Brian Kernighan","Eve Torres"],"search":{"term":"e","active":true,"names":["Ada Lovelace","Brian Kernighan","Eve Torres"]},"requestId":"users-engineer"}
```

## 4. JSON transformation

[json-transformation/main.fql](json-transformation/main.fql) groups the
product catalog by category with stock values and stock labels. It also
flattens one user's nested orders into line records with product names.

- Features: `collect … into`, nested loops, lookups by key, `?.` with `??`
  for unknown products.
- Parameters: `user`, a user id.
- Modules: `net/rest`.

```sh
./bin/ferret-examples run examples/http/json-transformation/main.fql --allow-loopback --param base=http://127.0.0.1:8080 --param user=1
```

```
{"catalog":[{"category":"accessories","products":[{"sku":"CB-04","name":"USB-C cable","price":9.75,"status":"in stock"}],"stockValue":1170},…,{"category":"peripherals","products":[…,{"sku":"MS-02","name":"Wireless mouse","price":24.99,"status":"sold out"}],"stockValue":1253}],"user":1,"lines":[{"order":"o-100","status":"shipped","product":"Mechanical keyboard","quantity":1,"total":89.5},…],"openValue":397.75}
```

## 5. Pagination

[pagination/main.fql](pagination/main.fql) follows the API's `next` links
with `for while` and two exits: no next page, or the page budget is spent.
The result says whether the listing is complete and where to resume.

- Features: `var`, `for while`, variables as query payloads.
- Parameters: `pageSize`, `maxPages` and `team` (an empty string means
  every team).

```sh
./bin/ferret-examples run examples/http/pagination/main.fql --allow-loopback --param base=http://127.0.0.1:8080 --param pageSize=2 --param maxPages=2 --param team=
```

```
{"pages":[{"page":1,"of":3,"ids":[1,2]},{"page":2,"of":3,"ids":[3,4]}],"users":[1,2,3,4],"requests":2,"complete":false,"resumeFrom":"/api/users?limit=2&page=3"}
```

## 6. Aggregation

[aggregation/main.fql](aggregation/main.fql) combines the user list, one
orders request per user and the product catalog. The report shows revenue
per team without cancelled orders, users without orders, and order lines
sold below today's catalog price.

- Features: nested loops over query results, `collect … into`, set
  functions.
- Workaround: totals are read before the grouped `collect`
  ([MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155)).

```sh
./bin/ferret-examples run examples/http/aggregation/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"users":6,"usersWithoutOrders":["Chen Wei","Farid Haddad"],"teams":[{"team":"platform","orders":3,"revenue":831.23,"customers":["Brian Kernighan","Dana Scott","Eve Torres"]},{"team":"research","orders":2,"revenue":397.75,"customers":["Ada Lovelace"]}],"revenue":1228.98,"repriced":["KB-01"]}
```

## 7. Request bodies

[request-bodies/main.fql](request-bodies/main.fql) sends bodies in several
encodings: JSON with POST and PUT, form data with `requestEncoding: "form"`,
JSON from `io::net::http::post`, and a raw binary body with a custom content
type. It then creates an order and shows how a 201 and a 422 differ.

```sh
./bin/ferret-examples run examples/http/request-bodies/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"json":{"method":"POST","contentType":"application/json","body":{"name":"Ada","tags":["admin","research"]}},"put":{"method":"PUT","query":{"version":"2"},"body":{"name":"Ada Lovelace"}},"form":{"contentType":"application/x-www-form-urlencoded","fields":{"email":"ada@example.test","topics":["queries","scraping"]}},"lowLevel":{…},"text":{"contentType":"text/plain","body":"plain text body"},"orders":[{"status":201,"id":"o-200","total":179},{"status":422,"problems":["userId does not exist","lines[0].sku is unknown","lines[0].quantity must be positive"]}]}
```

## 8. Error handling

[error-handling/main.fql](error-handling/main.fql) turns failures into data
with `on error return`, postfix `?`, and `errorMode: "response"`. It covers
404, 422, 500 and 400 responses, malformed JSON, an empty result list, and
a loop that records which lookups failed and keeps going.

```sh
./bin/ferret-examples run examples/http/error-handling/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"missingUser":null,"brokenJson":null,"checks":[{"path":"/api/users/1","ok":true,"status":200,"error":null},{"path":"/api/users/99","ok":false,"status":404,"error":"not_found"},…],"nobody":[],"lookups":[{"id":1,"found":true,"name":"Ada Lovelace"},{"id":42,"found":false},{"id":3,"found":true,"name":"Chen Wei"}],"failed":[42]}
```

[error-handling/timeout.fql](error-handling/timeout.fql) shows a current
limitation. A request that exceeds its own `timeout` cannot be recovered
with `on error`, so the whole program fails
([MontFerret/ferret#1167](https://github.com/MontFerret/ferret/issues/1167)).
Use the runner's `--timeout` to bound a run.

```sh
./bin/ferret-examples run examples/http/error-handling/timeout.fql --allow-loopback --param base=http://127.0.0.1:8080 --param ms=2000 --param timeout=50
# fails: context deadline exceeded
```

## 9. Retry and backoff

[retry-backoff/main.fql](retry-backoff/main.fql) recovers from the fixture's
`/api/flaky/{key}` endpoint, which answers 503 a set number of times before
succeeding. It shows both approaches:

- Native `on error retry 3 delay 10ms backoff exponential or return …`.
  Attempts are bounded, and a fallback is used when they run out.
- A manual loop that retries only on 503 and stops at once on 404.

The order request is not idempotent and gets no retry clause. The tests check
the fixture's request counters: 3, 4 and 2 attempts for the flaky resources,
and exactly one POST.

```sh
./bin/ferret-examples run examples/http/retry-backoff/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"recovered":{"value":"ready","attempt":3},"exhausted":{"gaveUp":true},"manual":[{"path":"/api/flaky/invoice?fail=1","attempts":2,"statuses":[503,200],"ok":true,"value":"ready"},{"path":"/api/users/99","attempts":1,"statuses":[404],"ok":false,"value":null}],"order":"o-200"}
```

The fixture keeps failure counts until it restarts, so rerunning against the
same server returns `attempt` values from the earlier run. Restart it for the
output above.

## 10. Content negotiation

[content-negotiation/main.fql](content-negotiation/main.fql) asks one
endpoint for JSON, plain text and CSV through the `Accept` header and
decodes each response. An unsupported type returns 406. It also checks a
binary PNG by its signature.

- Modules: `net/rest`, `csv`.

```sh
./bin/ferret-examples run examples/http/content-negotiation/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"json":{"title":"Quarterly report","orders":6,"revenue":1312.47},"text":["Quarterly report","Orders: 6","Revenue: 1312.47"],"csv":[{"title":"Quarterly report","orders":"6","revenue":"1312.47"}],"refused":{"status":406,"error":"not_acceptable"},"image":{"contentType":"image/png","bytes":68,"isPng":true}}
```

## Known issues

- [MontFerret/ferret#1167](https://github.com/MontFerret/ferret/issues/1167):
  `on error` cannot recover a request timeout.
- [MontFerret/ferret#1168](https://github.com/MontFerret/ferret/issues/1168):
  chained conditionals group to the left, so the examples parenthesize them.
- [MontFerret/ferret#1170](https://github.com/MontFerret/ferret/issues/1170):
  `io::net::http` returns only the body.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  a grouped `collect` overwrites the `let` it iterates.
- [MontFerret/contrib#162](https://github.com/MontFerret/contrib/issues/162):
  `net::rest` ignores trailing data after a JSON value, so a plain-text
  `404 page not found` decodes as `404`. The fixture's own errors are JSON.

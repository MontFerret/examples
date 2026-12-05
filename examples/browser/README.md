# Browser automation

These examples drive a real Chromium through the HTML module's `cdp`
(Chrome DevTools Protocol) driver. They use pages served by the local
fixture server: a JavaScript-rendered list, delayed data, a form, linked
pages, an infinite feed, fetch requests, a sign-in flow and nested frames.

## Requirements

- A **dedicated** Chromium-compatible browser with remote debugging on, for
  example the MontFerret image pinned for this repository:

  ```sh
  docker run --rm --platform linux/amd64 -p 127.0.0.1:9222:9222 ghcr.io/montferret/chromium:156.0.8078.80
  ```

  Do not point the runner at your everyday browser. The examples open tabs,
  set cookies and, with `--browser-origin`, install browser-wide request
  interception.
- The fixture server, reachable **from the browser** at the address you pass
  as `base`. A browser in Docker cannot see the host's 127.0.0.1. The
  simplest way to run everything is `make verify-browser`, which starts the
  browser and the tests in one shared container network.

Run an example with the `cdp` driver registered:

```sh
make build
./bin/ferret-examples run examples/browser/js-rendered/main.fql \
  --cdp http://127.0.0.1:9222 --allow-loopback --param base=http://127.0.0.1:8080
```

- `--cdp <url>` registers the `cdp` driver for that endpoint. Without it, the
  runner has no browser driver and `{ driver: "cdp" }` fails. There is no
  default address, so the runner never attaches to a browser by accident.
- `--browser-origin <origin>` (repeatable) restricts the browser to the
  listed origins through browser-wide request interception. This is not a
  network sandbox: WebSockets and some other traffic are not covered. Use a
  dedicated browser in an isolated network when the content is untrusted.
- The static `memory` driver stays the default. Pages open in the browser
  only with `web::html::open(url, { driver: "cdp" })`.

Each run opens its own pages, and the runner closes them when the run ends,
whether it succeeds, fails or is cancelled. The browser tests check that no
fixture page is left open. The runner closes its connection to the browser
but never closes the browser itself.

## Synchronization

The examples wait for conditions, never for fixed delays:

- `web::html::wait_element`, `wait_no_element`, `wait_attr` and similar
  functions, each with a timeout.
- `waitfor value expr timeout … every …` polls any expression until it
  returns a value. `false` counts as a value, so a condition is written as
  `cond ? true : none`.
- `waitfor event "navigation" | "network.response_received" | … in page
  trigger action` subscribes before the action runs, so a fast event cannot
  be missed.

Every loop has an explicit bound, such as `maxPages` or `maxScrolls`.

## 1. JavaScript-rendered content

[js-rendered/main.fql](js-rendered/main.fql) opens the same page with both
drivers. The static driver sees an empty list. The browser runs the page
script and sees four items and an updated title.

```sh
./bin/ferret-examples run examples/browser/js-rendered/main.fql --cdp http://127.0.0.1:9222 --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"static":{"title":"Team picks","picks":0,"hasNoscriptFallback":true},"browser":{"title":"Team picks (4)","picks":[{"sku":"KB-01","name":"Mechanical keyboard","votes":12},…]}}
```

## 2. Dynamic element waiting

[dynamic-waiting/main.fql](dynamic-waiting/main.fql) reads a table that
fills in after a delay. It waits for rows to appear, for the spinner to go
and for a status attribute. It polls for a row with `waitfor value`, and
stops waiting for a row that never comes with an `on timeout` fallback.

```
{"before":{"rows":0,"state":"loading"},"after":{"rows":5,"status":"5 products","spinner":false},"soldOut":"MS-02","discontinued":"not listed"}
```

## 3. Form interaction

[form-interaction/main.fql](form-interaction/main.fql) first submits an
empty form and reads the page's validation errors. It then types into
inputs, selects a plan, ticks a checkbox and submits. It waits for the
navigation to the server's confirmation page.

- Parameters: `name`, `email`, `plan`.

```sh
./bin/ferret-examples run examples/browser/form-interaction/main.fql --cdp http://127.0.0.1:9222 --allow-loopback --param base=http://127.0.0.1:8080 --param 'name=Ada Lovelace' --param email=ada@example.test --param plan=team
```

```
{"rejected":{"url":"/app/form.html","errors":["Name is required","Email is invalid"]},"filled":{"name":"Ada Lovelace","plan":["team"],"security":true,"releases":false},"confirmation":{"url":"/app/signup","title":"Welcome","name":"Ada Lovelace","plan":"team","topics":["security"]}}
```

## 4. Navigation

[navigation/main.fql](navigation/main.fql) clicks "Next" links through a
three-part guide until there are none or `maxPages` is reached. It then
moves back and forward through history and navigates to a fixed address.

- Parameters: `maxPages`.

```
{"pages":[{"path":"/app/docs/1.html","heading":"Part 1"},{"path":"/app/docs/2.html","heading":"Part 2"},{"path":"/app/docs/3.html","heading":"Part 3"}],"visited":3,"reachedEnd":true,"back":"/app/docs/2.html","forward":"/app/docs/3.html","returnedTo":"Guide part 1"}
```

## 5. Infinite scrolling

[infinite-scroll/main.fql](infinite-scroll/main.fql) scrolls to the bottom
of a feed that loads the next page from an API. It waits for the page number
to change after each scroll and stops when the feed is exhausted or after
`maxScrolls` rounds. Feed pages overlap, so posts are deduplicated by id.

- Parameters: `maxScrolls`.

```
{"rounds":[{"scroll":1,"page":2,"posts":6},{"scroll":2,"page":3,"posts":9},{"scroll":3,"page":4,"posts":11}],"exhausted":true,"endShown":true,"rendered":11,"unique":8,"repeated":["p3","p5","p7"],"titles":[…8 titles…]}
```

## 6. Network observation

[network-observation/main.fql](network-observation/main.fql) clicks buttons
that send `fetch` requests:
- `network.response_received` gives each response's status and headers.
- `network.request_finished` with `captureBody` gives the response body.
- A wait for a request that never happens ends with its `on timeout`
  fallback.

```
{"response":{"path":"/api/report","status":200,"type":"fetch","contentType":"application/json","vary":"Accept"},"finished":{"path":"/api/status/404","failed":false,"body":{"error":"not_found","message":"Not Found","status":404},"truncated":false},"silent":"no request"}
```

The status fields of `request_finished` are sometimes empty for a page's
first request
([MontFerret/contrib#168](https://github.com/MontFerret/contrib/issues/168)),
so the example reads the status from `response_received`.

## 7. Session state

[session-state/main.fql](session-state/main.fql) signs in with the fixture's
synthetic account (`demo` / `demo-password`). The account exists only in the
local fixture server and protects nothing. The example:
1. reads the `httpOnly` session cookie,
2. sets a preference cookie that later requests send,
3. deletes the session cookie and shows that the session has ended.

```
{"anonymous":"/app/login.html","signedIn":{"path":"/app/account","user":"demo","cookie":{"value":"fixture-session-1","path":"/app","httpOnly":true}},"themed":"dark","afterDelete":"/app/login.html","cookies":["theme"]}
```

## 8. Frames

[frames/main.fql](frames/main.fql) waits until a dashboard and its nested
frames have loaded. It lists `page.frames` and reads elements inside each
frame. Queries on the main document do not see into frames.

```
{"frames":[{"name":"","path":"/app/frames.html","title":"Dashboard"},{"name":"stats",…},{"name":"alerts",…},{"name":"news",…}],"metrics":{"orders":6,"revenue":1228.98},"alerts":["MS-02 is sold out","HD-05 stock is low"],"headlines":["Ferret 2 released","Security advisory for MN-03"],"topLevelAlerts":0}
```

`web::html::frames(page, property, pattern)` filters frames by a regular
expression. The module README describes a different signature
([MontFerret/contrib#169](https://github.com/MontFerret/contrib/issues/169)).

## 9. Screenshots and PDFs

[artifacts/main.fql](artifacts/main.fql) captures a 640×360 PNG screenshot
and a PDF of a rendered page. It checks the file headers, because pixels
differ between browser builds.

```
{"png":{"header":"iVBORw0KGgoAAAANSUhEUgAAAoAAAAFo","bytes":true},"pdf":{"signature":"%PDF-","complete":true,"bytes":true}}
```

The PNG header is the base64 of the signature, the IHDR chunk header, and a
width of 640 and height of 360.

## Known issues

- [MontFerret/contrib#165](https://github.com/MontFerret/contrib/issues/165):
  CSSX pipelines (`selector >> :text()`) return nothing with the `cdp` driver.
  The browser examples read `innerText` and `attributes` instead.
- [MontFerret/contrib#166](https://github.com/MontFerret/contrib/issues/166):
  XPath text nodes come back as `{}` with the `cdp` driver.
- [MontFerret/contrib#168](https://github.com/MontFerret/contrib/issues/168):
  network events sometimes lack status fields.
- [MontFerret/contrib#64](https://github.com/MontFerret/contrib/issues/64):
  `click` followed by `wait_navigation` can miss a fast navigation. The
  examples subscribe with `waitfor event "navigation" … trigger` instead.
- [MontFerret/contrib#169](https://github.com/MontFerret/contrib/issues/169):
  README differences in `web/html`, including `frames` and `query value`.

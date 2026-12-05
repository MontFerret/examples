# Static web scraping

These examples extract data from HTML without a browser. The first three
parse files that sit beside the script. The rest read the fixture website
through the HTML module's in-process `memory` driver, which is the default
driver.

| Module | Namespace | Used for |
|---|---|---|
| `web/html` | `web::html::` | Fetching and parsing HTML, CSS and XPath selection |
| `web/article` | `web::article::` | Readable article text, Markdown and metadata |
| `web/robots` | `web::robots::` | Parsing robots.txt and checking paths |
| `web/sitemap` | `web::sitemap::` | Reading nested sitemap indexes |

Run the local-file examples directly:

```sh
make build
./bin/ferret-examples run examples/scraping/html-parsing/main.fql
```

For the others, start the fixture server (see the [HTTP README](../http/README.md#run-the-fixture-server))
and pass `--allow-loopback --param base=http://127.0.0.1:8080`.

## Static parsing or a browser?

Static parsing reads the HTML the server sends. It is fast, needs no
browser, and is enough for server-rendered pages. Use the
[browser examples](../browser/README.md) when content is created by
JavaScript, appears after user actions, or depends on cookies and
navigation. The `js-rendered` browser example compares both on the same page.

## Selecting elements

- Functions: `web::html::element`, `elements`, `inner_text`, `attr_get`,
  `xpath` and `element_exists`.
- Query expressions: `query … in doc using css` or `using xpath`, with the
  `one`, `count` and `exists` cardinalities. HTML values need the dialect.
- Shortcut: `doc[~ css "h1"]` for a list, or `doc[~? css "h1"]` for the
  first match or `none`.
- CSSX pipelines transform a selection inside the query, for example
  `'a >> :attr("href") >> :distinct()'` or
  `'h2 >> :ownText() >> :normalize()'`.

## 1. HTML parsing

[html-parsing/main.fql](html-parsing/main.fql) parses
[recipe.html](html-parsing/recipe.html) with `web::html::parse`. It builds a
heading outline and reads ingredients with optional data attributes. Unclosed
`<li>` and `<p>` tags are repaired by the HTML5 parser, and a missing element
is `none`.

```sh
./bin/ferret-examples run examples/scraping/html-parsing/main.fql
```

```
{"title":"Weeknight lentil soup","url":"#blank","description":"A one-pot soup that is ready in 35 minutes.","servings":4,"outline":[{"level":1,"text":"Weeknight lentil soup"},…],"ingredients":[{"name":"Red lentils","quantity":200,"unit":"g"},…,{"name":"Salt and pepper","quantity":null,"unit":null}],"steps":[…3 steps…],"hasNutrition":false,"tip":"Freezes well for up to three months."}
```

## 2. CSS selectors

[css-selectors/main.fql](css-selectors/main.fql) reads a team directory
([team.html](css-selectors/team.html)). It uses class, attribute,
`:not()`, `:nth-child()`, child and adjacent selectors. Each member's email,
start year and skills are optional.

```sh
./bin/ferret-examples run examples/scraping/css-selectors/main.fql
```

```
{"currentCount":3,"engineers":["Ada Lovelace","Brian Kernighan"],"lead":"Ada Lovelace","third":"Chen Wei","hasCareersLink":true,"hasInterns":false,"members":[…],"skills":["analysis","compilers","docs","research","tooling"]}
```

## 3. XPath

[xpath/main.fql](xpath/main.fql) reads a library catalog
([library.html](xpath/library.html)). It uses `count()`, `string()`,
`normalize-space()`, `contains()`, `last()` and sibling axes to pair `<dt>`
labels with their `<dd>` values. A book without an ISBN or year yields
`none`.

```sh
./bin/ferret-examples run examples/scraping/xpath/main.fql
```

```
{"total":3,"titles":[…],"books":[{"title":"The C Programming Language","isbn":"9780131103627","authors":["Brian Kernighan","Dennis Ritchie"],"year":1978,"status":"Available"},…],"available":["The C Programming Language","Notes on Structured Programming"],"last":"Notes on Structured Programming"}
```

## 4. Query expressions

[query-expressions/main.fql](query-expressions/main.fql) queries the
fixture catalog page with every cardinality, CSSX pipelines, both shortcut
forms, queries scoped to an element with `in .`, and XPath. The test checks
that the page is fetched once, however many queries run against it.

```sh
./bin/ferret-examples run examples/scraping/query-expressions/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"heading":"Catalog","cardCount":9,"listed":9,"hasSale":true,"hasReviews":false,"skus":["KB-01","MS-02","MN-03","HD-05","DK-06","LP-07","WB-08","CB-04"],"badges":["Bestseller","New","Sale"],"unpriced":["DK-06"],"title":"Shop | Ferret Supply Co.","firstBadge":"Bestseller","review":null,"summaries":[…3 cards…],"ratedSkus":["KB-01","HD-05","KB-01"]}
```

## 5. Product catalog

[product-catalog/main.fql](product-catalog/main.fql) turns repeated product
cards into records:
- Prices such as `$1,279.00`, `USD 129` and `Call for price` become numbers
  or `none`.
- Availability labels such as `Only 3 left` become a status and a quantity.
- Relative detail links are resolved.
- A product listed twice is reduced to one record.

One card's heading is never closed. `:ownText()` still reads just its name.

```sh
./bin/ferret-examples run examples/scraping/product-catalog/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"listings":9,"products":[{"sku":"KB-01","name":"Mechanical keyboard","price":89.5,…,"listings":2},…,{"sku":"WB-08","name":"Webcam","price":59,…}],"duplicates":["KB-01"],"withoutPrice":["DK-06"],"inStockValue":326.25}
```

## 6. Table extraction

[table-extraction/main.fql](table-extraction/main.fql) converts HTML
tables into records with one reusable function. Headers come from `<thead>`,
or from the first row when there is none. Short rows are padded with `none`.
Values such as `1920 × 1080`, `144 Hz` and `$329.00` become numbers.

```sh
./bin/ferret-examples run examples/scraping/table-extraction/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"caption":"Monitors in stock","monitors":[{"model":"MN-01 Office","sizeInches":24,"width":1920,"height":1080,"refreshHz":75,"price":149},…],"incomplete":["MN-04 Gaming","MN-05 Portable"],"bestValue":"MN-01 Office","inTheBox":[{"item":"Monitor","quantity":1},…]}
```

## 7. Article extraction

[article-extraction/main.fql](article-extraction/main.fql) reads several
news pages with `web::article::extract`:
- Metadata: title, byline, publication time, section, tags, word count and
  reading time.
- A missing publication meta tag falls back to the page's `<time>` element.
- A short banner page is recognized as not an article.
- A syndicated copy is matched to the original through its canonical URL.

The functions also accept raw HTML fetched with `io::net::http`.

```sh
./bin/ferret-examples run examples/scraping/article-extraction/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"articles":[{"page":"ferret-2-released","title":"Ferret 2 released","byline":"Ada Lovelace",…,"words":113,"readingMinutes":1,…,"isArticle":true},…,{"page":"sale-banner",…,"isArticle":false}],"unique":[{"canonical":"/news/community-meetup.html","pages":["community-meetup"]},{"canonical":"/news/ferret-2-released.html","pages":["ferret-2-released","ferret-2-released-syndicated"]}],"advisory":{"words":86,"firstSentence":"A firmware issue affects MN-03 monitors manufactured before March 2024","markdownBlocks":1}}
```

The advisory has three paragraphs. `markdownBlocks` is 1 because
`web::article::markdown` currently loses paragraph breaks, and `text` can run
words together when the HTML has no whitespace between blocks
([MontFerret/contrib#164](https://github.com/MontFerret/contrib/issues/164)).

## 8. Link extraction

[link-extraction/main.fql](link-extraction/main.fql) collects every anchor
on a page that sets `<base href>`. It classifies email, phone, script,
fragment, empty and missing links. Web links are resolved with
`web::html::resolve_url`, which honours `<base href>`. Scheme and host are
lowercased, fragments and `utm_*` parameters are dropped, and duplicates are
counted.

```sh
./bin/ferret-examples run examples/scraping/link-extraction/main.fql --allow-loopback --param base=http://127.0.0.1:8080
```

```
{"base":"http://127.0.0.1:8080/docs/","total":16,"byType":[{"type":"email","total":1},…,{"type":"web","total":10}],"internal":["/docs/getting-started.html","/shop/","/news/","/about.html","/ABOUT.html"],"external":["http://external.example.test/forum","https://external.example.test/forum/","https://vendor.example.test/drivers?os=linux"],"nofollow":["About (padded)"],"duplicates":2}
```

The CSSX `:absUrl()` and `:url()` operations ignore `<base href>`
([MontFerret/contrib#167](https://github.com/MontFerret/contrib/issues/167)),
so this example uses `resolve_url`.

## 9. Robots.txt

[robots/main.fql](robots/main.fql) fetches the fixture's robots.txt and
checks a list of paths for three crawler names. It reports crawl delays and
declared sitemaps, and explains individual decisions with
`web::robots::match`. A missing robots.txt parses to no groups, which
allows everything. `/robots.txt` itself is always allowed.

- Parameters: `paths`, a JSON list.

```sh
./bin/ferret-examples run examples/scraping/robots/main.fql --allow-loopback --param base=http://127.0.0.1:8080 --param 'paths=["/","/shop/cart.html","/private/admin.html","/drafts/preview","/drafts/notes","/shop/?session=abc"]'
```

```
{"groups":[{"agents":["*"],"crawlDelay":2,"rules":3},…],"sitemaps":["/sitemap.xml","/sitemaps/news.xml"],"decisions":[{"path":"/","ferret-audit":true,"generic-crawler":true,"greedy-bot":false},…],"explained":[…],"missing":{"groups":0,"allowsPrivate":true},"robotsFileAllowed":true}
```

## 10. Sitemaps

[sitemap/main.fql](sitemap/main.fql) inspects the fixture's three-level
sitemap tree:
- `fetch` reads one document.
- `urls` expands the whole tree and removes duplicate locations.
- A `maxDepth` that is too small is an error.
- The URLs are grouped by section, with recent changes, undated entries and
  high-priority pages.

- Parameters: `since`, an ISO date.

```sh
./bin/ferret-examples run examples/scraping/sitemap/main.fql --allow-loopback --param base=http://127.0.0.1:8080 --param since=2024-05-01
```

```
{"index":{"type":"sitemapindex","sitemaps":["/sitemaps/pages.xml","/sitemaps/news.xml","/sitemaps/archive/index.xml"]},"discovered":26,"duplicates":1,"shallowFailed":true,"sources":[…],"sections":[{"section":"archive","total":12},…],"changedSinceMay":[…10 entries…],"undated":["/shop/cart.html","/private/admin.html","/drafts/upcoming-release.html"],"topPriority":["/","/shop/","/news/security-advisory.html"]}
```

[sitemap/stream.fql](sitemap/stream.fql) streams the same tree and stops at
`limit`. Nested sitemaps after the stopping point are never downloaded. The
tests check this with the fixture's request counters.

- Parameters: `section` and `limit`.

```sh
./bin/ferret-examples run examples/scraping/sitemap/stream.fql --allow-loopback --param base=http://127.0.0.1:8080 --param section=news --param limit=2
```

```
[{"path":"/news/","source":"/sitemaps/news.xml"},{"path":"/news/ferret-2-released.html","source":"/sitemaps/news.xml"}]
```

`web::sitemap` makes its own HTTP requests and ignores the runner's network
policy, so it reaches loopback even without `--allow-loopback`
([MontFerret/contrib#163](https://github.com/MontFerret/contrib/issues/163)).
`limit` also reads one matching element past its last result before
stopping, which can download one more sitemap
([MontFerret/ferret#1169](https://github.com/MontFerret/ferret/issues/1169)).

## Known issues

- [MontFerret/contrib#163](https://github.com/MontFerret/contrib/issues/163):
  `web::sitemap` bypasses the network policy.
- [MontFerret/contrib#164](https://github.com/MontFerret/contrib/issues/164):
  article text and Markdown lose block boundaries.
- [MontFerret/contrib#167](https://github.com/MontFerret/contrib/issues/167):
  CSSX URL operations ignore `<base href>`.
- [MontFerret/contrib#169](https://github.com/MontFerret/contrib/issues/169):
  the `web/html` README documents `query value` and `query any`, which Core
  does not support.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  a grouped `collect` overwrites the `let` it iterates. The product catalog,
  article and sitemap examples read totals first or group a derived list.
- [MontFerret/ferret#1169](https://github.com/MontFerret/ferret/issues/1169):
  `limit` reads past its last item.

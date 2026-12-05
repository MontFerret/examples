package cli

import (
	"strings"
	"testing"

	"github.com/MontFerret/examples/internal/fixture"
)

func TestShowcaseExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// USD cents: B prices x1.08 (42 -> 4536, 19.5 -> 2106, 65 -> 7020, 179 -> 19332),
			// C prices x1.25 (55 -> 6875, 150 -> 18750, 40 -> 5000), D 44.10 -> 4410, 17.99 -> 1799.
			// Best offer is the cheapest one with stock. MS-02 stock: 40 + 0 + 30.
			"showcase/multi-format-etl/main.fql", nil,
			`{"products":[
				{"sku":"KB-01","name":"Keyboard","category":"Peripherals","offers":3,"totalStock":40,
				"best":{"source":"supplier-d","price":44.1,"stock":5},"priceRange":[44.1,45.36]},
				{"sku":"MS-02","name":"Mouse","category":"Peripherals","offers":3,"totalStock":70,
				"best":{"source":"supplier-d","price":17.99,"stock":30},"priceRange":[17.99,21.06]},
				{"sku":"MN-03","name":"Monitor","category":"Displays","offers":2,"totalStock":6,
				"best":{"source":"supplier-c","price":187.5,"stock":2},"priceRange":[187.5,193.32]},
				{"sku":"HD-05","name":"Headset","category":"Audio","offers":2,"totalStock":19,
				"best":{"source":"supplier-c","price":68.75,"stock":12},"priceRange":[68.75,70.2]}],
				"notInCatalog":["WB-06","XX-99"],"noOffers":["CB-04","SP-07"],
				"rejected":[
				{"source":"supplier-a","record":3,"sku":"MN-03","reason":"invalid quantity"},
				{"source":"supplier-a","record":5,"sku":"KB-01","reason":"duplicate"},
				{"source":"supplier-b","record":4,"sku":"CB-04","reason":"invalid price"},
				{"source":"supplier-b","record":5,"sku":null,"reason":"empty row"},
				{"source":"supplier-d","record":3,"sku":"CB-04","reason":"unsupported currency"}],
				"sources":[
				{"source":"supplier-a","format":"csv","records":5,"accepted":3},
				{"source":"supplier-b","format":"xlsx","records":6,"accepted":4},
				{"source":"supplier-c","format":"xml","records":3,"accepted":3},
				{"source":"supplier-d","format":"json","records":3,"accepted":2}]}`,
		},
		{
			// 11 API events and 6 worker events. Line 8 of api.jsonl is truncated.
			// Failures (error and fatal): 8 of 17. "database timeout after Nms" covers three API
			// errors and one worker error. Request latencies sorted: 15 30 45 60 80 120 140 1100
			// 1250 1300 3000. Mean 7140/11, p50 index 5, p95 index 9.5 = (1300+3000)/2.
			"showcase/log-analyzer/main.fql", []string{"--param", "from=2024-05-06T00:00:00Z", "--param", "to=2024-05-08T00:00:00Z"},
			`{"window":{"from":"2024-05-06T00:00:00Z","to":"2024-05-08T00:00:00Z"},
				"summary":{"events":17,"failures":8,"errorRate":47.06,
				"malformedLines":[{"file":"logs/api.jsonl","line":8}],
				"requestLatencyMs":{"mean":649,"p50":120,"p95":2150,"max":3000}},
				"severity":[{"level":"error","events":7},{"level":"info","events":7},{"level":"warn","events":2},{"level":"fatal","events":1}],
				"categories":[{"category":"database","failures":4},{"category":"auth","failures":1},
				{"category":"resources","failures":1},{"category":"timeout","failures":1},{"category":"upstream","failures":1}],
				"topFailures":[{"message":"database timeout after Nms","occurrences":4,"services":["api","worker"]},
				{"message":"invalid token signature","occurrences":1,"services":["auth"]},
				{"message":"out of memory","occurrences":1,"services":["scheduler"]}],
				"services":[{"service":"api","events":8,"failures":4,"errorRate":50},
				{"service":"worker","events":4,"failures":2,"errorRate":50},
				{"service":"auth","events":3,"failures":1,"errorRate":33.33},
				{"service":"scheduler","events":2,"failures":1,"errorRate":50}],
				"hourly":[{"hour":"2024-05-06 09:00","events":1,"failures":0},{"hour":"2024-05-06 10:00","events":5,"failures":2},
				{"hour":"2024-05-06 11:00","events":4,"failures":2},{"hour":"2024-05-07 08:00","events":3,"failures":2},
				{"hour":"2024-05-07 09:00","events":4,"failures":2}],
				"daily":[{"day":"2024-05-06","events":10,"failures":4},{"day":"2024-05-07","events":7,"failures":4}]}`,
		},
		{
			// May 7 only. Latencies 60 140 1100 3000: p50 (140+1100)/2, p95 at 2.85 = 1100+0.85*1900.
			"showcase/log-analyzer/main.fql", []string{"--param", "from=2024-05-07T00:00:00Z", "--param", "to=2024-05-08T00:00:00Z"},
			`{"window":{"from":"2024-05-07T00:00:00Z","to":"2024-05-08T00:00:00Z"},
				"summary":{"events":7,"failures":4,"errorRate":57.14,
				"malformedLines":[{"file":"logs/api.jsonl","line":8}],
				"requestLatencyMs":{"mean":1075,"p50":620,"p95":2715,"max":3000}},
				"severity":[{"level":"error","events":3},{"level":"info","events":3},{"level":"fatal","events":1}],
				"categories":[{"category":"database","failures":2},{"category":"resources","failures":1},{"category":"upstream","failures":1}],
				"topFailures":[{"message":"database timeout after Nms","occurrences":2,"services":["api","worker"]},
				{"message":"out of memory","occurrences":1,"services":["scheduler"]},
				{"message":"upstream connect error: payments-gw","occurrences":1,"services":["api"]}],
				"services":[{"service":"api","events":4,"failures":2,"errorRate":50},
				{"service":"scheduler","events":1,"failures":1,"errorRate":100},
				{"service":"worker","events":2,"failures":1,"errorRate":50}],
				"hourly":[{"hour":"2024-05-07 08:00","events":3,"failures":2},{"hour":"2024-05-07 09:00","events":4,"failures":2}],
				"daily":[{"day":"2024-05-07","events":7,"failures":4}]}`,
		},
		{
			// A window with no events reports zeros and no latency instead of NaN.
			"showcase/log-analyzer/main.fql", []string{"--param", "from=2024-06-01T00:00:00Z", "--param", "to=2024-06-02T00:00:00Z"},
			`{"window":{"from":"2024-06-01T00:00:00Z","to":"2024-06-02T00:00:00Z"},
				"summary":{"events":0,"failures":0,"errorRate":0,"malformedLines":[{"file":"logs/api.jsonl","line":8}],"requestLatencyMs":null},
				"severity":[],"categories":[],"topFailures":[],"services":[],"hourly":[],"daily":[]}`,
		},
	})
}

func TestShowcaseFailures(t *testing.T) {
	runFailingExamples(t, []failingExampleCase{
		{"showcase/log-analyzer/main.fql", []string{"--param", "from=yesterday", "--param", "to=2024-05-08T00:00:00Z"}, []string{"yesterday"}},
	})
}

// The website audit and news digest read the fixture site with the static
// driver. The dynamic catalog needs a browser and runs in the browser tests.
func TestWebShowcases(t *testing.T) {
	server := startFixtures(t)
	runWebExamples(t, server, []webCase{
		{
			file: "showcase/website-audit/main.fql",
			args: []string{"--param", "agent=ferret-audit", "--param", "maxPages=11", "--param", "maxLinks=40"},
			want: websiteAuditReport,
			check: func(t *testing.T, server *fixture.Server) {
				// Pages the rules disallow are reported, never requested.
				for _, path := range []string{"/shop/cart.html", "/private/admin.html", "/drafts/upcoming-release.html"} {
					expectHits(t, server, path, 0)
				}
				// Each audited page is fetched once and no archive page is requested.
				expectHits(t, server, "/", 1)
				expectHits(t, server, "/shop/", 1)
				if got := server.HitsPrefix("/archive/"); got != 0 {
					t.Errorf("archive pages requested %d times beyond the page budget", got)
				}
				// limit reads one permitted sitemap entry past the budget, which
				// downloads the first archive sitemap (MontFerret/ferret#1169).
				expectHits(t, server, "/sitemaps/archive/2023.xml", 1)
				expectHits(t, server, "/sitemaps/archive/2024.xml", 0)
			},
		},
		{
			file: "showcase/website-audit/main.fql",
			args: []string{"--param", "agent=greedy-bot", "--param", "maxPages=11", "--param", "maxLinks=40"},
			// robots.txt disallows everything for greedy-bot: all 26 sitemap URLs are skipped.
			want: `{"agent":"greedy-bot",
				"summary":{"audited":0,"healthy":0,"withIssues":0,"unreachable":0,"linksChecked":0,"brokenLinks":0},
				"skippedByRobots":["/","/about.html","/contact.html","/shop/","/shop/specs.html","/shop/cart.html",
				"/docs/getting-started.html","/private/admin.html","/old-page.html","/news/","/news/ferret-2-released.html",
				"/news/query-expressions.html","/news/security-advisory.html","/drafts/upcoming-release.html",
				"/archive/2023/01.html","/archive/2023/03.html","/archive/2023/05.html","/archive/2023/07.html",
				"/archive/2023/09.html","/archive/2023/11.html","/archive/2024/01.html","/archive/2024/03.html",
				"/archive/2024/05.html","/archive/2024/07.html","/archive/2024/09.html","/archive/2024/11.html"],
				"pages":[],"linksNotChecked":[],"brokenLinks":[]}`,
			check: func(t *testing.T, server *fixture.Server) {
				for _, path := range server.Paths() {
					if path != "/robots.txt" && path != "/sitemap.xml" && !strings.HasPrefix(path, "/sitemaps/") {
						t.Errorf("greedy-bot audit requested %s", path)
					}
				}
			},
		},
		{
			file: "showcase/website-audit/main.fql",
			args: []string{"--param", "agent=ferret-audit", "--param", "maxPages=3", "--param", "maxLinks=2"},
			// Unchecked links in order: /docs/getting-started.html, /missing-promo.html, /news/, ...
			want: `{"agent":"ferret-audit",
				"summary":{"audited":3,"healthy":1,"withIssues":2,"unreachable":0,"linksChecked":2,"brokenLinks":1},
				"skippedByRobots":[],
				"pages":[{"path":"/","status":200,"title":"Ferret Supply Co. | Developer hardware","issues":[]},
				{"path":"/about.html","status":200,"title":"About us","issues":["missing meta description","duplicate h2"]},
				{"path":"/contact.html","status":200,"title":"Contact Ferret Supply Co. customer service, wholesale enquiries, returns and press",
				"issues":["title longer than 60 characters","empty meta description","missing h1"]}],
				"linksNotChecked":["/private/admin.html"],
				"brokenLinks":[{"path":"/missing-promo.html","status":404,"foundOn":["/"]}]}`,
			check: func(t *testing.T, server *fixture.Server) {
				// The link budget stops before /news/.
				expectHits(t, server, "/news/", 0)
				expectHits(t, server, "/missing-promo.html", 1)
			},
		},
		{
			file:  "showcase/news-digest/main.fql",
			args:  []string{"--param", "since=2024-04-01T00:00:00Z", "--param", `sections=["security","releases","tutorials","community"]`, "--param", "maxArticles=10"},
			want:  newsDigestReport,
			check: func(t *testing.T, server *fixture.Server) { expectHits(t, server, "/news/retired-story.html", 1) },
		},
		{
			file: "showcase/news-digest/main.fql",
			args: []string{"--param", "since=2024-05-03T00:00:00Z", "--param", `sections=["tutorials","security"]`, "--param", "maxArticles=10"},
			want: `{"since":"2024-05-03T00:00:00Z","stories":2,
				"timeline":[{"published":"2024-05-06T14:30:00Z","url":"/news/query-expressions.html","section":"tutorials"},
				{"published":"2024-05-04T08:15:00Z","url":"/news/security-advisory.html","section":"security"}],
				"sections":[
				{"section":"tutorials","items":[{"title":"Query expressions explained","author":"Brian Kernighan","published":"2024-05-06T14:30:00Z",
				"url":"/news/query-expressions.html","minutes":1,"summary":"A practical tour of query, query one, query count and query exists."}]},
				{"section":"security","items":[{"title":"Security advisory: firmware update for MN-03 monitors","author":"Chen Wei",
				"published":"2024-05-04T08:15:00Z","url":"/news/security-advisory.html","minutes":1,
				"summary":"Update MN-03 monitor firmware to fix a USB-C power negotiation issue."}]}],
				"skipped":{"failed":["/news/retired-story.html"],"notArticles":["/news/sale-banner.html"],
				"duplicates":[{"url":"/news/ferret-2-released.html","copies":1}],"undated":[]}}`,
		},
		{
			file: "showcase/news-digest/main.fql",
			args: []string{"--param", "since=2024-01-01T00:00:00Z", "--param", `sections=["releases","community"]`, "--param", "maxArticles=3"},
			// Sorted candidates: community-meetup, ferret-2-released-syndicated, ferret-2-released.
			want: `{"since":"2024-01-01T00:00:00Z","stories":2,
				"timeline":[{"published":"2024-05-02T09:00:00Z","url":"/news/ferret-2-released.html","section":"releases"},
				{"published":"2024-04-27T18:00:00Z","url":"/news/community-meetup.html","section":"community"}],
				"sections":[
				{"section":"releases","items":[{"title":"Ferret 2 released","author":"Ada Lovelace","published":"2024-05-02T09:00:00Z",
				"url":"/news/ferret-2-released.html","minutes":1,"summary":"The biggest Ferret release yet brings query expressions, faster execution and modules."}]},
				{"section":"community","items":[{"title":"Community meetup recap","author":"Dana Scott","published":"2024-04-27T18:00:00Z",
				"url":"/news/community-meetup.html","minutes":1,"summary":"Highlights from the spring community meetup."}]}],
				"skipped":{"failed":[],"notArticles":[],"duplicates":[{"url":"/news/ferret-2-released.html","copies":1}],"undated":[]}}`,
			check: func(t *testing.T, server *fixture.Server) {
				// Only three candidate pages fit the budget.
				expectHits(t, server, "/news/security-advisory.html", 0)
				expectHits(t, server, "/news/query-expressions.html", 0)
			},
		},
	})
}

// Eleven permitted pages. Titles over 60 characters, missing or empty
// descriptions, missing or repeated h1, and repeated h2 are issues. Twelve
// internal links remain after removing audited pages and the disallowed
// /private/admin.html: nine of them answer 404.
const websiteAuditReport = `{"agent":"ferret-audit",
	"summary":{"audited":11,"healthy":5,"withIssues":6,"unreachable":1,"linksChecked":12,"brokenLinks":9},
	"skippedByRobots":["/shop/cart.html","/private/admin.html"],
	"pages":[
	{"path":"/","status":200,"title":"Ferret Supply Co. | Developer hardware","issues":[]},
	{"path":"/about.html","status":200,"title":"About us","issues":["missing meta description","duplicate h2"]},
	{"path":"/contact.html","status":200,"title":"Contact Ferret Supply Co. customer service, wholesale enquiries, returns and press",
	"issues":["title longer than 60 characters","empty meta description","missing h1"]},
	{"path":"/shop/","status":200,"title":"Shop | Ferret Supply Co.","issues":["duplicate h2"]},
	{"path":"/shop/specs.html","status":200,"title":"Monitor comparison | Ferret Supply Co.","issues":[]},
	{"path":"/docs/getting-started.html","status":200,"title":"Getting started with Ferret Supply hardware","issues":["multiple h1"]},
	{"path":"/old-page.html","status":"unreachable","title":null,"issues":["page could not be loaded"]},
	{"path":"/news/","status":200,"title":"News | Ferret Supply Co.","issues":[]},
	{"path":"/news/ferret-2-released.html","status":200,"title":"Ferret 2 released | Ferret Supply News","issues":[]},
	{"path":"/news/query-expressions.html","status":200,"title":"Query expressions explained | Ferret Supply News","issues":[]},
	{"path":"/news/security-advisory.html","status":200,"title":"Security advisory: firmware update for MN-03 monitors | Ferret Supply News",
	"issues":["title longer than 60 characters"]}],
	"linksNotChecked":["/private/admin.html"],
	"brokenLinks":[
	{"path":"/missing-promo.html","status":404,"foundOn":["/"]},
	{"path":"/news/retired-story.html","status":404,"foundOn":["/news/"]},
	{"path":"/shop/cb-04.html","status":404,"foundOn":["/shop/"]},
	{"path":"/shop/hd-05.html","status":404,"foundOn":["/shop/"]},
	{"path":"/shop/kb-01.html","status":404,"foundOn":["/shop/"]},
	{"path":"/shop/lp-07.html","status":404,"foundOn":["/shop/"]},
	{"path":"/shop/mn-03.html","status":404,"foundOn":["/shop/"]},
	{"path":"/shop/ms-02.html","status":404,"foundOn":["/shop/"]},
	{"path":"/shop/wb-08.html","status":404,"foundOn":["/shop/"]}]}`

// Seven candidates. retired-story is missing, sale-banner is not an article
// and the syndicated copy shares its canonical URL with the original.
const newsDigestReport = `{"since":"2024-04-01T00:00:00Z","stories":4,
	"timeline":[
	{"published":"2024-05-06T14:30:00Z","url":"/news/query-expressions.html","section":"tutorials"},
	{"published":"2024-05-04T08:15:00Z","url":"/news/security-advisory.html","section":"security"},
	{"published":"2024-05-02T09:00:00Z","url":"/news/ferret-2-released.html","section":"releases"},
	{"published":"2024-04-27T18:00:00Z","url":"/news/community-meetup.html","section":"community"}],
	"sections":[
	{"section":"security","items":[{"title":"Security advisory: firmware update for MN-03 monitors","author":"Chen Wei",
	"published":"2024-05-04T08:15:00Z","url":"/news/security-advisory.html","minutes":1,
	"summary":"Update MN-03 monitor firmware to fix a USB-C power negotiation issue."}]},
	{"section":"releases","items":[{"title":"Ferret 2 released","author":"Ada Lovelace","published":"2024-05-02T09:00:00Z",
	"url":"/news/ferret-2-released.html","minutes":1,"summary":"The biggest Ferret release yet brings query expressions, faster execution and modules."}]},
	{"section":"tutorials","items":[{"title":"Query expressions explained","author":"Brian Kernighan","published":"2024-05-06T14:30:00Z",
	"url":"/news/query-expressions.html","minutes":1,"summary":"A practical tour of query, query one, query count and query exists."}]},
	{"section":"community","items":[{"title":"Community meetup recap","author":"Dana Scott","published":"2024-04-27T18:00:00Z",
	"url":"/news/community-meetup.html","minutes":1,"summary":"Highlights from the spring community meetup."}]}],
	"skipped":{"failed":["/news/retired-story.html"],"notArticles":["/news/sale-banner.html"],
	"duplicates":[{"url":"/news/ferret-2-released.html","copies":1}],"undated":[]}}`

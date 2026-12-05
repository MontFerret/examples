package cli

import (
	"testing"

	"github.com/MontFerret/examples/internal/fixture"
)

// The first three examples parse files beside the script and need no network.
func TestScrapingLocalExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			"scraping/html-parsing/main.fql", nil,
			// The last ingredient has no data attributes and no closing tag.
			`{"title":"Weeknight lentil soup","url":"#blank",
				"description":"A one-pot soup that is ready in 35 minutes.","servings":4,
				"outline":[{"level":1,"text":"Weeknight lentil soup"},{"level":2,"text":"Ingredients"},
				{"level":2,"text":"Method"},{"level":3,"text":"Tips"}],
				"ingredients":[{"name":"Red lentils","quantity":200,"unit":"g"},{"name":"Onion, diced","quantity":1,"unit":null},
				{"name":"Olive oil","quantity":2,"unit":"tbsp"},{"name":"Vegetable stock","quantity":1,"unit":"l"},
				{"name":"Salt and pepper","quantity":null,"unit":null}],
				"steps":["Soften the onion in the oil for 5 minutes.","Add the lentils and stock and simmer for 25 minutes.","Season and blend until smooth."],
				"hasNutrition":false,"tip":"Freezes well for up to three months."}`,
		},
		{
			"scraping/css-selectors/main.fql", nil,
			// Dana is a former member without a start year. Chen has no email.
			`{"currentCount":3,"engineers":["Ada Lovelace","Brian Kernighan"],"lead":"Ada Lovelace","third":"Chen Wei",
				"hasCareersLink":true,"hasInterns":false,
				"members":[
				{"name":"Ada Lovelace","role":"engineering","since":2019,"email":"ada@example.test","skills":["compilers","analysis"],"former":false},
				{"name":"Brian Kernighan","role":"engineering","since":2021,"email":"brian@example.test","skills":["tooling","docs","compilers"],"former":false},
				{"name":"Chen Wei","role":"design","since":2022,"email":null,"skills":["research"],"former":false},
				{"name":"Dana Scott","role":"support","since":null,"email":"dana@example.test","skills":[],"former":true}],
				"skills":["analysis","compilers","docs","research","tooling"]}`,
		},
		{
			"scraping/xpath/main.fql", nil,
			// The third book has no ISBN and no year. Status text is padded in the first book.
			`{"total":3,
				"titles":["The C Programming Language","Structure and Interpretation of Computer Programs","Notes on Structured Programming"],
				"books":[
				{"title":"The C Programming Language","isbn":"9780131103627","authors":["Brian Kernighan","Dennis Ritchie"],"year":1978,"status":"Available"},
				{"title":"Structure and Interpretation of Computer Programs","isbn":"9780262510875","authors":["Harold Abelson","Gerald Jay Sussman"],"year":1985,"status":"On loan"},
				{"title":"Notes on Structured Programming","isbn":null,"authors":["Edsger Dijkstra"],"year":null,"status":"Available"}],
				"available":["The C Programming Language","Notes on Structured Programming"],
				"last":"Notes on Structured Programming"}`,
		},
	})
}

func TestScrapingExamples(t *testing.T) {
	server := startFixtures(t)
	runWebExamples(t, server, []webCase{
		{
			file: "scraping/query-expressions/main.fql",
			// Nine cards with KB-01 listed twice. DK-06 has no details link.
			// Ratings of at least 4.5: KB-01 (4.6, twice) and HD-05 (4.8).
			want: `{"heading":"Catalog","cardCount":9,"listed":9,"hasSale":true,"hasReviews":false,
				"skus":["KB-01","MS-02","MN-03","HD-05","DK-06","LP-07","WB-08","CB-04"],
				"badges":["Bestseller","New","Sale"],"unpriced":["DK-06"],
				"title":"Shop | Ferret Supply Co.","firstBadge":"Bestseller","review":null,
				"summaries":[{"sku":"KB-01","name":"Mechanical keyboard","hasBadge":true},
				{"sku":"MS-02","name":"Wireless mouse","hasBadge":false},
				{"sku":"MN-03","name":"27-inch monitor","hasBadge":false}],
				"ratedSkus":["KB-01","HD-05","KB-01"]}`,
			// Repeated queries reuse the fetched document.
			check: func(t *testing.T, server *fixture.Server) { expectHits(t, server, "/shop/", 1) },
		},
		{
			file: "scraping/product-catalog/main.fql",
			// In stock with a price: 89.5 + 129 + 39 + 59 + 9.75.
			want: `{"listings":9,"duplicates":["KB-01"],"withoutPrice":["DK-06"],"inStockValue":326.25,
				"products":[
				{"sku":"KB-01","name":"Mechanical keyboard","price":89.5,"onSale":false,"stock":{"status":"in_stock","quantity":null},"rating":4.6,"badge":"Bestseller","url":"BASE/shop/kb-01.html","listings":2},
				{"sku":"MS-02","name":"Wireless mouse","price":24.99,"onSale":false,"stock":{"status":"out_of_stock","quantity":null},"rating":4.1,"badge":null,"url":"BASE/shop/ms-02.html","listings":1},
				{"sku":"MN-03","name":"27-inch monitor","price":1279,"onSale":false,"stock":{"status":"low_stock","quantity":3},"rating":null,"badge":null,"url":"BASE/shop/mn-03.html","listings":1},
				{"sku":"HD-05","name":"Studio headset","price":129,"onSale":false,"stock":{"status":"in_stock","quantity":null},"rating":4.8,"badge":"New","url":"BASE/shop/hd-05.html","listings":1},
				{"sku":"DK-06","name":"Docking station","price":null,"onSale":false,"stock":{"status":"preorder","quantity":null},"rating":null,"badge":null,"url":null,"listings":1},
				{"sku":"LP-07","name":"Laptop stand","price":39,"onSale":true,"stock":{"status":"in_stock","quantity":null},"rating":3.9,"badge":"Sale","url":"BASE/shop/lp-07.html","listings":1},
				{"sku":"WB-08","name":"Webcam","price":59,"onSale":false,"stock":{"status":"in_stock","quantity":null},"rating":4,"badge":null,"url":"BASE/shop/wb-08.html","listings":1},
				{"sku":"CB-04","name":"USB-C cable","price":9.75,"onSale":false,"stock":{"status":"in_stock","quantity":null},"rating":4.4,"badge":null,"url":"BASE/shop/cb-04.html","listings":1}]}`,
		},
		{
			file: "scraping/table-extraction/main.fql",
			// Price per pixel is lowest for MN-01: 149 / (1920*1080).
			want: `{"caption":"Monitors in stock",
				"monitors":[
				{"model":"MN-01 Office","sizeInches":24,"width":1920,"height":1080,"refreshHz":75,"price":149},
				{"model":"MN-02 Studio","sizeInches":27,"width":2560,"height":1440,"refreshHz":144,"price":329},
				{"model":"MN-03 Pro","sizeInches":27,"width":3840,"height":2160,"refreshHz":60,"price":1279},
				{"model":"MN-04 Gaming","sizeInches":32,"width":2560,"height":1440,"refreshHz":240,"price":null},
				{"model":"MN-05 Portable","sizeInches":15.6,"width":1920,"height":1080,"refreshHz":null,"price":null}],
				"incomplete":["MN-04 Gaming","MN-05 Portable"],"bestValue":"MN-01 Office",
				"inTheBox":[{"item":"Monitor","quantity":1},{"item":"Power cable","quantity":1},{"item":"USB-C cable","quantity":2}]}`,
		},
		{
			file: "scraping/article-extraction/main.fql",
			// Body words: 27+33+26+27 = 113 and 27+31+25 = 83; the advisory has 31+25+30.
			want: `{"articles":[
				{"page":"ferret-2-released","title":"Ferret 2 released","byline":"Ada Lovelace","siteName":"Ferret Supply News",
				"publishedAt":"2024-05-02T09:00:00Z","canonicalUrl":"BASE/news/ferret-2-released.html","section":"Releases",
				"tags":["release","ferret"],"words":113,"readingMinutes":1,
				"excerpt":"The biggest Ferret release yet brings query expressions, faster execution and modules.","isArticle":true},
				{"page":"community-meetup","title":"Community meetup recap","byline":"Dana Scott","siteName":"Ferret Supply News",
				"publishedAt":"2024-04-27T18:00:00Z","canonicalUrl":"BASE/news/community-meetup.html","section":"Community",
				"tags":["community","events"],"words":83,"readingMinutes":1,
				"excerpt":"Highlights from the spring community meetup.","isArticle":true},
				{"page":"ferret-2-released-syndicated","title":"Ferret 2 released","byline":"Ada Lovelace","siteName":"Ferret Supply News",
				"publishedAt":"2024-05-02T09:00:00Z","canonicalUrl":"BASE/news/ferret-2-released.html","section":"Releases",
				"tags":["release","ferret"],"words":113,"readingMinutes":1,
				"excerpt":"The biggest Ferret release yet brings query expressions, faster execution and modules.","isArticle":true},
				{"page":"sale-banner","title":"Spring sale","byline":null,"siteName":null,"publishedAt":null,"canonicalUrl":null,
				"section":null,"tags":[],"words":null,"readingMinutes":null,"excerpt":null,"isArticle":false}],
				"unique":[{"canonical":"/news/community-meetup.html","pages":["community-meetup"]},
				{"canonical":"/news/ferret-2-released.html","pages":["ferret-2-released","ferret-2-released-syndicated"]}],
				"advisory":{"words":86,"firstSentence":"A firmware issue affects MN-03 monitors manufactured before March 2024","markdownBlocks":1}}`,
		},
		{
			file: "scraping/link-extraction/main.fql",
			// <base href> points at /docs/. Fragments and utm_* parameters are dropped, so
			// two getting-started links and two shop links collapse.
			want: `{"base":"BASE/docs/","total":16,
				"byType":[{"type":"email","total":1},{"type":"empty","total":1},{"type":"fragment","total":1},
				{"type":"missing","total":1},{"type":"phone","total":1},{"type":"script","total":1},{"type":"web","total":10}],
				"internal":["/docs/getting-started.html","/shop/","/news/","/about.html","/ABOUT.html"],
				"external":["http://external.example.test/forum","https://external.example.test/forum/","https://vendor.example.test/drivers?os=linux"],
				"nofollow":["About (padded)"],"duplicates":2}`,
		},
		{
			file: "scraping/robots/main.fql",
			args: []string{"--param", `paths=["/","/shop/cart.html","/private/admin.html","/drafts/preview","/drafts/notes","/shop/?session=abc"]`},
			// ferret-audit has its own group, so the * allow for /drafts/preview does not apply to it.
			want: `{"groups":[{"agents":["*"],"crawlDelay":2,"rules":3},{"agents":["ferret-audit"],"crawlDelay":null,"rules":4},
				{"agents":["greedy-bot"],"crawlDelay":null,"rules":1}],
				"sitemaps":["/sitemap.xml","/sitemaps/news.xml"],
				"decisions":[
				{"path":"/","ferret-audit":true,"generic-crawler":true,"greedy-bot":false},
				{"path":"/shop/cart.html","ferret-audit":false,"generic-crawler":true,"greedy-bot":false},
				{"path":"/private/admin.html","ferret-audit":false,"generic-crawler":false,"greedy-bot":false},
				{"path":"/drafts/preview","ferret-audit":false,"generic-crawler":true,"greedy-bot":false},
				{"path":"/drafts/notes","ferret-audit":false,"generic-crawler":false,"greedy-bot":false},
				{"path":"/shop/?session=abc","ferret-audit":false,"generic-crawler":true,"greedy-bot":false}],
				"explained":[
				{"allowed":true,"directive":"allow","pattern":"/drafts/preview$","userAgent":"*"},
				{"allowed":false,"directive":"disallow","pattern":"/*?session=","userAgent":"Ferret-Audit"},
				{"allowed":true,"directive":null,"pattern":null,"userAgent":"ferret-audit"}],
				"missing":{"groups":0,"allowsPrivate":true},"robotsFileAllowed":true}`,
		},
		{
			file: "scraping/sitemap/main.fql",
			args: []string{"--param", "since=2024-05-01"},
			// pages.xml 9 + news.xml 6 (about.html repeated) + two archive years of 6.
			want: `{"index":{"type":"sitemapindex","sitemaps":["/sitemaps/pages.xml","/sitemaps/news.xml","/sitemaps/archive/index.xml"]},
				"discovered":26,"duplicates":1,"shallowFailed":true,
				"sources":["/sitemaps/pages.xml","/sitemaps/news.xml","/sitemaps/archive/2023.xml","/sitemaps/archive/2024.xml"],
				"sections":[{"section":"archive","total":12},{"section":"(root)","total":4},{"section":"news","total":4},
				{"section":"shop","total":3},{"section":"docs","total":1},{"section":"drafts","total":1},{"section":"private","total":1}],
				"changedSinceMay":[
				{"path":"/archive/2024/11.html","lastmod":"2024-11-28"},{"path":"/archive/2024/09.html","lastmod":"2024-09-28"},
				{"path":"/archive/2024/07.html","lastmod":"2024-07-28"},{"path":"/archive/2024/05.html","lastmod":"2024-05-28"},
				{"path":"/","lastmod":"2024-05-10"},{"path":"/shop/","lastmod":"2024-05-09"},{"path":"/news/","lastmod":"2024-05-08"},
				{"path":"/news/query-expressions.html","lastmod":"2024-05-06"},{"path":"/news/security-advisory.html","lastmod":"2024-05-04"},
				{"path":"/news/ferret-2-released.html","lastmod":"2024-05-02"}],
				"undated":["/shop/cart.html","/private/admin.html","/drafts/upcoming-release.html"],
				"topPriority":["/","/shop/","/news/security-advisory.html"]}`,
		},
		{
			file: "scraping/sitemap/stream.fql",
			args: []string{"--param", "section=news", "--param", "limit=2"},
			want: `[{"path":"/news/","source":"/sitemaps/news.xml"},{"path":"/news/ferret-2-released.html","source":"/sitemaps/news.xml"}]`,
			// The stream stops inside news.xml, so the archive branch is never fetched.
			check: func(t *testing.T, server *fixture.Server) {
				expectHits(t, server, "/sitemap.xml", 1)
				expectHits(t, server, "/sitemaps/news.xml", 1)
				if got := server.HitsPrefix("/sitemaps/archive/"); got != 0 {
					t.Errorf("archive sitemaps fetched %d times after the limit was reached", got)
				}
			},
		},
		{
			file: "scraping/sitemap/stream.fql",
			args: []string{"--param", "section=archive", "--param", "limit=3"},
			want: `[{"path":"/archive/2023/01.html","source":"/sitemaps/archive/2023.xml"},
				{"path":"/archive/2023/03.html","source":"/sitemaps/archive/2023.xml"},
				{"path":"/archive/2023/05.html","source":"/sitemaps/archive/2023.xml"}]`,
			check: func(t *testing.T, server *fixture.Server) {
				expectHits(t, server, "/sitemaps/archive/2023.xml", 1)
				expectHits(t, server, "/sitemaps/archive/2024.xml", 0)
			},
		},
	})
}

func TestScrapingFailures(t *testing.T) {
	server := startFixtures(t)

	// The static HTML driver applies the same loopback rule as the Core policy.
	runFailingExamples(t, []failingExampleCase{
		{"scraping/product-catalog/main.fql", []string{"--param", "base=" + server.URL()}, []string{"loopback address 127.0.0.1 is not allowed"}},
	})
	if got := len(server.Requests()); got != 0 {
		t.Fatalf("denied example reached the fixture %d times", got)
	}

	// web::sitemap does not use the Core network policy, so it reaches loopback
	// without --allow-loopback (MontFerret/contrib#163). This records the current behavior.
	runExamples(t, []exampleCase{{
		"scraping/sitemap/stream.fql",
		[]string{"--param", "base=" + server.URL(), "--param", "section=news", "--param", "limit=1"},
		`[{"path":"/news/","source":"/sitemaps/news.xml"}]`,
	}})
	if got := server.Hits("/sitemaps/news.xml"); got != 1 {
		t.Fatalf("sitemap requests without loopback access = %d", got)
	}
}

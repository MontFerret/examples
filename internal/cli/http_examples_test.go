package cli

import (
	"testing"

	"github.com/MontFerret/examples/internal/fixture"
)

func TestHTTPExamples(t *testing.T) {
	server := startFixtures(t)
	runWebExamples(t, server, []webCase{
		{
			file: "http/basic-requests/main.fql",
			// /api/redirect answers 302 to /api/users/1. A 404 is returned as a body.
			want: `{"user":{"id":1,"name":"Ada Lovelace","team":"research"},
				"headers":{"Accept":"application/json","X-Request-Id":"req-42"},
				"redirectedTo":"Ada Lovelace",
				"missing":{"error":"not_found","status":404},
				"reportLines":["Quarterly report","Orders: 6","Revenue: 1312.47"]}`,
			check: func(t *testing.T, server *fixture.Server) {
				expectHits(t, server, "/api/redirect", 1)
				expectHits(t, server, "/api/users/1", 2)
			},
		},
		{
			file: "http/rest-client/main.fql",
			// Five fixture products. User 1 has three orders, user 6 none.
			want: `{"productNames":["Mechanical keyboard","Wireless mouse","27-inch monitor","Studio headset","USB-C cable"],
				"first":"Ada Lovelace","productCount":5,"hasOrders":true,"farIdHasOrders":false,
				"shortcut":"ada@example.test",
				"full":{"ok":true,"status":200,"contentType":"application/json","sentHeaders":{"X-Client":"ferret-examples"}}}`,
		},
		{
			file: "http/parameterized-queries/main.fql",
			args: []string{"--param", "role=engineer", "--param", "team=platform", "--param", "search=e"},
			// Engineers: Brian, Chen, Eve. Platform engineers: Brian, Eve.
			// Active users whose name contains "e": Ada, Brian, Eve (Chen is inactive).
			want: `{"role":"engineer","byRole":["Brian Kernighan","Chen Wei","Eve Torres"],
				"byRoleAndTeam":["Brian Kernighan","Eve Torres"],
				"search":{"term":"e","active":true,"names":["Ada Lovelace","Brian Kernighan","Eve Torres"]},
				"requestId":"users-engineer"}`,
		},
		{
			file: "http/json-transformation/main.fql",
			args: []string{"--param", "user=1"},
			// Stock values: CB-04 9.75*120, HD-05 129*3, MN-03 279*6, KB-01 89.5*14 + MS-02 0.
			// User 1 orders: o-100 (KB-01 x1, CB-04 x3), o-102 cancelled, o-105 (MN-03 x1).
			// Open value: 89.5 + 29.25 + 279.
			want: `{"catalog":[
				{"category":"accessories","products":[{"sku":"CB-04","name":"USB-C cable","price":9.75,"status":"in stock"}],"stockValue":1170},
				{"category":"audio","products":[{"sku":"HD-05","name":"Studio headset","price":129,"status":"low"}],"stockValue":387},
				{"category":"displays","products":[{"sku":"MN-03","name":"27-inch monitor","price":279,"status":"in stock"}],"stockValue":1674},
				{"category":"peripherals","products":[
					{"sku":"KB-01","name":"Mechanical keyboard","price":89.5,"status":"in stock"},
					{"sku":"MS-02","name":"Wireless mouse","price":24.99,"status":"sold out"}],"stockValue":1253}],
				"user":1,
				"lines":[
				{"order":"o-100","status":"shipped","product":"Mechanical keyboard","quantity":1,"total":89.5},
				{"order":"o-100","status":"shipped","product":"USB-C cable","quantity":3,"total":29.25},
				{"order":"o-102","status":"cancelled","product":"Studio headset","quantity":1,"total":129},
				{"order":"o-105","status":"pending","product":"27-inch monitor","quantity":1,"total":279}],
				"openValue":397.75}`,
		},
		{
			file: "http/pagination/main.fql",
			args: []string{"--param", "pageSize=2", "--param", "maxPages=2", "--param", "team="},
			// Six users in pages of two. The budget stops after page 2 of 3.
			want: `{"pages":[{"page":1,"of":3,"ids":[1,2]},{"page":2,"of":3,"ids":[3,4]}],
				"users":[1,2,3,4],"requests":2,"complete":false,"resumeFrom":"/api/users?limit=2&page=3"}`,
			check: func(t *testing.T, server *fixture.Server) { expectHits(t, server, "/api/users", 2) },
		},
		{
			file: "http/pagination/main.fql",
			args: []string{"--param", "pageSize=2", "--param", "maxPages=5", "--param", "team=platform"},
			// Platform users 2, 4 and 5 fit in two pages, so the loop ends on next == none.
			want: `{"pages":[{"page":1,"of":2,"ids":[2,4]},{"page":2,"of":2,"ids":[5]}],
				"users":[2,4,5],"requests":2,"complete":true,"resumeFrom":null}`,
			check: func(t *testing.T, server *fixture.Server) { expectHits(t, server, "/api/users", 2) },
		},
		{
			file: "http/aggregation/main.fql",
			// Not cancelled: o-100 118.75 and o-105 279 (research, Ada); o-101 558 (Brian),
			// o-103 49.98+9.75 (Dana), o-104 129+84.5 (Eve) for platform. o-104 sells KB-01
			// below the catalog price of 89.5.
			want: `{"users":6,"usersWithoutOrders":["Chen Wei","Farid Haddad"],
				"teams":[
				{"team":"platform","orders":3,"revenue":831.23,"customers":["Brian Kernighan","Dana Scott","Eve Torres"]},
				{"team":"research","orders":2,"revenue":397.75,"customers":["Ada Lovelace"]}],
				"revenue":1228.98,"repriced":["KB-01"]}`,
			check: func(t *testing.T, server *fixture.Server) {
				// One user list, one catalog, and one orders request per user.
				expectHits(t, server, "/api/users", 1)
				expectHits(t, server, "/api/products", 1)
				if got := server.HitsPrefix("/api/users/"); got != 6 {
					t.Errorf("order requests = %d, want 6", got)
				}
			},
		},
		{
			file: "http/request-bodies/main.fql",
			// KB-01 x2 at 89.5. User 9, ZZ-99 and quantity 0 are all invalid.
			want: `{"json":{"method":"POST","contentType":"application/json","body":{"name":"Ada","tags":["admin","research"]}},
				"put":{"method":"PUT","query":{"version":"2"},"body":{"name":"Ada Lovelace"}},
				"form":{"contentType":"application/x-www-form-urlencoded","fields":{"email":"ada@example.test","topics":["queries","scraping"]}},
				"lowLevel":{"contentType":"application/json","body":{"source":"io::net::http"}},
				"text":{"contentType":"text/plain","body":"plain text body"},
				"orders":[{"status":201,"id":"o-200","total":179},
				{"status":422,"problems":["userId does not exist","lines[0].sku is unknown","lines[0].quantity must be positive"]}]}`,
		},
		{
			file: "http/error-handling/main.fql",
			want: `{"missingUser":null,"brokenJson":null,
				"checks":[
				{"path":"/api/users/1","ok":true,"status":200,"error":null},
				{"path":"/api/users/99","ok":false,"status":404,"error":"not_found"},
				{"path":"/api/status/422","ok":false,"status":422,"error":"unprocessable_entity"},
				{"path":"/api/status/500","ok":false,"status":500,"error":"internal_server_error"},
				{"path":"/api/users?page=0","ok":false,"status":400,"error":"invalid_paging"}],
				"nobody":[],
				"lookups":[{"id":1,"found":true,"name":"Ada Lovelace"},{"id":42,"found":false},{"id":3,"found":true,"name":"Chen Wei"}],
				"failed":[42]}`,
		},
		{
			file: "http/retry-backoff/main.fql",
			// report fails twice and succeeds on attempt 3. export fails 5 times, more than
			// 1 + 3 attempts. invoice fails once. A 404 is not retried.
			want: `{"recovered":{"value":"ready","attempt":3},"exhausted":{"gaveUp":true},
				"manual":[
				{"path":"/api/flaky/invoice?fail=1","attempts":2,"statuses":[503,200],"ok":true,"value":"ready"},
				{"path":"/api/users/99","attempts":1,"statuses":[404],"ok":false,"value":null}],
				"order":"o-200"}`,
			check: func(t *testing.T, server *fixture.Server) {
				expectHits(t, server, "/api/flaky/report", 3)
				expectHits(t, server, "/api/flaky/export", 4)
				expectHits(t, server, "/api/flaky/invoice", 2)
				expectHits(t, server, "/api/users/99", 1)
				// The non-idempotent POST is sent exactly once.
				expectHits(t, server, "/api/orders", 1)
			},
		},
		{
			file: "http/content-negotiation/main.fql",
			// The fixture PNG is a 68-byte 1x1 image.
			want: `{"json":{"title":"Quarterly report","orders":6,"revenue":1312.47},
				"text":["Quarterly report","Orders: 6","Revenue: 1312.47"],
				"csv":[{"title":"Quarterly report","orders":"6","revenue":"1312.47"}],
				"refused":{"status":406,"error":"not_acceptable"},
				"image":{"contentType":"image/png","bytes":68,"isPng":true}}`,
		},
	})
}

func TestHTTPFailures(t *testing.T) {
	server := startFixtures(t)

	// The Core network policy denies loopback unless the host opts in.
	runFailingExamples(t, []failingExampleCase{
		{"http/basic-requests/main.fql", []string{"--param", "base=" + server.URL()}, []string{"not allowed"}},
		{"http/rest-client/main.fql", []string{"--param", "base=" + server.URL()}, []string{"not allowed"}},
	})
	if got := len(server.Requests()); got != 0 {
		t.Fatalf("denied examples reached the fixture %d times", got)
	}

	// A module request timeout cannot be recovered with on error yet, so the
	// program fails (MontFerret/ferret#1167).
	runFailingExamples(t, []failingExampleCase{
		{"http/error-handling/timeout.fql", webArgs(server, "--param", "ms=2000", "--param", "timeout=50"), []string{"deadline exceeded"}},
	})
}

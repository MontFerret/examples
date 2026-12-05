//go:build browser

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/examples/internal/fixture"
)

// Browser tests need a dedicated Chromium endpoint that can reach this
// process's loopback, for example the container started by
// scripts/verify-browser.sh. They fail instead of skipping without one, so a
// green run always means a real browser executed the examples.
func browserEndpoint(t *testing.T) string {
	t.Helper()
	address := os.Getenv("FERRET_EXAMPLES_CDP")
	if address == "" {
		t.Fatal("FERRET_EXAMPLES_CDP is not set; run make verify-browser")
	}

	// A freshly started container needs a few seconds before DevTools answers.
	var version struct{ Browser string }
	deadline := time.Now().Add(60 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		err := getJSON(ctx, address+"/json/version", &version)
		cancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("browser at %s is not ready: %v", address, err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Logf("browser: %s", version.Browser)

	return address
}

func getJSON(ctx context.Context, url string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(target)
}

// openPages lists the page targets the browser currently has.
func openPages(t *testing.T, address string) []string {
	t.Helper()
	var targets []struct{ Type, URL string }
	if err := getJSON(t.Context(), address+"/json/list", &targets); err != nil {
		t.Fatal(err)
	}
	var pages []string
	for _, target := range targets {
		if target.Type == "page" {
			pages = append(pages, target.URL)
		}
	}
	return pages
}

// expectNoFixturePages fails when a page from the fixture is still open.
func expectNoFixturePages(t *testing.T, address string, server *fixture.Server) {
	t.Helper()
	for _, url := range openPages(t, address) {
		if strings.HasPrefix(url, server.URL()) {
			t.Errorf("page left open after the run: %s", url)
		}
	}
}

func browserArgs(address string, server *fixture.Server, args ...string) []string {
	return append([]string{"--cdp", address}, webArgs(server, args...)...)
}

func TestBrowserExamples(t *testing.T) {
	address := browserEndpoint(t)
	server := startFixtures(t)

	cases := []struct {
		file string
		args []string
		want string
	}{
		{
			"browser/js-rendered/main.fql", nil,
			// The static driver sees the empty list. The script renders four picks.
			`{"static":{"title":"Team picks","picks":0,"hasNoscriptFallback":true},
				"browser":{"title":"Team picks (4)","picks":[
				{"sku":"KB-01","name":"Mechanical keyboard","votes":12},{"sku":"HD-05","name":"Studio headset","votes":9},
				{"sku":"MN-03","name":"27-inch monitor","votes":7},{"sku":"CB-04","name":"USB-C cable","votes":3}]}}`,
		},
		{
			"browser/dynamic-waiting/main.fql", nil,
			// Five fixture products arrive after 400ms. MS-02 has no stock.
			`{"before":{"rows":0,"state":"loading"},"after":{"rows":5,"status":"5 products","spinner":false},
				"soldOut":"MS-02","discontinued":"not listed"}`,
		},
		{
			"browser/form-interaction/main.fql",
			[]string{"--param", "name=Ada Lovelace", "--param", "email=ada@example.test", "--param", "plan=team"},
			`{"rejected":{"url":"/app/form.html","errors":["Name is required","Email is invalid"]},
				"filled":{"name":"Ada Lovelace","plan":["team"],"security":true,"releases":false},
				"confirmation":{"url":"/app/signup","title":"Welcome","name":"Ada Lovelace","plan":"team","topics":["security"]}}`,
		},
		{
			"browser/navigation/main.fql", []string{"--param", "maxPages=5"},
			// Three parts. Back from part 3 is part 2.
			`{"pages":[{"path":"/app/docs/1.html","heading":"Part 1"},{"path":"/app/docs/2.html","heading":"Part 2"},
				{"path":"/app/docs/3.html","heading":"Part 3"}],
				"visited":3,"reachedEnd":true,"back":"/app/docs/2.html","forward":"/app/docs/3.html","returnedTo":"Guide part 1"}`,
		},
		{
			"browser/navigation/main.fql", []string{"--param", "maxPages=2"},
			`{"pages":[{"path":"/app/docs/1.html","heading":"Part 1"},{"path":"/app/docs/2.html","heading":"Part 2"}],
				"visited":2,"reachedEnd":false,"back":"/app/docs/1.html","forward":"/app/docs/2.html","returnedTo":"Guide part 1"}`,
		},
		{
			"browser/infinite-scroll/main.fql", []string{"--param", "maxScrolls=10"},
			// Feed pages of three overlapping by one: p1-p3, p3-p5, p5-p7, p7-p8.
			`{"rounds":[{"scroll":1,"page":2,"posts":6},{"scroll":2,"page":3,"posts":9},{"scroll":3,"page":4,"posts":11}],
				"exhausted":true,"endShown":true,"rendered":11,"unique":8,"repeated":["p3","p5","p7"],
				"titles":["Ferret 2 released","Query expressions explained","Writing a REST client in FQL","Waiting for dynamic content",
				"Scraping tables into records","Robots.txt for crawler authors","Streaming large sitemaps","Testing with fixture servers"]}`,
		},
		{
			"browser/infinite-scroll/main.fql", []string{"--param", "maxScrolls=1"},
			`{"rounds":[{"scroll":1,"page":2,"posts":6}],"exhausted":false,"endShown":false,"rendered":6,"unique":5,"repeated":["p3"],
				"titles":["Ferret 2 released","Query expressions explained","Writing a REST client in FQL","Waiting for dynamic content","Scraping tables into records"]}`,
		},
		{
			"browser/network-observation/main.fql", nil,
			`{"response":{"path":"/api/report","status":200,"type":"fetch","contentType":"application/json","vary":"Accept"},
				"finished":{"path":"/api/status/404","failed":false,"body":{"error":"not_found","message":"Not Found","status":404},"truncated":false},
				"silent":"no request"}`,
		},
		{
			"browser/session-state/main.fql", nil,
			`{"anonymous":"/app/login.html",
				"signedIn":{"path":"/app/account","user":"demo","cookie":{"value":"fixture-session-1","path":"/app","httpOnly":true}},
				"themed":"dark","afterDelete":"/app/login.html","cookies":["theme"]}`,
		},
		{
			"browser/frames/main.fql", nil,
			`{"frames":[{"name":"","path":"/app/frames.html","title":"Dashboard"},{"name":"stats","path":"/app/frame-stats.html","title":"Stats"},
				{"name":"alerts","path":"/app/frame-alerts.html","title":"Alerts"},{"name":"news","path":"/app/frame-news.html","title":"Headlines"}],
				"metrics":{"orders":6,"revenue":1228.98},"alerts":["MS-02 is sold out","HD-05 stock is low"],
				"headlines":["Ferret 2 released","Security advisory for MN-03"],"topLevelAlerts":0}`,
		},
		{
			"browser/artifacts/main.fql", nil,
			// Signature, IHDR length and type, width 640 (0x280) and height 360 (0x168).
			`{"png":{"header":"iVBORw0KGgoAAAANSUhEUgAAAoAAAAFo","bytes":true},"pdf":{"signature":"%PDF-","complete":true,"bytes":true}}`,
		},
		{
			"showcase/dynamic-catalog/main.fql",
			[]string{"--param", "maxPages=10", "--param", `categories=["peripherals","audio"]`},
			dynamicCatalogReport,
		},
		{
			"showcase/dynamic-catalog/main.fql",
			[]string{"--param", "maxPages=2", "--param", "categories=[]"},
			// Only the first six listings: KB-01 MS-02 MN-03 HD-05 CB-04 LP-07.
			// Mean price 1571.24 / 6.
			`{"crawl":{"pages":4,"visited":2,"listings":6,"products":6},"filters":[],"duplicates":[],
				"availability":[{"status":"in_stock","total":4},{"status":"low_stock","total":1},{"status":"out_of_stock","total":1}],
				"prices":{"min":9.75,"max":1279,"mean":261.87,"onRequest":[]},
				"onSale":[{"sku":"LP-07","price":39,"discount":20}],"lowStock":[{"sku":"MN-03","left":3}],
				"unavailable":["MS-02"],"skusSeen":6}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			runExamples(t, []exampleCase{{tc.file, browserArgs(address, server, tc.args...), tc.want}})
			expectNoFixturePages(t, address, server)
		})
	}
}

// Twelve listings over four pages of three. KB-01 and HD-05 are listed twice.
// LP-07 is $39 instead of $49 (20% off). Mean over nine priced products:
// (89.5+24.99+1279+129+9.75+39+449+59+79.9)/9.
const dynamicCatalogReport = `{"crawl":{"pages":4,"visited":4,"listings":12,"products":10},
	"filters":[{"category":"peripherals","pages":2,"skus":["KB-01","MS-02","KB-01","WB-08"]},
	{"category":"audio","pages":1,"skus":["HD-05","SP-09","HD-05"]}],
	"duplicates":[{"sku":"KB-01","positions":[0,6]},{"sku":"HD-05","positions":[3,11]}],
	"availability":[{"status":"backorder","total":1},{"status":"in_stock","total":5},{"status":"low_stock","total":2},{"status":"out_of_stock","total":2}],
	"prices":{"min":9.75,"max":1279,"mean":239.9,"onRequest":["DK-06"]},
	"onSale":[{"sku":"LP-07","price":39,"discount":20}],
	"lowStock":[{"sku":"MN-03","left":3},{"sku":"MN-04","left":2}],
	"unavailable":["MS-02","DK-06","SP-09"],"skusSeen":10}`

// Cancelling a run in the middle of a browser wait ends it promptly and
// closes the page it opened.
func TestBrowserCancellationClosesPages(t *testing.T) {
	address := browserEndpoint(t)
	server := startFixtures(t)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	var stdout bytes.Buffer
	go func() {
		args := append([]string{"run", filepath.Join("testdata", "browser-wait.fql")}, browserArgs(address, server)...)
		done <- Execute(ctx, args, &stdout, io.Discard)
	}()

	// Cancel once the page has loaded its data, so the wait is in progress.
	deadline := time.Now().Add(30 * time.Second)
	for server.Hits("/api/products") == 0 {
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("the page never started loading")
		}
		time.Sleep(20 * time.Millisecond)
	}
	started := time.Now()
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) && !strings.Contains(fmt.Sprint(err), "context canceled") {
			t.Fatalf("error = %v", err)
		}
		if stdout.Len() != 0 {
			t.Fatalf("cancelled run printed %q", stdout.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("cancellation did not stop the browser wait")
	}
	t.Logf("run stopped %s after cancellation", time.Since(started).Round(time.Millisecond))
	expectNoFixturePages(t, address, server)
}

// A failing run, here a timeout in a browser wait, still releases its page.
func TestBrowserFailureClosesPages(t *testing.T) {
	address := browserEndpoint(t)
	server := startFixtures(t)

	runFailingExamples(t, []failingExampleCase{{
		"../internal/cli/testdata/browser-wait.fql",
		browserArgs(address, server, "--timeout", "5s"),
		[]string{"deadline exceeded"},
	}})
	expectNoFixturePages(t, address, server)
}

// An origin policy blocks requests to origins the host did not list. The
// fixture's request log shows that the blocked request never arrived.
func TestBrowserOriginPolicy(t *testing.T) {
	address := browserEndpoint(t)
	allowed := startFixtures(t)
	blocked := startFixtures(t)

	runFailingExamples(t, []failingExampleCase{{
		"browser/js-rendered/main.fql",
		[]string{"--cdp", address, "--browser-origin", allowed.URL(), "--allow-loopback", "--param", "base=" + blocked.URL()},
		[]string{},
	}})
	// The example's static driver is not covered by the browser policy, so the
	// only request that may arrive is its single fetch of the page.
	if got := blocked.Requests(); len(got) != 1 {
		t.Fatalf("blocked origin received %+v, want only the static driver's request", got)
	}
}

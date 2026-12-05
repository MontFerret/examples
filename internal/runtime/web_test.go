package runtime

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/api"
	"github.com/MontFerret/wire/client"
)

func webServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/item":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"name":"keyboard"}`)
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<html><head><title>Shop</title></head><body><p class="x">one</p><p class="x">two</p></body></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

const webQuery = `let api = net::rest::client({ baseUrl: @base, encoding: "json" })
let page = web::html::open(@base + "/page")
return {
  item: (query one "/api/item" in api).name,
  title: page.title,
  paragraphs: query count "p.x" in page using css,
  robots: web::robots::allows(web::robots::parse("User-agent: *\nDisallow: /p"), "/page")
}`

// Local and Wire sessions share one host, so both get the same modules,
// drivers and loopback permission.
func TestWireSharesWebModulesAndNetworkPolicy(t *testing.T) {
	server := webServer(t)
	dir := t.TempDir()
	path := writeQuery(t, dir, webQuery)
	params := map[string]any{"base": server.URL}
	host := openHost(t, t.TempDir(), Config{AllowLoopback: true})
	want := `{"item":"keyboard","title":"Shop","paragraphs":2,"robots":false}`

	local := make(chan []byte, 1)
	finish := make(chan struct{})
	address, _, wait := startWire(t, host.Engine, func(ctx context.Context) error {
		result, err := RunFile(ctx, host.Engine, path, params)
		if err != nil {
			return err
		}
		local <- result
		select {
		case <-finish:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}, nil)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	remote, err := client.New(ctx, address, client.WithInsecure())
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer closeHandle(t, remote)
		output, err := remote.Run(ctx, api.NewSource(path, webQuery), api.WithParams(params))
		if err != nil {
			t.Fatal(err)
		}
		defer closeHandle(t, output)
		content, err := output.Collect(ctx)
		if err != nil || content == nil {
			t.Fatalf("remote = %+v, %v", content, err)
		}
		if !sameJSON(t, content.Data, want) {
			t.Errorf("remote = %s, want %s", content.Data, want)
		}
		if got := receive(t, local); !sameJSON(t, got, want) {
			t.Errorf("local = %s, want %s", got, want)
		}
	}()
	close(finish)
	if err := wait(); err != nil {
		t.Fatal(err)
	}
}

// Without AllowLoopback, Core HTTP, REST and the static HTML driver all refuse
// loopback addresses.
func TestLoopbackIsDeniedByDefault(t *testing.T) {
	server := webServer(t)
	dir := t.TempDir()
	host := openHost(t, t.TempDir(), Config{})
	for name, query := range map[string]string{
		"http": `return io::net::http::get(@base + "/api/item")`,
		"rest": `return query one "/api/item" in net::rest::client({ baseUrl: @base, encoding: "json" })`,
		"html": `return web::html::open(@base + "/page").title`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := RunFile(t.Context(), host.Engine, writeQuery(t, dir, query), map[string]any{"base": server.URL})
			if err == nil || !strings.Contains(err.Error(), "not allowed") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

// The browser driver is registered only for an explicit endpoint.
func TestBrowserDriverIsOptIn(t *testing.T) {
	host := openHost(t, t.TempDir(), Config{AllowLoopback: true})
	path := writeQuery(t, t.TempDir(), `return web::html::open("http://127.0.0.1:1/", { driver: "cdp" })`)
	_, err := RunFile(t.Context(), host.Engine, path, nil)
	if err == nil || !strings.Contains(err.Error(), "cdp") {
		t.Fatalf("error = %v", err)
	}
}

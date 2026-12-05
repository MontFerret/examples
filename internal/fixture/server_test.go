package fixture

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(body)
}

func start(t *testing.T) *Server {
	t.Helper()
	server, err := Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	return server
}

func TestStartRejectsNonLoopbackAddresses(t *testing.T) {
	for _, address := range []string{"0.0.0.0:0", ":0", "192.168.1.10:0", "example.test:80"} {
		if server, err := Start(address); err == nil {
			server.Close()
			t.Errorf("Start(%q) succeeded", address)
		}
	}
}

func TestSiteTemplatesUseTheRequestOrigin(t *testing.T) {
	server := start(t)
	status, body := get(t, server.URL()+"/robots.txt")
	if status != http.StatusOK || !strings.Contains(body, "Sitemap: "+server.URL()+"/sitemap.xml") {
		t.Fatalf("robots.txt = %d %q", status, body)
	}
	if strings.Contains(body, "{{origin}}") {
		t.Fatal("placeholder left in robots.txt")
	}
}

func TestResponsesAreDeterministic(t *testing.T) {
	server := start(t)
	for _, path := range []string{"/api/users?limit=2", "/sitemap.xml", "/shop/", "/api/feed?page=2"} {
		_, first := get(t, server.URL()+path)
		_, second := get(t, server.URL()+path)
		if first != second {
			t.Errorf("%s changed between requests", path)
		}
	}
}

func TestFlakyResourceAndCounters(t *testing.T) {
	server := start(t)
	var statuses []int
	for range 3 {
		status, _ := get(t, server.URL()+"/api/flaky/x?fail=2")
		statuses = append(statuses, status)
	}
	if statuses[0] != 503 || statuses[1] != 503 || statuses[2] != 200 {
		t.Fatalf("statuses = %v", statuses)
	}
	if got := server.Hits("/api/flaky/x"); got != 3 {
		t.Fatalf("hits = %d", got)
	}

	// Reset forgets both the log and the failure budget.
	server.Reset()
	if status, _ := get(t, server.URL()+"/api/flaky/x?fail=1"); status != 503 || server.Hits("/api/flaky/x") != 1 {
		t.Fatalf("after reset: status %d, hits %d", status, server.Hits("/api/flaky/x"))
	}
}

func TestPaginationLinks(t *testing.T) {
	server := start(t)
	var page struct {
		Items []struct{ ID int }
		Next  *string
	}
	_, body := get(t, server.URL()+"/api/users?limit=4&team=platform")
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 3 || page.Next != nil {
		t.Fatalf("platform users = %+v", page)
	}
}

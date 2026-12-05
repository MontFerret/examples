//go:build database

package cli

import (
	"testing"

	"github.com/MontFerret/examples/internal/fixture/database"
)

func TestDatabaseDataSyncShowcase(t *testing.T) {
	pg := database.NewPostgres(t)
	file := "showcase/data-sync/main.fql"
	run := func(batch string) string { return runDatabase(t, file, pgArgs(pg, "--param", "batch="+batch)...) }
	rejected := `[{"source":"billing","line":5,"problems":["email is required"]},{"source":"signups","line":3,"problems":["email is malformed"]}]`

	// day1: 4 billing + 3 signup rows. GRACE@ and grace@ merge, billing wins.
	// The blank email and "not-an-email" are rejected; four customers are new.
	assertJSON(t, run("day1"), `{"batch":"day1","staged":7,"candidates":6,
		"summary":{"new":4,"modified":0,"unchanged":0,"rejected":2},
		"changes":[{"email":"ada@example.com","action":"new","fields":[]},{"email":"grace@example.com","action":"new","fields":[]},
			{"email":"linus@example.com","action":"new","fields":[]},{"email":"margaret@example.com","action":"new","fields":[]}],
		"rejected":`+rejected+`,"applied":{"rowsWritten":4,"run":1},"destinationCount":4}`)
	// Replaying day1 writes nothing and records no run.
	assertJSON(t, run("day1"), `{"batch":"day1","staged":7,"candidates":6,
		"summary":{"new":0,"modified":0,"unchanged":4,"rejected":2},"changes":[],
		"rejected":`+rejected+`,"applied":{"rowsWritten":0,"run":null},"destinationCount":4}`)
	// day2: Ada's plan and Margaret's name change; Yukihiro is new.
	day2 := `{"batch":"day2","staged":5,"candidates":5,
		"summary":{"new":1,"modified":2,"unchanged":2,"rejected":0},
		"changes":[{"email":"ada@example.com","action":"modified","fields":[{"field":"plan","from":"pro","to":"enterprise"}]},
			{"email":"margaret@example.com","action":"modified","fields":[{"field":"name","from":"Margaret Hamilton","to":"Margaret H. Hamilton"}]},
			{"email":"yukihiro@example.com","action":"new","fields":[]}],
		"rejected":[],"applied":{"rowsWritten":3,"run":2},"destinationCount":5}`
	assertJSON(t, run("day2"), day2)
	assertJSON(t, run("day2"), `{"batch":"day2","staged":5,"candidates":5,
		"summary":{"new":0,"modified":0,"unchanged":5,"rejected":0},"changes":[],
		"rejected":[],"applied":{"rowsWritten":0,"run":null},"destinationCount":5}`)

	// Independent state: no duplicates, invalid records never written,
	// revisions count real changes only, and two runs were recorded.
	checks := map[string]int64{
		"select count(*) from showcase_sync.customers":                                                      5,
		"select count(distinct email) from showcase_sync.customers":                                         5,
		"select count(*) from showcase_sync.customers where email not like '%@%.%'":                         0,
		"select revision from showcase_sync.customers where email = 'ada@example.com'":                      2,
		"select revision from showcase_sync.customers where email = 'linus@example.com'":                    1,
		"select count(*) from showcase_sync.runs":                                                           2,
		"select count(*) from showcase_sync.customers where name = 'まつもと ゆきひろ'":                             1,
		"select count(*) from showcase_sync.customers where email = 'grace@example.com' and country = 'US'": 1,
	}
	for query, want := range checks {
		if got := pg.QueryInt(t, query); got != want {
			t.Errorf("%s = %d, want %d", query, got, want)
		}
	}
}

func TestDatabaseCatalogCacheShowcase(t *testing.T) {
	pg := database.NewPostgres(t)
	r := database.NewRedis(t)
	file := "showcase/catalog-cache/main.fql"
	ops := `operations=[{"op":"get","sku":"GRINDER"},{"op":"get","sku":"GRINDER"},{"op":"get","sku":"TEAPOT"},
		{"op":"update","sku":"GRINDER","priceCents":7950},{"op":"get","sku":"GRINDER"},
		{"op":"get","sku":"BEAN-1KG"},{"op":"invalidate","sku":"BEAN-1KG"},{"op":"get","sku":"BEAN-1KG"},{"op":"get","sku":"KETTLE"}]`
	run := func() string {
		args := append(pgArgs(pg), redisArgs(r, "--param", ops)...)
		return runDatabase(t, file, args...)
	}
	grinder := func(cents int) string {
		if cents == 8900 {
			return `{"sku":"GRINDER","name":"Burr grinder","priceCents":8900,"tags":["equipment"]}`
		}
		return `{"sku":"GRINDER","name":"Burr grinder","priceCents":7950,"tags":["equipment"]}`
	}
	beans := `{"sku":"BEAN-1KG","name":"Coffee beans 1 kg","priceCents":2400,"tags":["coffee","beans"]}`
	kettle := `{"sku":"KETTLE","name":"Gooseneck kettle","priceCents":5900,"tags":["equipment","water"]}`
	cached := `[{"sku":"BEAN-1KG","ttlBounded":true},{"sku":"GRINDER","ttlBounded":true},{"sku":"KETTLE","ttlBounded":true}]`

	// Cold cache: a miss, a hit, an unknown SKU, an update that evicts, then
	// a reload with the new price; invalidation forces another reload.
	assertJSON(t, run(), `{"results":[
		{"op":"get","sku":"GRINDER","source":"database","product":`+grinder(8900)+`},
		{"op":"get","sku":"GRINDER","source":"cache","product":`+grinder(8900)+`},
		{"op":"get","sku":"TEAPOT","source":"missing","product":null},
		{"op":"update","sku":"GRINDER","updated":1,"evicted":1},
		{"op":"get","sku":"GRINDER","source":"database","product":`+grinder(7950)+`},
		{"op":"get","sku":"BEAN-1KG","source":"database","product":`+beans+`},
		{"op":"invalidate","sku":"BEAN-1KG","evicted":1},
		{"op":"get","sku":"BEAN-1KG","source":"database","product":`+beans+`},
		{"op":"get","sku":"KETTLE","source":"database","product":`+kettle+`}],
		"sources":[{"source":"cache","lookups":1},{"source":"database","lookups":5},{"source":"missing","lookups":1}],
		"cached":`+cached+`}`)

	// The database holds the new price; the cache holds the normalized
	// document with a bounded TTL; the unknown SKU was not cached.
	if n := pg.QueryInt(t, "select (price * 100)::int from showcase_catalog.products where sku = 'GRINDER'"); n != 7950 {
		t.Fatalf("database price = %d", n)
	}
	doc, err := r.Client.Get(t.Context(), r.Key("product:GRINDER")).Result()
	if err != nil {
		t.Fatal(err)
	}
	assertJSON(t, doc, grinder(7950))
	if ttl, _ := r.Client.TTL(t.Context(), r.Key("product:GRINDER")).Result(); ttl <= 0 || ttl.Seconds() > 300 {
		t.Fatalf("ttl = %s", ttl)
	}
	if n, _ := r.Client.Exists(t.Context(), r.Key("product:TEAPOT")).Result(); n != 0 {
		t.Fatal("a missing product was cached")
	}

	// A change made directly in the database is invisible while the cached
	// copy lives: cache-aside is not transactionally consistent.
	if _, err := pg.DB.ExecContext(t.Context(), "update showcase_catalog.products set price = 99 where sku = 'KETTLE'"); err != nil {
		t.Fatal(err)
	}

	// Warm cache: the seed does not overwrite the updated price, and every
	// first read is a hit, including the stale kettle.
	assertJSON(t, run(), `{"results":[
		{"op":"get","sku":"GRINDER","source":"cache","product":`+grinder(7950)+`},
		{"op":"get","sku":"GRINDER","source":"cache","product":`+grinder(7950)+`},
		{"op":"get","sku":"TEAPOT","source":"missing","product":null},
		{"op":"update","sku":"GRINDER","updated":1,"evicted":1},
		{"op":"get","sku":"GRINDER","source":"database","product":`+grinder(7950)+`},
		{"op":"get","sku":"BEAN-1KG","source":"cache","product":`+beans+`},
		{"op":"invalidate","sku":"BEAN-1KG","evicted":1},
		{"op":"get","sku":"BEAN-1KG","source":"database","product":`+beans+`},
		{"op":"get","sku":"KETTLE","source":"cache","product":`+kettle+`}],
		"sources":[{"source":"cache","lookups":4},{"source":"database","lookups":2},{"source":"missing","lookups":1}],
		"cached":`+cached+`}`)
	if n := pg.QueryInt(t, "select count(*) from showcase_catalog.products"); n != 3 {
		t.Fatalf("products = %d", n)
	}
}

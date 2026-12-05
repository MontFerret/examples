//go:build database

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/examples/internal/fixture/database"
)

// These tests need the PostgreSQL and Redis servers that
// scripts/verify-database.sh starts. Each test gets its own database or key
// prefix. Expected values are derived by hand from the data in each program,
// and persisted state is checked with independent clients.

// runDatabase runs a committed example and returns its stdout. It fails on
// any error or stderr output.
func runDatabase(t *testing.T, file string, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	path := filepath.Join("../../examples", file)
	full := append([]string{"run", path, "--timeout", "30s"}, args...)
	if err := Execute(t.Context(), full, &stdout, &stderr); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
	return stdout.String()
}

func pgArgs(pg *database.Postgres, args ...string) []string {
	return append([]string{"--enable-postgres", "--param", "postgres=" + pg.URL}, args...)
}

func redisArgs(r *database.Redis, args ...string) []string {
	return append([]string{"--enable-redis", "--param", "redis=" + r.URL, "--param", "prefix=" + r.Prefix}, args...)
}

func TestDatabasePostgresExamples(t *testing.T) {
	t.Run("connecting", func(t *testing.T) {
		pg := database.NewPostgres(t)
		got := runDatabase(t, "database/postgres/connecting/main.fql", pgArgs(pg)...)
		// Populations between 500000 and 5000000: Madrid, Lisbon (descending).
		// The extra open option, the missing $1 and "selec" all fail.
		assertJSON(t, got, `{"loaded":4,"server":{"atLeast18":true,"schema":"public"},"between":["Madrid","Lisbon"],
			"portugal":2,"unicode":{"name":"São Paulo","population":11450000},
			"errors":["unknown option rejected","parameter $1 has no value","syntax error"],"closed":true}`)
		if n := pg.QueryInt(t, "select count(*) from ex_connecting.cities"); n != 4 {
			t.Fatalf("cities = %d", n)
		}
	})

	t.Run("generated-ids", func(t *testing.T) {
		pg := database.NewPostgres(t)
		got := runDatabase(t, "database/postgres/generated-ids/main.fql", pgArgs(pg)...)
		// Identity starts at 1000, the code sequence at 1. Ids >= 1002 are upper-cased.
		assertJSON(t, got, `{"executed":{"rowsAffected":1,"lastInsertId":null},"returned":{"id":1001,"code":"T-0002"},
			"batch":[{"id":1002,"code":"T-0003","title":"New laptop"},{"id":1003,"code":"T-0004","title":"Desk move"}],
			"updated":[{"id":1002,"title":"NEW LAPTOP"},{"id":1003,"title":"DESK MOVE"}],"total":4}`)
		if n := pg.QueryInt(t, "select max(id) from ex_generated_ids.tickets"); n != 1003 {
			t.Fatalf("max id = %d", n)
		}
	})

	t.Run("customer-reporting", func(t *testing.T) {
		pg := database.NewPostgres(t)
		// Since February: Chen KB 2x49.99 + MS 2x19.95 = 139.88 and SUB 9.00;
		// Ada SUB 12x9 = 108.00; Brian MS 19.95. avg(49.99, 19.95) = 34.97.
		got := runDatabase(t, "database/postgres/customer-reporting/main.fql", pgArgs(pg, "--param", "since=2024-02-01")...)
		assertJSON(t, got, `{"since":"2024-02-01","customers":[
			{"name":"Chen","tier":"pro","revenue":148.88,"categories":[
				{"category":"hardware","orders":1,"units":4,"revenue":"139.88","avgPrice":"34.97"},
				{"category":"service","orders":1,"units":1,"revenue":"9.00","avgPrice":"9.00"}]},
			{"name":"Ada","tier":"pro","revenue":108,"categories":[{"category":"service","orders":1,"units":12,"revenue":"108.00","avgPrice":"9.00"}]},
			{"name":"Brian","tier":"free","revenue":19.95,"categories":[{"category":"hardware","orders":1,"units":1,"revenue":"19.95","avgPrice":"19.95"}]}],
			"idle":["Dana"],"revenueType":"String","totalRevenue":276.83}`)
	})

	t.Run("native-types", func(t *testing.T) {
		pg := database.NewPostgres(t)
		got := runDatabase(t, "database/postgres/native-types/main.fql", pgArgs(pg)...)
		// 2026-03-04T05:06:07Z is 1772600767 s after the epoch; midnight that
		// day is 20516 days = 492384 hours.
		assertJSON(t, got, `{
			"bigint":{"value":9223372036854775807,"type":"Int"},
			"numeric":{"value":"12345678901234567890.0123456789","type":"String"},
			"double":{"value":0.1,"type":"Float"},
			"boolean":{"values":[true,false],"type":"Boolean"},
			"bytea":{"text":"Ferret","emptyLength":0,"type":"Binary"},
			"timestamptz":{"type":"DateTime","epochSeconds":1772600767,"sameInstant":true},
			"date":{"type":"DateTime","epochHours":492384},
			"jsonb":{"type":"Binary","decoded":{"tags":["a","b"]}},
			"uuid":{"value":"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11","type":"String"},
			"text":{"values":["Grüße",""],"types":["String","String"]},
			"nulls":[null,null,null,null,null],
			"arithmetic":{"exact":"0.3","approx":0.30000000000000004}}`)
		// The JSON check above cannot see int64 precision: read the stored value.
		if n := pg.QueryInt(t, "select big from ex_native_types.samples where id = 1"); n != 9223372036854775807 {
			t.Fatalf("bigint = %d", n)
		}
	})

	t.Run("transactional-ledger", func(t *testing.T) {
		pg := database.NewPostgres(t)
		transfers := `transfers=[{"id":"t1","from":"savings","to":"rent","cents":95000},
			{"id":"t2","from":"cash","to":"rent","cents":60000},
			{"id":"t3","from":"cash","to":"nowhere","cents":100},
			{"id":"t4","from":"cash","to":"savings","cents":12550},
			{"id":"t5","from":"cash","to":"rent","cents":0}]`
		got := runDatabase(t, "database/postgres/transactional-ledger/main.fql", pgArgs(pg, "--param", transfers)...)
		// cash 50000-12550 = 37450, savings 120000-95000+12550 = 37550, rent 95000.
		assertJSON(t, got, `{"results":[
			{"id":"t1","status":"committed","reason":null},
			{"id":"t2","status":"rolled back","reason":"insufficient funds"},
			{"id":"t3","status":"rolled back","reason":"unknown account"},
			{"id":"t4","status":"committed","reason":null},
			{"id":"t5","status":"rolled back","reason":"invalid amount"}],
			"balances":[{"account":"cash","balance":374.5},{"account":"rent","balance":950},{"account":"savings","balance":375.5}],
			"invariants":{"totalCents":170000,"journalNet":0,"entries":4,"openingBalancesIntact":true}}`)
		// Independent checks: committed transfers only, and no open transaction.
		if n := pg.QueryInt(t, "select count(distinct transfer) from ex_ledger.entries"); n != 2 {
			t.Fatalf("committed transfers = %d", n)
		}
		if n := pg.QueryInt(t, "select count(*) from pg_stat_activity where datname = current_database() and state like 'idle in transaction%'"); n != 0 {
			t.Fatalf("idle transactions = %d", n)
		}
	})

	t.Run("constraint-handling", func(t *testing.T) {
		pg := database.NewPostgres(t)
		got := runDatabase(t, "database/postgres/constraint-handling/main.fql", pgArgs(pg)...)
		// Users 10 and 12 were rolled back with the aborted transaction; user 20
		// and post 1 survived the savepoint.
		assertJSON(t, got, `{"standalone":{"duplicateEmail":"unique violation","missingAuthor":"foreign key violation","skipped":0},
			"aborted":{"first":1,"failed":"unique violation","next":"transaction is aborted","rolledBack":true},
			"recovered":{"failed":"foreign key violation","post":1,"committed":true},
			"users":[{"id":1,"email":"ada@example.com"},{"id":20,"email":"grace@example.com"}],
			"posts":[{"id":1,"author":20,"title":"Notes on the engine"}]}`)
		if n := pg.QueryInt(t, "select count(*) from ex_constraints.users where id in (10, 11, 12)"); n != 0 {
			t.Fatalf("rolled-back users persisted: %d", n)
		}
	})

	t.Run("incremental-sync", func(t *testing.T) {
		pg := database.NewPostgres(t)
		file := "database/postgres/incremental-sync/main.fql"
		v1 := `{"sku":"CB-03","name":"USB-C cable","priceCents":899,"active":true,"version":1},
			{"sku":"KB-01","name":"Mechanical keyboard","priceCents":8999,"active":true,"version":1},
			{"sku":"MS-02","name":"Wireless mouse","priceCents":2995,"active":true,"version":1}`
		assertJSON(t, runDatabase(t, file, pgArgs(pg, "--param", "source=catalog-v1.json")...),
			`{"source":"catalog-v1.json","summary":{"inserted":3,"updated":0,"unchanged":0},
			"changes":[{"sku":"CB-03","version":1},{"sku":"KB-01","version":1},{"sku":"MS-02","version":1}],
			"missingFromSource":[],"table":[`+v1+`]}`)
		// Repeating the same source writes nothing.
		assertJSON(t, runDatabase(t, file, pgArgs(pg, "--param", "source=catalog-v1.json")...),
			`{"source":"catalog-v1.json","summary":{"inserted":0,"updated":0,"unchanged":3},"changes":[],"missingFromSource":[],"table":[`+v1+`]}`)
		// v2: KB-01 price, CB-03 name and active change; HD-04 is new.
		v2 := `{"sku":"CB-03","name":"USB-C cable (2 m)","priceCents":899,"active":false,"version":2},
			{"sku":"HD-04","name":"Headset","priceCents":4950,"active":true,"version":1},
			{"sku":"KB-01","name":"Mechanical keyboard","priceCents":7999,"active":true,"version":2},
			{"sku":"MS-02","name":"Wireless mouse","priceCents":2995,"active":true,"version":1}`
		assertJSON(t, runDatabase(t, file, pgArgs(pg, "--param", "source=catalog-v2.json")...),
			`{"source":"catalog-v2.json","summary":{"inserted":1,"updated":2,"unchanged":1},
			"changes":[{"sku":"CB-03","version":2},{"sku":"HD-04","version":1},{"sku":"KB-01","version":2}],
			"missingFromSource":[],"table":[`+v2+`]}`)
		assertJSON(t, runDatabase(t, file, pgArgs(pg, "--param", "source=catalog-v2.json")...),
			`{"source":"catalog-v2.json","summary":{"inserted":0,"updated":0,"unchanged":4},"changes":[],"missingFromSource":[],"table":[`+v2+`]}`)
		if n := pg.QueryInt(t, "select count(*) from ex_sync.products"); n != 4 {
			t.Fatalf("products = %d, want no duplicates", n)
		}
	})
}

func TestDatabaseRedisExamples(t *testing.T) {
	t.Run("key-value", func(t *testing.T) {
		r := database.NewRedis(t)
		guard := r.Key("guard")
		if err := r.Client.Set(t.Context(), guard, "keep", 0).Err(); err != nil {
			t.Fatal(err)
		}
		// The note looks like a second command. It must stay one value.
		note := "line one\r\nDEL " + guard + "\r\n\"quoted\" $prefix 'x' 🦀"
		got := runDatabase(t, "database/redis/key-value/main.fql", redisArgs(r, "--param", "note="+note)...)
		assertJSON(t, got, `{"written":["OK","OK","OK"],"read":{"greeting":"Olá, \"world\" — it's $5 & 💡",
			"note":`+jsonString(t, note)+`,"quoted":"costs $5 today","missing":null,"rejectedWrite":"redis dialect is read-only"},
			"sameText":true,"counts":[1,2,3],"byFive":8,"wrongType":"value is not an integer","deleted":1,"afterDelete":0}`)
		if v, err := r.Client.Get(t.Context(), r.Key("note")).Result(); err != nil || v != note {
			t.Fatalf("note = %q, %v", v, err)
		}
		if v, err := r.Client.Get(t.Context(), guard).Result(); err != nil || v != "keep" {
			t.Fatalf("guard = %q, %v: a bound value ran as a command", v, err)
		}
		if v, _ := r.Client.Get(t.Context(), r.Prefix+":quoted key").Result(); v != "costs $5 today" {
			t.Fatalf("quoted key = %q", v)
		}
		// The example resets its own keys, so a second run matches.
		assertJSON(t, runDatabase(t, "database/redis/key-value/main.fql", redisArgs(r, "--param", "note="+note)...), got)
	})

	t.Run("profiles", func(t *testing.T) {
		r := database.NewRedis(t)
		want := `{"saved":[4,4,4],"bumped":8,"profiles":[
			{"id":1,"found":true,"type":"Object","name":"Ada Lovelace","plan":"pro","logins":42},
			{"id":2,"found":true,"type":"Object","name":"Grace Hopper","plan":"free","logins":8},
			{"id":3,"found":true,"type":"Object","name":"Ana María","plan":"pro","logins":19},
			{"id":4,"found":false,"type":"Object","name":null,"plan":null,"logins":null}],
			"fields":["Ana María","pro",null],"pro":["Ada Lovelace","Ana María"]}`
		assertJSON(t, runDatabase(t, "database/redis/profiles/main.fql", redisArgs(r)...), want)
		if v, _ := r.Client.HGet(t.Context(), r.Key("user:3"), "city").Result(); v != "São Paulo" {
			t.Fatalf("city = %q", v)
		}
		assertJSON(t, runDatabase(t, "database/redis/profiles/main.fql", redisArgs(r)...), want)
	})

	t.Run("batch-retrieval", func(t *testing.T) {
		r := database.NewRedis(t)
		got := runDatabase(t, "database/redis/batch-retrieval/main.fql", redisArgs(r, "--param", `ids=["a","z","c"]`)...)
		// 9.99 + 3.25 = 13.24.
		assertJSON(t, got, `{"stored":"OK","found":[{"sku":"a","price":9.99},{"sku":"c","price":3.25}],"missing":["z"],"total":13.24,
			"empty":"mget needs at least one key"}`)
		if n, _ := r.Client.Exists(t.Context(), r.Key("price:a"), r.Key("price:b"), r.Key("price:c")).Result(); n != 3 {
			t.Fatalf("stored keys = %d", n)
		}
	})

	t.Run("leaderboard", func(t *testing.T) {
		r := database.NewRedis(t)
		got := runDatabase(t, "database/redis/leaderboard/main.fql", redisArgs(r)...)
		// ada 135, margaret 140, yukihiro 130, grace 95, linus 95. Ties order
		// by member, so in reverse order linus (rank 4) comes before grace.
		assertJSON(t, got, `{"scored":[120,95,95,60,135,140,130],"leaders":[
			{"rank":1,"name":"Margaret","country":"US","score":140},
			{"rank":2,"name":"Ada","country":"GB","score":135},
			{"rank":3,"name":"Yukihiro","country":"JP","score":130}],
			"linusRank":4,"unranked":null,"atLeast100":3,
			"byCountry":[{"country":"US","total":235},{"country":"GB","total":135},{"country":"JP","total":130},{"country":"FI","total":95}]}`)
	})

	t.Run("session-expiration", func(t *testing.T) {
		r := database.NewRedis(t)
		started := time.Now()
		got := runDatabase(t, "database/redis/session-expiration/main.fql", redisArgs(r)...)
		assertJSON(t, got, `{"created":"OK","duplicate":null,"owner":"ada","ttlWithinBounds":true,"shortened":1,
			"extendedMissing":0,"waited":null,"afterExpiry":null,"ttlAfterExpiry":-2}`)
		// blpop waited its 1.5 s server-side timeout; the run stays bounded.
		if elapsed := time.Since(started); elapsed < 1500*time.Millisecond || elapsed > 20*time.Second {
			t.Fatalf("elapsed = %s", elapsed)
		}
		if n, _ := r.Client.Exists(t.Context(), r.Key("session:abc123")).Result(); n != 0 {
			t.Fatal("session outlived its TTL")
		}
	})

	t.Run("event-history", func(t *testing.T) {
		r := database.NewRedis(t)
		got := runDatabase(t, "database/redis/event-history/main.fql", redisArgs(r)...)
		assertJSON(t, got, `{"appended":["1700000000000-0","1700000005000-0","1700000007000-0","1700000009000-0","1700000012000-0"],
			"outOfOrder":"id must increase","length":5,"pages":[3,2],
			"byUser":[{"user":"ada","kinds":["login","purchase","logout"]},{"user":"grace","kinds":["login","purchase"]}],
			"purchases":[{"user":"ada","detail":"order 42"},{"user":"grace","detail":"order 43 — €19.99"}],
			"emptyDetail":["1700000009000-0"]}`)
		if n, _ := r.Client.XLen(t.Context(), r.Key("events")).Result(); n != 5 {
			t.Fatalf("stream length = %d", n)
		}
	})
}

// Network databases are capabilities: without the flag the namespace is
// absent, and connection errors do not reveal the password.
func TestDatabaseCapabilitiesAndCredentials(t *testing.T) {
	pg := database.NewPostgres(t)
	r := database.NewRedis(t)

	for _, tc := range []struct {
		file string
		args []string
		want string
	}{
		{"database/postgres/connecting/main.fql", []string{"--param", "postgres=" + pg.URL}, "db::postgres::open"},
		{"database/redis/key-value/main.fql", []string{"--param", "redis=" + r.URL, "--param", "prefix=" + r.Prefix, "--param", "note=x"}, "db::redis::open"},
	} {
		var stdout, stderr bytes.Buffer
		err := Execute(t.Context(), append([]string{"run", filepath.Join("../../examples", tc.file)}, tc.args...), &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "not registered") {
			t.Fatalf("%s without its flag: %v", tc.file, err)
		}
	}

	const secret = "wrong-secret-7f3a"
	bad := strings.Replace(pg.URL, "fixture-only-password", secret, 1)
	if bad == pg.URL {
		t.Fatal("fixture URL does not carry the expected password")
	}
	var stderr bytes.Buffer
	err := Execute(t.Context(), []string{"run", "../../examples/database/postgres/connecting/main.fql",
		"--enable-postgres", "--param", "postgres=" + bad}, io.Discard, &stderr)
	if err == nil || !strings.Contains(err.Error(), "DB::POSTGRES OPEN failed") {
		t.Fatalf("bad password: %v", err)
	}
	for _, output := range []string{err.Error(), stderr.String()} {
		if strings.Contains(output, secret) || strings.Contains(output, "fixture-only-password") {
			t.Fatalf("diagnostics contain the password: %q", output)
		}
	}
}

func jsonString(t *testing.T, s string) string {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

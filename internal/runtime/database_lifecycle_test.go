//go:build database

package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MontFerret/api"
	"github.com/MontFerret/examples/internal/fixture/database"
	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/wire/client"
)

// Lifecycle evidence for network databases comes from the servers:
// pg_stat_activity backends tagged with application_name, transaction state,
// table locks and persisted rows for PostgreSQL; CLIENT LIST entries tagged
// with client_name and key values for Redis.

func databaseEngine(t *testing.T, options ...ferret.Option) *ferret.Engine {
	t.Helper()
	return openHost(t, t.TempDir(), Config{Postgres: true, Redis: true}, options...).Engine
}

func TestDatabasePostgresCleanup(t *testing.T) {
	engine := databaseEngine(t)
	cases := []struct {
		name    string
		query   string
		timeout time.Duration
		fails   bool
		rows    int64
	}{
		{"explicit commit and close", `
let db = db::postgres::open({ uri: @uri })
let tx = db::postgres::begin(db)
let r = query one "insert into items (name) values ('kept')" in tx using sql_exec
let c = db::postgres::commit(tx)
return [db::postgres::close(db), db::postgres::close(db)]`, 0, false, 1},
		{"successful run without commit or close", `
let db = db::postgres::open({ uri: @uri })
let tx = db::postgres::begin(db)
let l = query one "lock table items in access exclusive mode" in tx using sql_exec
return query one "insert into items (name) values ('lost')" in tx using sql_exec`, 0, false, 0},
		{"failed run", `
let db = db::postgres::open({ uri: @uri })
let tx = db::postgres::begin(db)
let r = query one "insert into items (name) values ('lost')" in tx using sql_exec
return query one "select missing from items" in tx using sql`, 0, true, 0},
		{"cancelled run", `
let db = db::postgres::open({ uri: @uri })
let tx = db::postgres::begin(db)
let r = query one "insert into items (name) values ('lost')" in tx using sql_exec
return query one "select pg_sleep(30)" in tx using sql`, 500 * time.Millisecond, true, 0},
		{"handle returned from a function", `
func connect() => db::postgres::open({ uri: @uri })
let db = connect()
let tx = db::postgres::begin(db)
let r = query one "insert into items (name) values ('lost')" in tx using sql_exec
return query one "select 1 as x" in db using sql`, 0, false, 0},
		{"finished transaction reuse", `
let db = db::postgres::open({ uri: @uri })
let tx = db::postgres::begin(db)
let c = db::postgres::rollback(tx)
return query one "select 1 as x" in tx using sql`, 0, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pg := database.NewPostgres(t)
			if _, err := pg.DB.ExecContext(t.Context(), "create table items (id serial primary key, name text not null)"); err != nil {
				t.Fatal(err)
			}
			app := "fe-" + strings.ReplaceAll(tc.name, " ", "-")
			if len(app) > 60 {
				app = app[:60]
			}
			ctx := t.Context()
			if tc.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tc.timeout)
				defer cancel()
			}
			started := time.Now()
			_, err := runSource(t, ctx, engine, tc.query, map[string]any{"uri": pg.WithApplicationName(app)})
			if (err != nil) != tc.fails {
				t.Fatalf("run error = %v", err)
			}
			if tc.timeout > 0 && (!errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 10*time.Second) {
				t.Fatalf("cancellation: %v after %s", err, time.Since(started))
			}
			// Every backend the run opened is gone, so no transaction,
			// sleeping query or lock can remain.
			pg.WaitConnections(t, app, 0)
			if got := pg.QueryInt(t, "select count(*) from items"); got != tc.rows {
				t.Fatalf("rows = %d, want %d", got, tc.rows)
			}
			lockCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			tx, err := pg.DB.BeginTx(lockCtx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.ExecContext(lockCtx, "lock table items in access exclusive mode nowait"); err != nil {
				t.Fatalf("table lock still held: %v", err)
			}
		})
	}
}

func TestDatabasePostgresRepeatedRunsAndNestedQueries(t *testing.T) {
	engine := databaseEngine(t)
	pg := database.NewPostgres(t)
	if _, err := pg.DB.ExecContext(t.Context(), "create table items (id int primary key)"); err != nil {
		t.Fatal(err)
	}
	app := "fe-repeated"
	// The outer result is materialized before the inner queries run on the
	// same handle, so nesting needs no second cursor.
	query := `
let db = db::postgres::open({ uri: @uri })
let ins = query one "insert into items values ($1)" in db using sql_exec with { params: [@n] }
return (
  for row in (query "select id from items order by id" in db using sql)
    return (query one "select count(*)::int as c from items where id <= $1" in db using sql with { params: [row.id] }).c
)`
	for n := 1; n <= 20; n++ {
		data, err := runSource(t, t.Context(), engine, query, map[string]any{"uri": pg.WithApplicationName(app), "n": n})
		if err != nil {
			t.Fatalf("run %d: %v", n, err)
		}
		want := make([]string, n)
		for i := range want {
			want[i] = fmt.Sprint(i + 1)
		}
		if string(data) != "["+strings.Join(want, ",")+"]" {
			t.Fatalf("run %d = %s", n, data)
		}
		pg.WaitConnections(t, app, 0)
	}
}

func TestDatabaseRedisCleanup(t *testing.T) {
	engine := databaseEngine(t)
	cases := []struct {
		name    string
		query   string
		timeout time.Duration
		fails   bool
	}{
		{"explicit close", `let r = db::redis::open({ url: @url })
let s = query one "set $k 1" in r using redis_exec with { k: @prefix + ":a" }
return [db::redis::close(r), db::redis::close(r)]`, 0, false},
		{"successful run without close", `let r = db::redis::open({ url: @url })
return query one "set $k 1" in r using redis_exec with { k: @prefix + ":a" }`, 0, false},
		{"failed run", `let r = db::redis::open({ url: @url })
return query one "incr $k" in r using redis_exec with { k: @prefix + ":text" }`, 0, true},
		{"cancelled blocking command", `let r = db::redis::open({ url: @url })
return query one "blpop $k 0" in r using redis_exec with { k: @prefix + ":empty" }`, 500 * time.Millisecond, true},
		{"handle returned from a function", `func connect() => db::redis::open({ url: @url })
let r = connect()
return query one "get $k" in r using redis with { k: @prefix + ":a" }`, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := database.NewRedis(t)
			if err := r.Client.Set(t.Context(), r.Key("text"), "not a number", 0).Err(); err != nil {
				t.Fatal(err)
			}
			name := "fe-" + strings.ReplaceAll(tc.name, " ", "-")
			ctx := t.Context()
			if tc.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tc.timeout)
				defer cancel()
			}
			started := time.Now()
			_, err := runSource(t, ctx, engine, tc.query, map[string]any{"url": r.WithClientName(name), "prefix": r.Prefix})
			if (err != nil) != tc.fails {
				t.Fatalf("run error = %v", err)
			}
			if tc.timeout > 0 && time.Since(started) > 10*time.Second {
				t.Fatalf("cancellation took %s", time.Since(started))
			}
			r.WaitClients(t, name, 0)
		})
	}
}

// Side effects run once per evaluation at every optimization level: a
// bound value is reused, an unused let still runs, and an untaken branch
// does not.
func TestDatabaseEvaluationCount(t *testing.T) {
	levels := map[string]ferret.OptimizationLevel{
		"none": ferret.OptimizationNone, "basic": ferret.OptimizationBasic, "full": ferret.OptimizationFull,
	}
	query := `let r = db::redis::open({ url: @url })
let used = query one "incr $k" in r using redis_exec with { k: @prefix + ":used" }
let unused = query one "incr $k" in r using redis_exec with { k: @prefix + ":unused" }
let branch = @flag ? (query one "incr $k" in r using redis_exec with { k: @prefix + ":branch" }) : 0
let looped = (for i in 1..3 return query one "incr $k" in r using redis_exec with { k: @prefix + ":loop" })
return [used, used, branch, looped]`
	for name, level := range levels {
		t.Run(name, func(t *testing.T) {
			engine := databaseEngine(t, ferret.WithOptimizationLevel(level))
			r := database.NewRedis(t)
			data, err := runSource(t, t.Context(), engine, query, map[string]any{"url": r.URL, "prefix": r.Prefix, "flag": false})
			if err != nil || string(data) != "[1,1,0,[1,2,3]]" {
				t.Fatalf("result = %s, %v", data, err)
			}
			for key, want := range map[string]string{"used": "1", "unused": "1", "loop": "3"} {
				if got, _ := r.Client.Get(t.Context(), r.Key(key)).Result(); got != want {
					t.Errorf("%s executed %q times, want %s", key, got, want)
				}
			}
			if n, _ := r.Client.Exists(t.Context(), r.Key("branch")).Result(); n != 0 {
				t.Error("the untaken branch ran its command")
			}
		})
	}
}

// Records how an operation-local Redis timeout interacts with on error.
// ferret#1167: any DeadlineExceeded is treated as cancellation of the whole
// session, so the timeout cannot be recovered locally.
func TestDatabaseRedisOperationTimeout(t *testing.T) {
	engine := databaseEngine(t)
	r := database.NewRedis(t)
	started := time.Now()
	data, err := runSource(t, t.Context(), engine, `let r = db::redis::open({ url: @url })
let waited = query one "blpop $k 0" in r using redis_exec with { k: @prefix + ":empty" } options { timeout: "300ms" } on error return "timed out"
return { waited, after: query one "ping" in r using redis }`, map[string]any{"url": r.URL, "prefix": r.Prefix})
	if time.Since(started) > 10*time.Second {
		t.Fatalf("timeout was not bounded: %s", time.Since(started))
	}
	if err == nil {
		// If Core starts honouring on error here, update the README and close the note.
		t.Fatalf("operation timeout was recovered: %s; ferret#1167 may be fixed", data)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout error = %v", err)
	}
}

// Local and Wire sessions share one engine and its database capabilities.
// Both run at once; afterwards no connection remains.
func TestDatabaseConcurrentLocalAndWire(t *testing.T) {
	engine := databaseEngine(t)
	pg := database.NewPostgres(t)
	r := database.NewRedis(t)
	if _, err := pg.DB.ExecContext(t.Context(), "create table hits (source text not null)"); err != nil {
		t.Fatal(err)
	}
	query := `let db = db::postgres::open({ uri: @uri })
let redis = db::redis::open({ url: @url })
let tx = db::postgres::begin(db)
let ins = query one "insert into hits values ($1)" in tx using sql_exec with { params: [@source] }
let c = db::postgres::commit(tx)
let n = query one "incr $k" in redis using redis_exec with { k: @prefix + ":hits" }
return { source: @source, rows: (query one "select count(*)::int as n from hits where source = $1" in db using sql with { params: [@source] }).n }`
	dir := t.TempDir()
	path := writeQuery(t, dir, query)
	params := func(source string) map[string]any {
		return map[string]any{
			"uri": pg.WithApplicationName("fe-" + source), "url": r.WithClientName("fe-" + source),
			"prefix": r.Prefix, "source": source,
		}
	}

	var wg sync.WaitGroup
	localErr := make(chan error, 1)
	address, _, wait := startWire(t, engine, func(ctx context.Context) error {
		for range 5 {
			data, err := RunFile(ctx, engine, path, params("local"))
			if err != nil {
				return err
			}
			if !strings.Contains(string(data), `"source":"local"`) {
				return fmt.Errorf("local = %s", data)
			}
		}
		wg.Wait()
		return nil
	}, nil)

	wg.Add(1)
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		remote, err := client.New(ctx, address, client.WithInsecure())
		if err != nil {
			localErr <- err
			return
		}
		defer remote.Close()
		for range 5 {
			output, err := remote.Run(ctx, api.NewSource(path, query), api.WithFSRoot(dir), api.WithParams(params("wire")))
			if err != nil {
				localErr <- err
				return
			}
			content, err := output.Collect(ctx)
			_ = output.Close()
			if err != nil || !strings.Contains(string(content.Data), `"source":"wire"`) {
				localErr <- fmt.Errorf("remote = %v, %v", content, err)
				return
			}
		}
		localErr <- nil
	}()
	if err := <-localErr; err != nil {
		t.Fatal(err)
	}
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"local", "wire"} {
		pg.WaitConnections(t, "fe-"+source, 0)
		r.WaitClients(t, "fe-"+source, 0)
		if n := pg.QueryInt(t, "select count(*) from hits where source = $1", source); n != 5 {
			t.Fatalf("%s rows = %d", source, n)
		}
	}
	if got, _ := r.Client.Get(t.Context(), r.Key("hits")).Result(); got != "10" {
		t.Fatalf("redis hits = %q", got)
	}
}

// Recorded upstream defect ferret#1171: handles stored in an array or object
// literal are never closed, at any optimization level. The test expects the
// leak so that it fails, and gets updated, once Core fixes it. It closes the
// leaked server connections itself.
func TestDatabaseCollectionHandleLeakIsRecorded(t *testing.T) {
	levels := map[string]ferret.OptimizationLevel{
		"none": ferret.OptimizationNone, "basic": ferret.OptimizationBasic, "full": ferret.OptimizationFull,
	}
	pg := database.NewPostgres(t)
	r := database.NewRedis(t)
	for name, level := range levels {
		t.Run(name, func(t *testing.T) {
			engine := databaseEngine(t, ferret.WithOptimizationLevel(level))
			app := "fe-leak-" + name
			_, err := runSource(t, t.Context(), engine, `
func pg() => db::postgres::open({ uri: @uri })
func kv() => db::redis::open({ url: @url })
let held = { db: pg(), list: [pg(), pg()], cache: [kv(), kv(), kv()] }
let a = query one "select 1 as x" in held.db using sql
let b = query one "get $k" in held.cache[0] using redis with { k: @prefix + ":a" }
return 1`, map[string]any{"uri": pg.WithApplicationName(app), "url": r.WithClientName(app), "prefix": r.Prefix})
			if err != nil {
				t.Fatal(err)
			}
			// Observe for a bounded window: a fixed Core closes the handles
			// and the counts drop; the defect keeps them at three.
			pgLeaked, redisLeaked := pg.Connections(t, app), r.Clients(t, app)
			for deadline := time.Now().Add(2 * time.Second); pgLeaked == 3 && redisLeaked == 3 && time.Now().Before(deadline); {
				time.Sleep(100 * time.Millisecond)
				pgLeaked, redisLeaked = pg.Connections(t, app), r.Clients(t, app)
			}
			if _, err := pg.DB.ExecContext(t.Context(), "select pg_terminate_backend(pid) from pg_stat_activity where application_name = $1", app); err != nil {
				t.Fatal(err)
			}
			killClients(t, r, app)
			if pgLeaked != 3 || redisLeaked != 3 {
				t.Fatalf("leaked postgres = %d, redis = %d; ferret#1171 behaviour changed", pgLeaked, redisLeaked)
			}
		})
	}
}

func killClients(t *testing.T, r *database.Redis, name string) {
	t.Helper()
	list, err := r.Client.ClientList(t.Context()).Result()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(list, "\n") {
		if !strings.Contains(line, " name="+name+" ") {
			continue
		}
		for _, field := range strings.Fields(line) {
			if id, ok := strings.CutPrefix(field, "id="); ok {
				if err := r.Client.Do(t.Context(), "client", "kill", "id", id).Err(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

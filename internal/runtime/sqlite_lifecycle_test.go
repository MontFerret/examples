package runtime

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/MontFerret/contrib/modules/db/sqlite/core"
	"github.com/MontFerret/ferret/v2"
)

// SQLite lifecycle evidence. Each test names a shared-memory database and
// holds its own connection to it, so the database outlives the FQL run. A
// transaction or connection that the run failed to release would keep its
// table lock, and the host's write would block until its deadline.

type sharedSQLite struct {
	uri string
	db  *sql.DB
}

func newSharedSQLite(t *testing.T) *sharedSQLite {
	t.Helper()
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	uri := "file:lifecycle-" + hex.EncodeToString(suffix) + "?mode=memory&cache=shared"
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// One pinned connection keeps the database alive between runs.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(t.Context(), "create table items (id integer primary key, name text not null)"); err != nil {
		t.Fatal(err)
	}
	return &sharedSQLite{uri: uri, db: db}
}

// count reads the committed rows.
func (s *sharedSQLite) count(t *testing.T) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var n int
	if err := s.db.QueryRowContext(ctx, "select count(*) from items").Scan(&n); err != nil {
		t.Fatalf("count rows: %v (a leaked transaction still holds the table)", err)
	}
	return n
}

// writable proves that no lock remains by writing and undoing a row.
func (s *sharedSQLite) writable(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "insert into items (name) values ('host probe')"); err != nil {
		t.Fatalf("host write: %v (a lock was not released)", err)
	}
}

func runSource(t *testing.T, ctx context.Context, engine *ferret.Engine, text string, params map[string]any) ([]byte, error) {
	t.Helper()
	return RunFile(ctx, engine, writeQuery(t, t.TempDir(), text), params)
}

func TestSQLiteHostPolicy(t *testing.T) {
	engine := openEngine(t, t.TempDir())
	for _, open := range []string{`{ path: "data.db" }`, `{ uri: "file:data.db" }`, `{ uri: "file:data.db?mode=rwc" }`, `{ path: ":memory:" }`} {
		_, err := runSource(t, t.Context(), engine, "return db::sqlite::open("+open+")", nil)
		if err == nil || !strings.Contains(err.Error(), "file-backed SQLite databases are disabled") {
			t.Errorf("open %s: %v", open, err)
		}
	}
	// Network-backed modules are absent unless the host enables them.
	for _, fn := range []string{"db::postgres::open", "db::redis::open"} {
		_, err := runSource(t, t.Context(), engine, "return "+fn+`({ uri: "x" })`, nil)
		if err == nil || !strings.Contains(err.Error(), "not registered") {
			t.Errorf("%s: %v", fn, err)
		}
	}
	enabled := openHost(t, t.TempDir(), Config{Postgres: true, Redis: true}).Engine
	for _, fn := range []string{`db::postgres::open({ poolSize: 1 })`, `db::redis::open({ url: "unix:///tmp/redis.sock" })`} {
		_, err := runSource(t, t.Context(), enabled, "return "+fn, nil)
		if err == nil || strings.Contains(err.Error(), "not registered") {
			t.Errorf("%s with the module enabled: %v", fn, err)
		}
	}
}

func TestSQLiteCleanupReleasesTransactions(t *testing.T) {
	engine := openEngine(t, t.TempDir())
	cases := []struct {
		name    string
		query   string
		timeout time.Duration
		fails   bool
	}{
		{"explicit commit", `
let db = db::sqlite::open({ uri: @uri })
let tx = db::sqlite::begin(db)
let r = query one "insert into items (name) values ('kept')" in tx using sql_exec
let c = db::sqlite::commit(tx)
return db::sqlite::close(db)`, 0, false},
		{"successful run without commit or close", `
let db = db::sqlite::open({ uri: @uri })
let tx = db::sqlite::begin(db)
return query one "insert into items (name) values ('lost')" in tx using sql_exec`, 0, false},
		{"failed run", `
let db = db::sqlite::open({ uri: @uri })
let tx = db::sqlite::begin(db)
let r = query one "insert into items (name) values ('lost')" in tx using sql_exec
return query one "select missing from items" in tx using sql`, 0, true},
		{"cancelled run", `
let db = db::sqlite::open({ uri: @uri })
let tx = db::sqlite::begin(db)
let r = query one "insert into items (name) values ('lost')" in tx using sql_exec
return query one "with recursive n(x) as (select 1 union all select x + 1 from n) select count(*) from n" in tx using sql`, 300 * time.Millisecond, true},
		// The transaction is bound to its own let and is rolled back. The
		// connections held in the collection leak (ferret#1171), which
		// SQLite cannot show; see TestDatabaseCollectionHandleLeakIsRecorded.
		{"transaction on a handle held in a collection", `
func connect() => db::sqlite::open({ uri: @uri })
let held = { db: connect(), list: [connect(), connect()] }
let tx = db::sqlite::begin(held.list[1])
let r = query one "insert into items (name) values ('lost')" in tx using sql_exec
return [query one "select 1 as x" in held.db using sql, query one "select 2 as x" in held.list[0] using sql]`, 0, false},
		{"close with an open transaction", `
let db = db::sqlite::open({ uri: @uri })
let tx = db::sqlite::begin(db)
let r = query one "insert into items (name) values ('lost')" in tx using sql_exec
return [db::sqlite::close(db), db::sqlite::close(db), (query one "select 1 as x" in tx using sql) on error return "parent closed"]`, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shared := newSharedSQLite(t)
			ctx := t.Context()
			if tc.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tc.timeout)
				defer cancel()
			}
			started := time.Now()
			_, err := runSource(t, ctx, engine, tc.query, map[string]any{"uri": shared.uri})
			if (err != nil) != tc.fails {
				t.Fatalf("run error = %v", err)
			}
			if tc.timeout > 0 && (!errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 5*time.Second) {
				t.Fatalf("cancellation: %v after %s", err, time.Since(started))
			}
			want := 0
			if tc.name == "explicit commit" {
				want = 1
			}
			if got := shared.count(t); got != want {
				t.Fatalf("rows = %d, want %d", got, want)
			}
			shared.writable(t)
		})
	}
}

// The same engine runs many sessions; each releases what it opened.
func TestSQLiteRepeatedRunsOnOneEngine(t *testing.T) {
	engine := openEngine(t, t.TempDir())
	shared := newSharedSQLite(t)
	query := `
let db = db::sqlite::open({ uri: @uri })
let inserted = query one "insert into items (name) values (?)" in db using sql_exec with { params: [@name] }
let tx = db::sqlite::begin(db)
let pending = query one "insert into items (name) values ('rolled back')" in tx using sql_exec
return inserted.rowsAffected`
	for i := range 25 {
		data, err := runSource(t, t.Context(), engine, query, map[string]any{"uri": shared.uri, "name": "run"})
		if err != nil || string(data) != "1" {
			t.Fatalf("run %d = %s, %v", i, data, err)
		}
		shared.writable(t)
	}
	if got := shared.count(t); got != 25 {
		t.Fatalf("rows = %d, want 25", got)
	}
}

// A connection the host creates and passes in is borrowed: the run may use
// it, and the host still owns and closes it.
func TestSQLiteBorrowedConnectionStaysOpen(t *testing.T) {
	engine := openEngine(t, t.TempDir())
	memory := true
	conn, err := core.OpenWithPolicy(t.Context(), core.OpenOptions{Memory: &memory}, core.MemoryOnlyOpenPolicy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	steps := []struct{ query, want string }{
		{`return (query one "create table notes (body text)" in @db using sql_exec).rowsAffected`, "0"},
		{`return (query one "insert into notes values ('host owned')" in @db using sql_exec).rowsAffected`, "1"},
		{`return (query one "select body from notes" in @db using sql).body`, `"host owned"`},
	}
	for _, step := range steps {
		data, err := runSource(t, t.Context(), engine, step.query, map[string]any{"db": conn})
		if err != nil || string(data) != step.want {
			t.Fatalf("%s = %s, %v (the run closed a borrowed connection?)", step.query, data, err)
		}
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	// Closing twice is a no-op, and a closed connection reports it.
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := runSource(t, t.Context(), engine, `return query one "select 1 as x" in @db using sql`, map[string]any{"db": conn}); err == nil {
		t.Fatal("a closed connection still ran a query")
	}
}

// Recorded upstream behavior: memory: true opens one private database per
// pooled connection, so the parent handle cannot see its own tables while a
// transaction holds the first connection. See the README Known issues.
func TestSQLiteMemoryPoolDefectIsRecorded(t *testing.T) {
	engine := openEngine(t, t.TempDir())
	_, err := runSource(t, t.Context(), engine, `
let db = db::sqlite::open({ memory: true })
let t = query one "create table t (x int)" in db using sql_exec
let tx = db::sqlite::begin(db)
return query count "select x from t" in db using sql`, nil)
	if err == nil || !strings.Contains(err.Error(), "no such table: t") {
		t.Fatalf("memory pool behavior changed: %v", err)
	}

	_, err = runSource(t, t.Context(), engine, `
let db = db::sqlite::open({ memory: true })
let t = query one "create table t (d datetime)" in db using sql_exec
let i = query one "insert into t values ('2026-01-02 03:04:05')" in db using sql_exec
return query "select d from t" in db using sql`, nil)
	if err == nil || !strings.Contains(err.Error(), "unsupported SQLite value type time.Time") {
		t.Fatalf("date column behavior changed: %v", err)
	}
}

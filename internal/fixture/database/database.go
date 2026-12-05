// Package database provides disposable PostgreSQL databases and Redis key
// namespaces for tests. It never creates the services: they come from
// scripts/verify-database.sh (or another isolated instance) through
// FERRET_EXAMPLES_POSTGRES_URL and FERRET_EXAMPLES_REDIS_URL. A missing or
// unreachable service fails the test; nothing is skipped.
package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	// Registers the "pgx" database/sql driver.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

const (
	// PostgresEnv names an administrative connection URL. The tests create
	// and drop their own databases through it.
	PostgresEnv = "FERRET_EXAMPLES_POSTGRES_URL"
	// RedisEnv names the Redis server. Tests use their own key prefixes.
	RedisEnv = "FERRET_EXAMPLES_REDIS_URL"

	readyTimeout = 60 * time.Second
	readyPoll    = 250 * time.Millisecond
)

// testName matches the only database names this package ever drops.
var testName = regexp.MustCompile(`^fe_test_[0-9a-f]{16}$`)

// Postgres is a database created for one test and dropped after it.
type Postgres struct {
	// Name is the database name, fe_test_<random>.
	Name string
	// URL connects to the test database. It carries the fixture
	// credentials, so tests never print it.
	URL string
	// DB is an independent connection pool for checking state.
	DB *sql.DB
}

// NewPostgres creates a fresh database on the fixture server.
func NewPostgres(t testing.TB) *Postgres {
	t.Helper()
	admin := requireEnv(t, PostgresEnv)
	adminDB, err := sql.Open("pgx", admin)
	if err != nil {
		t.Fatalf("open %s: %v", PostgresEnv, redactErr(err, admin))
	}
	t.Cleanup(func() { _ = adminDB.Close() })
	waitReady(t, "PostgreSQL", func(ctx context.Context) error {
		return adminDB.QueryRowContext(ctx, "select 1").Scan(new(int))
	})

	name := "fe_test_" + randomHex(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Identifiers cannot be bound as parameters; the name is generated here
	// and validated by testName.
	if _, err := adminDB.ExecContext(ctx, "create database "+name); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}

	address, err := withDatabase(admin, name)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", address)
	if err != nil {
		t.Fatalf("open %s: %v", name, redactErr(err, address))
	}
	pg := &Postgres{Name: name, URL: address, DB: db}
	t.Cleanup(func() {
		_ = db.Close()
		if err := dropDatabase(adminDB, name); err != nil {
			t.Errorf("drop %s: %v", name, err)
		}
	})

	return pg
}

// WithApplicationName returns the test database URL tagged with an
// application_name, so pg_stat_activity can count its connections.
func (p *Postgres) WithApplicationName(name string) string {
	parsed, err := url.Parse(p.URL)
	if err != nil {
		panic(err)
	}
	query := parsed.Query()
	query.Set("application_name", name)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// Connections counts the server backends that use the application name.
func (p *Postgres) Connections(t testing.TB, application string) int {
	t.Helper()
	var count int
	err := p.DB.QueryRowContext(t.Context(),
		"select count(*) from pg_stat_activity where datname = $1 and application_name = $2", p.Name, application).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// WaitConnections polls until the application's backend count is want.
// Backends exit asynchronously after a client disconnects.
func (p *Postgres) WaitConnections(t testing.TB, application string, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := p.Connections(t, application)
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s connections = %d, want %d", application, got, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// QueryInt reads one integer from the test database.
func (p *Postgres) QueryInt(t testing.TB, query string, args ...any) int64 {
	t.Helper()
	var value int64
	if err := p.DB.QueryRowContext(t.Context(), query, args...).Scan(&value); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return value
}

func dropDatabase(admin *sql.DB, name string) error {
	if !testName.MatchString(name) {
		return fmt.Errorf("refusing to drop %q: not a test database", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// with (force) ends sessions a failed test may have leaked.
	_, err := admin.ExecContext(ctx, "drop database if exists "+name+" with (force)")
	return err
}

func withDatabase(admin, name string) (string, error) {
	parsed, err := url.Parse(admin)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", fmt.Errorf("%s must be a postgres:// URL", PostgresEnv)
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

// Redis is a key namespace on the fixture server for one test.
type Redis struct {
	// URL connects to the server; it may carry credentials.
	URL string
	// Prefix starts every key the test may write: fe-test-<random>.
	Prefix string
	// Client is independent of the module under test.
	Client *redis.Client
}

// NewRedis reserves a unique key prefix and deletes its keys afterwards.
func NewRedis(t testing.TB) *Redis {
	t.Helper()
	address := requireEnv(t, RedisEnv)
	options, err := redis.ParseURL(address)
	if err != nil {
		t.Fatalf("parse %s: %v", RedisEnv, redactErr(err, address))
	}
	client := redis.NewClient(options)
	waitReady(t, "Redis", func(ctx context.Context) error { return client.Ping(ctx).Err() })

	r := &Redis{URL: address, Prefix: "fe-test-" + randomHex(t), Client: client}
	t.Cleanup(func() {
		defer client.Close()
		if err := r.deleteKeys(); err != nil {
			t.Errorf("delete %s keys: %v", r.Prefix, err)
		}
	})

	return r
}

// WithClientName tags the server URL so CLIENT LIST can count connections.
func (r *Redis) WithClientName(name string) string {
	parsed, err := url.Parse(r.URL)
	if err != nil {
		panic(err)
	}
	query := parsed.Query()
	query.Set("client_name", name)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// Clients counts open server connections that carry the client name.
func (r *Redis) Clients(t testing.TB, name string) int {
	t.Helper()
	list, err := r.Client.ClientList(t.Context()).Result()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, line := range strings.Split(list, "\n") {
		for _, field := range strings.Fields(line) {
			if field == "name="+name {
				count++
			}
		}
	}
	return count
}

// WaitClients polls until the named client count is want.
func (r *Redis) WaitClients(t testing.TB, name string, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := r.Clients(t, name)
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s clients = %d, want %d", name, got, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Key returns prefix:suffix.
func (r *Redis) Key(suffix string) string { return r.Prefix + ":" + suffix }

// deleteKeys removes only keys under this test's prefix.
func (r *Redis) deleteKeys() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	iter := r.Client.Scan(ctx, 0, r.Prefix+"*", 100).Iterator()
	var keys []string
	for iter.Next(ctx) {
		key := iter.Val()
		if !strings.HasPrefix(key, r.Prefix) {
			return fmt.Errorf("scan returned foreign key %q", key)
		}
		keys = append(keys, key)
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	return r.Client.Del(ctx, keys...).Err()
}

func requireEnv(t testing.TB, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("%s is not set; run make verify-database", name)
	}
	return value
}

func waitReady(t testing.TB, service string, ping func(context.Context) error) {
	t.Helper()
	deadline := time.Now().Add(readyTimeout)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := ping(ctx)
		cancel()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s is not ready after %s: %v", service, readyTimeout, err)
		}
		time.Sleep(readyPoll)
	}
}

func randomHex(t testing.TB) string {
	t.Helper()
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(buf)
}

// redactErr keeps connection credentials out of test logs.
func redactErr(err error, address string) error {
	if parsed, parseErr := url.Parse(address); parseErr == nil && parsed.User != nil {
		if password, ok := parsed.User.Password(); ok && password != "" {
			return errors.New(strings.ReplaceAll(err.Error(), password, "<redacted>"))
		}
	}
	return err
}

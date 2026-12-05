package cli

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"testing"
)

// The order-processing showcase runs against a named shared-memory SQLite
// database. The test holds its own connection to the same database, so it
// outlives each run and the test can inspect the persisted state directly.
func TestOrderProcessingShowcase(t *testing.T) {
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	uri := "file:orders-" + hex.EncodeToString(suffix) + "?mode=memory&cache=shared"

	// The "sqlite" driver is the one db/sqlite registers (modernc.org/sqlite).
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	run := func() string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := []string{"run", "../../examples/showcase/order-processing/main.fql", "--timeout", exampleTimeout,
			"--param", "database=" + uri, "--param", "requests=requests.json"}
		if err := Execute(t.Context(), args, &stdout, &stderr); err != nil || stderr.Len() != 0 {
			t.Fatalf("run: %v, stderr %q", err, stderr.String())
		}
		return stdout.String()
	}

	// First run. A-1001: 2x2400 + 450 = 5250. A-1002 reserves the grinder,
	// then the kettle (stock 0) fails and both are rolled back. A-1005 then
	// takes both grinders: 2x8900 = 17800. The second A-1001 violates the
	// primary key. Three requests fail validation before any SQL.
	assertJSON(t, run(), `{"results":[
		{"orderId":"A-1001","status":"created","totalCents":5250},
		{"orderId":"A-1002","status":"rolled back","reasons":["insufficient stock for KETTLE"]},
		{"orderId":"A-1003","status":"invalid","reasons":["customer email is required"]},
		{"orderId":"A-1004","status":"invalid","reasons":["unknown SKU TEAPOT","invalid quantity for BEAN-1KG"]},
		{"orderId":"A-1001","status":"rolled back","reasons":["duplicate order id"]},
		{"orderId":"A-1005","status":"created","totalCents":17800},
		{"orderId":"A-1006","status":"invalid","reasons":["a SKU appears more than once"]}],
		"summary":[{"status":"created","orders":2},{"status":"invalid","orders":3},{"status":"rolled back","orders":2}],
		"stock":[{"sku":"BEAN-1KG","stock":8},{"sku":"FILTER-100","stock":49},{"sku":"GRINDER","stock":0},{"sku":"KETTLE","stock":0}],
		"orders":[{"id":"A-1001","customer":"ada@example.com","totalCents":5250},{"id":"A-1005","customer":"grace@example.com","totalCents":17800}]}`)
	want := orderState{stock: map[string]int{"BEAN-1KG": 8, "FILTER-100": 49, "GRINDER": 0, "KETTLE": 0},
		orders: map[string]int{"A-1001": 5250, "A-1005": 17800}, lines: 3}
	want.check(t, db)

	// Second run against the same live database: both created ids now
	// collide, the grinder is sold out, and nothing changes.
	assertJSON(t, run(), `{"results":[
		{"orderId":"A-1001","status":"rolled back","reasons":["duplicate order id"]},
		{"orderId":"A-1002","status":"rolled back","reasons":["insufficient stock for GRINDER","insufficient stock for KETTLE"]},
		{"orderId":"A-1003","status":"invalid","reasons":["customer email is required"]},
		{"orderId":"A-1004","status":"invalid","reasons":["unknown SKU TEAPOT","invalid quantity for BEAN-1KG"]},
		{"orderId":"A-1001","status":"rolled back","reasons":["duplicate order id"]},
		{"orderId":"A-1005","status":"rolled back","reasons":["duplicate order id"]},
		{"orderId":"A-1006","status":"invalid","reasons":["a SKU appears more than once"]}],
		"summary":[{"status":"invalid","orders":3},{"status":"rolled back","orders":4}],
		"stock":[{"sku":"BEAN-1KG","stock":8},{"sku":"FILTER-100","stock":49},{"sku":"GRINDER","stock":0},{"sku":"KETTLE","stock":0}],
		"orders":[{"id":"A-1001","customer":"ada@example.com","totalCents":5250},{"id":"A-1005","customer":"grace@example.com","totalCents":17800}]}`)
	want.check(t, db)
}

type orderState struct {
	stock  map[string]int
	orders map[string]int
	lines  int
}

func (want orderState) check(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "select sku, stock from products")
	if err != nil {
		t.Fatal(err)
	}
	stock := map[string]int{}
	for rows.Next() {
		var sku string
		var n int
		if err := rows.Scan(&sku, &n); err != nil {
			t.Fatal(err)
		}
		stock[sku] = n
	}
	_ = rows.Close()
	for sku, n := range want.stock {
		if stock[sku] != n {
			t.Errorf("stock[%s] = %d, want %d", sku, stock[sku], n)
		}
	}

	var orders, total, lines, orphanLines int
	if err := db.QueryRowContext(t.Context(), "select count(*), coalesce(sum(total_cents), 0) from orders").Scan(&orders, &total); err != nil {
		t.Fatal(err)
	}
	wantTotal := 0
	for _, cents := range want.orders {
		wantTotal += cents
	}
	if orders != len(want.orders) || total != wantTotal {
		t.Errorf("orders = %d totalling %d, want %d totalling %d", orders, total, len(want.orders), wantTotal)
	}
	if err := db.QueryRowContext(t.Context(), "select count(*) from order_lines").Scan(&lines); err != nil {
		t.Fatal(err)
	}
	if lines != want.lines {
		t.Errorf("order lines = %d, want %d", lines, want.lines)
	}
	// Every line belongs to an order and its total matches its lines.
	if err := db.QueryRowContext(t.Context(), `select count(*) from orders o
		where o.total_cents != (select sum(quantity * price_cents) from order_lines l where l.order_id = o.id)`).Scan(&orphanLines); err != nil {
		t.Fatal(err)
	}
	if orphanLines != 0 {
		t.Errorf("%d orders disagree with their lines", orphanLines)
	}
}

package cli

import "testing"

// SQLite runs in process, so these examples belong to standard verification.
// Expected values are derived by hand from the data inside each program.

func TestSQLiteExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// Three inserts get ids 1-3 in order. order by year: 1985, 1999, 2015.
			"database/sqlite/getting-started/main.fql", nil,
			`{"tableCreated":true,"insertedIds":[1,2,3],"books":[
				{"id":2,"title":"Structure and Interpretation of Computer Programs","year":1985},
				{"id":1,"title":"The Pragmatic Programmer","year":1999},
				{"id":3,"title":"The Go Programming Language","year":2015}],"closed":true}`,
		},
		{
			// The hostile value matches only the row that stores the same text,
			// and the table still holds four rows afterwards.
			"database/sqlite/parameterized-queries/main.fql",
			[]string{"--param", "search=O'Brien; drop table people"},
			`{"loaded":4,"matches":[{"id":2,"name":"O'Brien; drop table people"}],"london":["Ada","Alan"],
				"first":"Ada","paris":null,"londonCount":2,"parisExists":false,"peopleTotal":4}`,
		},
		{
			"database/sqlite/parameterized-queries/main.fql",
			[]string{"--param", "search=Grace"},
			`{"loaded":4,"matches":[{"id":3,"name":"Grace"}],"london":["Ada","Alan"],
				"first":"Ada","paris":null,"londonCount":2,"parisExists":false,"peopleTotal":4}`,
		},
		{
			// Priority 1 tasks (2 and 4) are done and deleted. Task 3 (priority 3)
			// is renamed, then removed by the returning delete. Task 1 remains.
			"database/sqlite/crud/main.fql", nil,
			`{"created":[1,2,3,4],"updated":{"rowsAffected":2,"lastInsertId":null},"renamed":1,"deleted":2,"noMatch":0,
				"removed":[{"id":3,"title":"Order vegetarian catering"}],
				"remaining":[{"id":1,"title":"Write the report","status":"open","priority":2}]}`,
		},
		{
			// Cents: Ada 12000+4550+8000=24550 (gold), Brian 5500 (silver), Chen 15000
			// (silver), Dana 0 (bronze), Eli 990+1010+1500=3500 (bronze).
			// minOrders=2 drops Chen and Dana. North: Ada 245.5. South: 55+35=90.
			"database/sqlite/customer-analytics/main.fql", []string{"--param", "minOrders=2"},
			`{"seeded":[5,9],"inactive":["Dana"],
				"segments":[{"segment":"bronze","names":["Dana","Eli"]},{"segment":"gold","names":["Ada"]},{"segment":"silver","names":["Brian","Chen"]}],
				"regions":[{"region":"North","customers":["Ada"],"revenue":245.5},{"region":"South","customers":["Brian","Eli"],"revenue":90}],
				"topCustomer":{"name":"Ada","spend":245.5,"lastOrder":"2024-03-02"}}`,
		},
		{
			// minOrders=1 adds Chen to North: 245.5+150=395.5.
			"database/sqlite/customer-analytics/main.fql", []string{"--param", "minOrders=1"},
			`{"seeded":[5,9],"inactive":["Dana"],
				"segments":[{"segment":"bronze","names":["Dana","Eli"]},{"segment":"gold","names":["Ada"]},{"segment":"silver","names":["Brian","Chen"]}],
				"regions":[{"region":"North","customers":["Ada","Chen"],"revenue":395.5},{"region":"South","customers":["Brian","Eli"],"revenue":90}],
				"topCustomer":{"name":"Ada","spend":245.5,"lastOrder":"2024-03-02"}}`,
		},
		{
			// PEN 10-3=7 and INK 4-2=2 are reserved together.
			"database/sqlite/transactional-inventory/main.fql",
			[]string{"--param", `order=[{"sku":"PEN","quantity":3},{"sku":"INK","quantity":2}]`},
			`{"order":{"status":"reserved","lines":[{"sku":"PEN","reserved":true},{"sku":"INK","reserved":true}]},
				"stock":[{"sku":"INK","quantity":2},{"sku":"PAD","quantity":0},{"sku":"PEN","quantity":7}],
				"reservations":[{"sku":"PEN","quantity":3},{"sku":"INK","quantity":2}]}`,
		},
		{
			// INK has 4, so 5 fails. The PEN line was applied in the transaction
			// and is rolled back: stock and reservations are unchanged.
			"database/sqlite/transactional-inventory/main.fql",
			[]string{"--param", `order=[{"sku":"PEN","quantity":3},{"sku":"INK","quantity":5}]`},
			`{"order":{"status":"rejected","lines":[{"sku":"PEN","reserved":true},{"sku":"INK","reserved":false}]},
				"stock":[{"sku":"INK","quantity":4},{"sku":"PAD","quantity":0},{"sku":"PEN","quantity":10}],
				"reservations":[]}`,
		},
		{
			// An unknown SKU updates nothing and is rejected the same way.
			"database/sqlite/transactional-inventory/main.fql",
			[]string{"--param", `order=[{"sku":"PAD","quantity":1}]`},
			`{"order":{"status":"rejected","lines":[{"sku":"PAD","reserved":false}]},
				"stock":[{"sku":"INK","quantity":4},{"sku":"PAD","quantity":0},{"sku":"PEN","quantity":10}],
				"reservations":[]}`,
		},
		{
			// A line without a quantity is rejected before any SQL runs.
			"database/sqlite/transactional-inventory/main.fql",
			[]string{"--param", `order=[{"sku":"PEN","quantity":1},{"sku":"INK"}]`},
			`{"order":{"status":"invalid","lines":[{"sku":"INK"}]},
				"stock":[{"sku":"INK","quantity":4},{"sku":"PAD","quantity":0},{"sku":"PEN","quantity":10}],
				"reservations":[]}`,
		},
		{
			// Bob (20) cannot pay 50, so Alice's credit is rolled back. The
			// duplicate insert fails but carol commits. dave is rolled back on close.
			"database/sqlite/transaction-recovery/main.fql", nil,
			`{"transfer":{"debit":"check constraint failed","outcome":"rolled back"},
				"partial":{"bad":"duplicate key","inserted":1,"committed":true},
				"finished":"transaction is finished",
				"abandoned":{"inserted":1,"closed":true},
				"accounts":[{"id":"alice","balance":100},{"id":"bob","balance":20},{"id":"carol","balance":5}]}`,
		},
		{
			"database/sqlite/database-isolation/main.fql", nil,
			`{"private":{"firstHasTable":true,"secondHasTable":false},"sharedRead":"visible to every handle",
				"sharedAfterLastClose":false,"fileBacked":["rejected","rejected"]}`,
		},
		{
			// true is bound as the integer 1. 2^53+1 keeps its exact value.
			"database/sqlite/value-conversion/main.fql", nil,
			`{"inserted":8,"converted":[
				{"label":"large integer","int":{"value":9007199254740993,"type":"Int"},"real":{"value":null,"type":"None"},"text":{"value":null,"type":"None"},"blob":{"text":null,"type":"None"}},
				{"label":"negative","int":{"value":-42,"type":"Int"},"real":{"value":-0.5,"type":"Float"},"text":{"value":null,"type":"None"},"blob":{"text":null,"type":"None"}},
				{"label":"text","int":{"value":null,"type":"None"},"real":{"value":null,"type":"None"},"text":{"value":"Grüße, 世界","type":"String"},"blob":{"text":null,"type":"None"}},
				{"label":"empty text","int":{"value":null,"type":"None"},"real":{"value":null,"type":"None"},"text":{"value":"","type":"String"},"blob":{"text":null,"type":"None"}},
				{"label":"binary","int":{"value":null,"type":"None"},"real":{"value":null,"type":"None"},"text":{"value":null,"type":"None"},"blob":{"text":"Ferret","type":"Binary"}},
				{"label":"empty binary","int":{"value":null,"type":"None"},"real":{"value":null,"type":"None"},"text":{"value":null,"type":"None"},"blob":{"text":"","type":"Binary"}},
				{"label":"boolean true","int":{"value":1,"type":"Int"},"real":{"value":null,"type":"None"},"text":{"value":null,"type":"None"},"blob":{"text":null,"type":"None"}},
				{"label":"nulls","int":{"value":null,"type":"None"},"real":{"value":null,"type":"None"},"text":{"value":null,"type":"None"},"blob":{"text":null,"type":"None"}}],
				"storage":[{"label":"boolean true","int":"integer","blob":"null"},{"label":"empty binary","int":"null","blob":"blob"}],
				"largeIntegerExact":true,"timestamp":{"text":"2026-03-04T05:06:07Z","parsed":"DateTime"}}`,
		},
	})
}

func TestSQLiteExampleFailures(t *testing.T) {
	runFailingExamples(t, []failingExampleCase{
		{"database/sqlite/parameterized-queries/main.fql", nil, []string{"search"}},
	})
}

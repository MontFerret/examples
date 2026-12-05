package cli

import "testing"

func TestShowcaseExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// USD cents: B prices x1.08 (42 -> 4536, 19.5 -> 2106, 65 -> 7020, 179 -> 19332),
			// C prices x1.25 (55 -> 6875, 150 -> 18750, 40 -> 5000), D 44.10 -> 4410, 17.99 -> 1799.
			// Best offer is the cheapest one with stock. MS-02 stock: 40 + 0 + 30.
			"showcase/multi-format-etl/main.fql", nil,
			`{"products":[
				{"sku":"KB-01","name":"Keyboard","category":"Peripherals","offers":3,"totalStock":40,
				"best":{"source":"supplier-d","price":44.1,"stock":5},"priceRange":[44.1,45.36]},
				{"sku":"MS-02","name":"Mouse","category":"Peripherals","offers":3,"totalStock":70,
				"best":{"source":"supplier-d","price":17.99,"stock":30},"priceRange":[17.99,21.06]},
				{"sku":"MN-03","name":"Monitor","category":"Displays","offers":2,"totalStock":6,
				"best":{"source":"supplier-c","price":187.5,"stock":2},"priceRange":[187.5,193.32]},
				{"sku":"HD-05","name":"Headset","category":"Audio","offers":2,"totalStock":19,
				"best":{"source":"supplier-c","price":68.75,"stock":12},"priceRange":[68.75,70.2]}],
				"notInCatalog":["WB-06","XX-99"],"noOffers":["CB-04","SP-07"],
				"rejected":[
				{"source":"supplier-a","record":3,"sku":"MN-03","reason":"invalid quantity"},
				{"source":"supplier-a","record":5,"sku":"KB-01","reason":"duplicate"},
				{"source":"supplier-b","record":4,"sku":"CB-04","reason":"invalid price"},
				{"source":"supplier-b","record":5,"sku":null,"reason":"empty row"},
				{"source":"supplier-d","record":3,"sku":"CB-04","reason":"unsupported currency"}],
				"sources":[
				{"source":"supplier-a","format":"csv","records":5,"accepted":3},
				{"source":"supplier-b","format":"xlsx","records":6,"accepted":4},
				{"source":"supplier-c","format":"xml","records":3,"accepted":3},
				{"source":"supplier-d","format":"json","records":3,"accepted":2}]}`,
		},
		{
			// 11 API events and 6 worker events. Line 8 of api.jsonl is truncated.
			// Failures (error and fatal): 8 of 17. "database timeout after Nms" covers three API
			// errors and one worker error. Request latencies sorted: 15 30 45 60 80 120 140 1100
			// 1250 1300 3000. Mean 7140/11, p50 index 5, p95 index 9.5 = (1300+3000)/2.
			"showcase/log-analyzer/main.fql", []string{"--param", "from=2024-05-06T00:00:00Z", "--param", "to=2024-05-08T00:00:00Z"},
			`{"window":{"from":"2024-05-06T00:00:00Z","to":"2024-05-08T00:00:00Z"},
				"summary":{"events":17,"failures":8,"errorRate":47.06,
				"malformedLines":[{"file":"logs/api.jsonl","line":8}],
				"requestLatencyMs":{"mean":649,"p50":120,"p95":2150,"max":3000}},
				"severity":[{"level":"error","events":7},{"level":"info","events":7},{"level":"warn","events":2},{"level":"fatal","events":1}],
				"categories":[{"category":"database","failures":4},{"category":"auth","failures":1},
				{"category":"resources","failures":1},{"category":"timeout","failures":1},{"category":"upstream","failures":1}],
				"topFailures":[{"message":"database timeout after Nms","occurrences":4,"services":["api","worker"]},
				{"message":"invalid token signature","occurrences":1,"services":["auth"]},
				{"message":"out of memory","occurrences":1,"services":["scheduler"]}],
				"services":[{"service":"api","events":8,"failures":4,"errorRate":50},
				{"service":"worker","events":4,"failures":2,"errorRate":50},
				{"service":"auth","events":3,"failures":1,"errorRate":33.33},
				{"service":"scheduler","events":2,"failures":1,"errorRate":50}],
				"hourly":[{"hour":"2024-05-06 09:00","events":1,"failures":0},{"hour":"2024-05-06 10:00","events":5,"failures":2},
				{"hour":"2024-05-06 11:00","events":4,"failures":2},{"hour":"2024-05-07 08:00","events":3,"failures":2},
				{"hour":"2024-05-07 09:00","events":4,"failures":2}],
				"daily":[{"day":"2024-05-06","events":10,"failures":4},{"day":"2024-05-07","events":7,"failures":4}]}`,
		},
		{
			// May 7 only. Latencies 60 140 1100 3000: p50 (140+1100)/2, p95 at 2.85 = 1100+0.85*1900.
			"showcase/log-analyzer/main.fql", []string{"--param", "from=2024-05-07T00:00:00Z", "--param", "to=2024-05-08T00:00:00Z"},
			`{"window":{"from":"2024-05-07T00:00:00Z","to":"2024-05-08T00:00:00Z"},
				"summary":{"events":7,"failures":4,"errorRate":57.14,
				"malformedLines":[{"file":"logs/api.jsonl","line":8}],
				"requestLatencyMs":{"mean":1075,"p50":620,"p95":2715,"max":3000}},
				"severity":[{"level":"error","events":3},{"level":"info","events":3},{"level":"fatal","events":1}],
				"categories":[{"category":"database","failures":2},{"category":"resources","failures":1},{"category":"upstream","failures":1}],
				"topFailures":[{"message":"database timeout after Nms","occurrences":2,"services":["api","worker"]},
				{"message":"out of memory","occurrences":1,"services":["scheduler"]},
				{"message":"upstream connect error: payments-gw","occurrences":1,"services":["api"]}],
				"services":[{"service":"api","events":4,"failures":2,"errorRate":50},
				{"service":"scheduler","events":1,"failures":1,"errorRate":100},
				{"service":"worker","events":2,"failures":1,"errorRate":50}],
				"hourly":[{"hour":"2024-05-07 08:00","events":3,"failures":2},{"hour":"2024-05-07 09:00","events":4,"failures":2}],
				"daily":[{"day":"2024-05-07","events":7,"failures":4}]}`,
		},
		{
			// A window with no events reports zeros and no latency instead of NaN.
			"showcase/log-analyzer/main.fql", []string{"--param", "from=2024-06-01T00:00:00Z", "--param", "to=2024-06-02T00:00:00Z"},
			`{"window":{"from":"2024-06-01T00:00:00Z","to":"2024-06-02T00:00:00Z"},
				"summary":{"events":0,"failures":0,"errorRate":0,"malformedLines":[{"file":"logs/api.jsonl","line":8}],"requestLatencyMs":null},
				"severity":[],"categories":[],"topFailures":[],"services":[],"hourly":[],"daily":[]}`,
		},
	})
}

func TestShowcaseFailures(t *testing.T) {
	runFailingExamples(t, []failingExampleCase{
		{"showcase/log-analyzer/main.fql", []string{"--param", "from=yesterday", "--param", "to=2024-05-08T00:00:00Z"}, []string{"yesterday"}},
	})
}

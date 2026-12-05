package cli

import "testing"

// Expected values are derived by hand from the fixtures beside each example.
// Money is computed in integer cents, as the examples do.

func TestProcessingExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// Ada: "1,200.50" -> 1200.5, uk -> GB. Brian: 05/04/2024 is May 4 in US order.
			// Chen: month 13 is invalid, N/A and blank are missing. Dana has no name.
			// Eli: "abc" is invalid. Only Ada is complete. Spend 1200.5+300+42=1542.5.
			"processing/normalization/main.fql", nil,
			`{"customers":[
				{"id":1,"name":"Ada Lovelace","email":"ada@example.com","signup":"2024-03-05","spend":1200.5,"country":"GB"},
				{"id":2,"name":"Brian Kernighan","email":null,"signup":"2024-05-04","spend":300,"country":"US"},
				{"id":3,"name":"Chen Wei","email":"chen@example.com","signup":null,"spend":null,"country":null},
				{"id":4,"name":null,"email":"dana@example.com","signup":"2024-02-29","spend":42,"country":"CA"},
				{"id":5,"name":"Eli Moss","email":"eli@example.com","signup":"2024-06-30","spend":null,"country":"US"}],
				"issues":[
				{"id":2,"field":"email","problem":"missing","value":""},
				{"id":3,"field":"signup","problem":"invalid","value":"2024-13-01"},
				{"id":3,"field":"spend","problem":"missing","value":"N/A"},
				{"id":3,"field":"country","problem":"missing","value":""},
				{"id":4,"field":"name","problem":"missing","value":""},
				{"id":5,"field":"spend","problem":"invalid","value":"abc"}],
				"completeRecords":1,"totalSpend":1542.5}`,
		},
		{
			// s2: no TLD and a string age. s3: no email (only "required" fails) and 15 < 18.
			// s4: 29.5 is not an integer and enterprise is not a plan. s5: tags is a string.
			// The sixth record has no id and is labelled by position.
			"processing/validation/main.fql", []string{"--param", "minAge=18"},
			`{"checked":6,"valid":["s1"],"invalid":[
				{"record":"s2","failures":[{"field":"email","rule":"email","value":"brian@example"},{"field":"age","rule":"integer","value":"41"}]},
				{"record":"s3","failures":[{"field":"email","rule":"required","value":null},{"field":"age","rule":"minimum","value":15}]},
				{"record":"s4","failures":[{"field":"age","rule":"integer","value":29.5},{"field":"plan","rule":"oneOf","value":"enterprise"}]},
				{"record":"s5","failures":[{"field":"tags","rule":"list","value":"admin"}]},
				{"record":"#6","failures":[{"field":"id","rule":"required","value":null}]}],
				"failuresByRule":[{"rule":"age.integer","failed":2},{"rule":"age.minimum","failed":1},
				{"rule":"email.email","failed":1},{"rule":"email.required","failed":1},{"rule":"id.required","failed":1},
				{"rule":"plan.oneOf","failed":1},{"rule":"tags.list","failed":1}]}`,
		},
		{
			// A stricter minimum also rejects Ada (36) and the unlabelled record (30).
			"processing/validation/main.fql", []string{"--param", "minAge=40"},
			`{"checked":6,"valid":[],"invalid":[
				{"record":"s1","failures":[{"field":"age","rule":"minimum","value":36}]},
				{"record":"s2","failures":[{"field":"email","rule":"email","value":"brian@example"},{"field":"age","rule":"integer","value":"41"}]},
				{"record":"s3","failures":[{"field":"email","rule":"required","value":null},{"field":"age","rule":"minimum","value":15}]},
				{"record":"s4","failures":[{"field":"age","rule":"integer","value":29.5},{"field":"plan","rule":"oneOf","value":"enterprise"}]},
				{"record":"s5","failures":[{"field":"tags","rule":"list","value":"admin"}]},
				{"record":"#6","failures":[{"field":"id","rule":"required","value":null},{"field":"age","rule":"minimum","value":30}]}],
				"failuresByRule":[{"rule":"age.minimum","failed":3},{"rule":"age.integer","failed":2},
				{"rule":"email.email","failed":1},{"rule":"email.required","failed":1},{"rule":"id.required","failed":1},
				{"rule":"plan.oneOf","failed":1},{"rule":"tags.list","failed":1}]}`,
		},
		{
			// INV-1002: 7550 vs 7500 cents. INV-1003: Apr 5 00:00 to Apr 11 10:00 is 154 hours.
			// INV-1005 is booked twice (one reference has a leading space). INV-1001 is 33.25 hours late.
			// Ledger 12000+7550+31000+4210+1800=56560. Bank 12000+7500+31000+1800+1800-250=53850.
			"processing/reconciliation/main.fql", []string{"--param", "toleranceHours=48"},
			`{"matched":["INV-1001"],"discrepancies":[
				{"reference":"INV-1002","issue":"amount","ledger":75.5,"bank":75},
				{"reference":"INV-1003","issue":"date","hoursApart":154},
				{"reference":"INV-1005","issue":"duplicate","count":2}],
				"missingInBank":["INV-1004"],"missingInLedger":["FEE-APR"],
				"totals":{"ledger":565.6,"bank":538.5,"difference":27.1}}`,
		},
		{
			// With a 24-hour tolerance INV-1001 (33.25 hours) is also a date mismatch.
			"processing/reconciliation/main.fql", []string{"--param", "toleranceHours=24"},
			`{"matched":[],"discrepancies":[
				{"reference":"INV-1001","issue":"date","hoursApart":33.25},
				{"reference":"INV-1002","issue":"amount","ledger":75.5,"bank":75},
				{"reference":"INV-1003","issue":"date","hoursApart":154},
				{"reference":"INV-1005","issue":"duplicate","count":2}],
				"missingInBank":["INV-1004"],"missingInLedger":["FEE-APR"],
				"totals":{"ledger":565.6,"bank":538.5,"difference":27.1}}`,
		},
		{
			// c3 has no email but shares the last ten phone digits (2079460018) with c1.
			// crm outranks events and newsletter. c8 has no email or phone, so it stays apart
			// and is flagged with c7 because the names are equal.
			"processing/deduplication/main.fql", nil,
			`{"records":8,"unique":5,"duplicatesRemoved":3,"contacts":[
				{"key":"ada@example.com","name":"Ada Lovelace","email":"ada@example.com","phone":"+44 20 7946 0018",
				"company":"Analytical Engines","sources":["c1","c2","c3"],"lastUpdated":"2024-05-10"},
				{"key":"brian@example.com","name":"Brian Kernighan","email":"brian@example.com","phone":"555-0100",
				"company":"Bell Labs","sources":["c4","c5"],"lastUpdated":"2024-06-01"},
				{"key":"c8","name":"Grace Hopper","email":null,"phone":null,"company":"Navy","sources":["c8"],"lastUpdated":"2024-03-30"},
				{"key":"chen@example.com","name":"Chen Wei","email":"chen@example.com","phone":"555-0199",
				"company":null,"sources":["c6"],"lastUpdated":"2024-04-04"},
				{"key":"grace@example.com","name":"Grace Hopper","email":"grace@example.com","phone":null,
				"company":null,"sources":["c7"],"lastUpdated":"2024-02-20"}],
				"needsReview":[{"name":"grace hopper","keys":["c8","grace@example.com"]}]}`,
		},
		{
			// O-1 2*49=98.00 USD. O-2 25*1.08=27.00. O-5 199.99*1.25=249.9875, 24999 cents.
			// O-6 3*22.5=67.50 (sku and currency in lower case). Total 9800+2700+24999+6750=44249.
			"processing/etl/main.fql", nil,
			`{"currency":"USD","loaded":4,"rejected":[
				{"line":4,"order":"O-3","reason":"unknown product"},
				{"line":5,"order":"O-4","reason":"invalid quantity"},
				{"line":8,"order":"O-7","reason":"invalid date"},
				{"line":9,"order":"O-8","reason":"unsupported currency"},
				{"line":10,"order":"O-2","reason":"duplicate order"}],
				"facts":[
				{"order":"O-1","date":"2024-05-02","customer":"acme","product":"Keyboard","category":"Peripherals","quantity":2,"amountCents":9800},
				{"order":"O-2","date":"2024-05-02","customer":"globex","product":"Mouse","category":"Peripherals","quantity":1,"amountCents":2700},
				{"order":"O-5","date":"2024-05-04","customer":"globex","product":"Monitor","category":"Displays","quantity":1,"amountCents":24999},
				{"order":"O-6","date":"2024-05-04","customer":"acme","product":"Mouse","category":"Peripherals","quantity":3,"amountCents":6750}],
				"byCategory":[{"category":"Displays","orders":1,"revenue":249.99},{"category":"Peripherals","orders":3,"revenue":192.5}],
				"total":442.49}`,
		},
		{
			// Line 8 is malformed and /health is excluded, leaving 11 requests.
			// GET /api/orders: (120+1250+180+160)/4=427.5, rounds to 428.
			// Sorted latencies 12 25 30 45 95 120 160 180 340 1250 2100: median 120, p90 at index 9 is 1250.
			"processing/log-analytics/main.fql", []string{"--param", "slowMs=1000"},
			`{"lines":13,"parsed":12,"malformed":[{"line":8,"text":"garbage line without structure"}],
				"statusClasses":[{"class":"2xx","requests":6},{"class":"3xx","requests":1},{"class":"4xx","requests":2},{"class":"5xx","requests":2}],
				"routes":[
				{"route":"GET /api/orders","requests":4,"serverErrors":1,"avgMs":428,"maxMs":1250},
				{"route":"POST /api/orders","requests":2,"serverErrors":1,"avgMs":1220,"maxMs":2100},
				{"route":"GET /api/products","requests":2,"serverErrors":0,"avgMs":29,"maxMs":45},
				{"route":"DELETE /api/orders/:id","requests":1,"serverErrors":0,"avgMs":30,"maxMs":30},
				{"route":"GET /api/orders/:id","requests":1,"serverErrors":0,"avgMs":95,"maxMs":95},
				{"route":"GET /api/products/:id","requests":1,"serverErrors":0,"avgMs":25,"maxMs":25}],
				"slowRequests":[
				{"line":12,"route":"POST /api/orders","status":503,"ms":2100},
				{"line":5,"route":"GET /api/orders","status":500,"ms":1250}],
				"latency":{"median":120,"p90":1250}}`,
		},
		{
			// March: groceries 84.20+61.30, shopping 120.00-35.00 refund, transport 52.10, Netflix 15.99.
			// April: rent 1500, transport 48, groceries 45.75, subscriptions 9.99+15.99, unknown 20.
			"processing/transactions/main.fql", []string{"--param", "month=all"},
			`{"months":[
				{"month":"2024-03","income":3200,"spent":298.59,"net":2901.41,"categories":[
				{"category":"Groceries","spent":145.5},{"category":"Shopping","spent":85},
				{"category":"Transport","spent":52.1},{"category":"Subscriptions","spent":15.99}]},
				{"month":"2024-04","income":3200,"spent":1639.73,"net":1560.27,"categories":[
				{"category":"Housing","spent":1500},{"category":"Transport","spent":48},{"category":"Groceries","spent":45.75},
				{"category":"Subscriptions","spent":25.98},{"category":"Uncategorized","spent":20}]}],
				"largestExpenses":[
				{"date":"2024-04-01","description":"Rent April","amount":1500},
				{"date":"2024-03-15","description":"AMAZON MKTPLACE","amount":120},
				{"date":"2024-03-02","description":"WHOLE FOODS #123","amount":84.2}],
				"uncategorized":["Unknown Vendor 991"]}`,
		},
		{
			"processing/transactions/main.fql", []string{"--param", "month=2024-03"},
			`{"months":[
				{"month":"2024-03","income":3200,"spent":298.59,"net":2901.41,"categories":[
				{"category":"Groceries","spent":145.5},{"category":"Shopping","spent":85},
				{"category":"Transport","spent":52.1},{"category":"Subscriptions","spent":15.99}]}],
				"largestExpenses":[
				{"date":"2024-03-15","description":"AMAZON MKTPLACE","amount":120},
				{"date":"2024-03-02","description":"WHOLE FOODS #123","amount":84.2},
				{"date":"2024-03-28","description":"Whole Foods Market","amount":61.3}],
				"uncategorized":[]}`,
		},
		{
			// +02:00 readings land at 08:15 and 09:30 UTC. 09:15 is invalid and 09:45 repeats.
			// 08h: 20 21 22.5 23.5 (mean 21.75). 09h: 25 26 27. 10h: none. 11h: 30 28 26.
			// Moving averages: 63.5/3, 67/3, 71/3, 74.5/3, 78/3, 83/3, 85/3, 84/3.
			"processing/time-series/main.fql", []string{"--param", "maxGapMinutes=30"},
			`{"readings":12,"invalid":1,"duplicates":1,"hourly":[
				{"hour":"08:00","count":4,"min":20,"max":23.5,"mean":21.75},
				{"hour":"09:00","count":3,"min":25,"max":27,"mean":26},
				{"hour":"10:00","count":0,"min":null,"max":null,"mean":null},
				{"hour":"11:00","count":3,"min":26,"max":30,"mean":28}],
				"gaps":[{"from":"09:45","to":"11:00","minutes":75}],
				"movingAverage":[{"at":"08:30","celsius":21.17},{"at":"08:45","celsius":22.33},{"at":"09:00","celsius":23.67},
				{"at":"09:30","celsius":24.83},{"at":"09:45","celsius":26},{"at":"11:00","celsius":27.67},
				{"at":"11:15","celsius":28.33},{"at":"11:30","celsius":28}]}`,
		},
		{
			// Ten numbers sum to 216, mean 21.6. Sorted: 11 12 12.5 13 13 14 14.5 15 16 95.
			// Median (13+14)/2. p90 at position 8.1: 16+0.1*79=23.9.
			// Squared deviations sum to 6005.9, variance 600.59, stddev 24.507. z(95)=73.4/24.507=2.995.
			"processing/statistics/main.fql", []string{"--param", "dataset=latency"},
			`{"dataset":"latency","count":10,"ignored":2,"min":11,"max":95,"sum":216,"mean":21.6,"median":13.5,
				"p90":23.9,"variance":600.59,"stddev":24.51,"outliers":[{"value":95,"z":3}],
				"histogram":[{"from":10,"to":15,"count":7},{"from":15,"to":20,"count":2},{"from":95,"to":100,"count":1}]}`,
		},
		{
			// Zero spread has no outliers instead of dividing by zero.
			"processing/statistics/main.fql", []string{"--param", "dataset=constant"},
			`{"dataset":"constant","count":3,"ignored":0,"min":5,"max":5,"sum":15,"mean":5,"median":5,
				"p90":5,"variance":0,"stddev":0,"outliers":[],"histogram":[{"from":5,"to":10,"count":3}]}`,
		},
		{
			// An empty dataset yields none rather than NaN.
			"processing/statistics/main.fql", []string{"--param", "dataset=empty"},
			`{"dataset":"empty","count":0,"ignored":0,"min":null,"max":null,"sum":0,"mean":null,"median":null,
				"p90":null,"variance":null,"stddev":null,"outliers":[],"histogram":[]}`,
		},
		{
			// app -> http -> tls -> crypto and app -> config -> yaml -> missing-lib are 3 deep.
			// plugin-a and plugin-b depend on each other and are unreachable from app, as is legacy.
			"processing/dependencies/main.fql", nil,
			`{"root":"app","direct":["config","http","logger"],
				"transitive":["config","crypto","format","http","logger","missing-lib","tls","yaml"],
				"depth":3,"missing":[{"package":"missing-lib","requiredBy":["yaml"]}],
				"unused":["legacy","plugin-a","plugin-b"],"cycles":["plugin-a","plugin-b"],
				"shared":[{"package":"logger","dependents":["app","config","http"]},{"package":"format","dependents":["legacy","logger"]}]}`,
		},
		{
			// Pseudonyms are the first 12 hex digits of sha256("demo:<id>"), computed independently.
			// Chen has no birthDate, and masking must not add one.
			"processing/anonymization/main.fql", []string{"--param", "salt=demo"},
			anonymizedUsers("a914152e640a", "c7a45534362f", "5f7880761a53"),
		},
		{
			// Running again with the same salt gives the same output.
			"processing/anonymization/main.fql", []string{"--param", "salt=demo"},
			anonymizedUsers("a914152e640a", "c7a45534362f", "5f7880761a53"),
		},
		{
			// Another salt changes only the pseudonyms.
			"processing/anonymization/main.fql", []string{"--param", "salt=other"},
			anonymizedUsers("66ab0335b187", "73b359c6ab90", "bf1e45227a0e"),
		},
		{
			// KB-01 price 49 equals 49.0, so only stock changed. MN-03 changes four paths and gains specs.hdr.
			"processing/change-detection/main.fql", []string{"--param", "before=snapshot-v1.json", "--param", "after=snapshot-v2.json"},
			`{"added":["HD-05"],"removed":["CB-04"],"modified":[
				{"sku":"KB-01","changes":[{"field":"stock","before":120,"after":95}]},
				{"sku":"MN-03","changes":[
				{"field":"name","before":"Monitor","after":"Monitor 27\""},
				{"field":"price","before":199.99,"after":189.99},
				{"field":"specs.hdr","before":null,"after":true},
				{"field":"specs.panel","before":"IPS","after":"OLED"},
				{"field":"tags","before":["display"],"after":["display","sale"]}]}],
				"unchanged":1}`,
		},
		{
			// Comparing a snapshot with itself finds no changes.
			"processing/change-detection/main.fql", []string{"--param", "before=snapshot-v2.json", "--param", "after=snapshot-v2.json"},
			`{"added":[],"removed":[],"modified":[],"unchanged":4}`,
		},
	})
}

func anonymizedUsers(ada, brian, chen string) string {
	return `{"shapePreserved":true,"users":[
		{"id":"` + ada + `","name":"A. L.","email":"a***@example.com","phone":"**********18","birthDate":"1815",
		"addresses":[{"type":"home","street":null,"city":"London","postcode":"SW1**"}],
		"orders":[{"id":"A-1","total":45,"note":null}]},
		{"id":"` + brian + `","name":"B. W. K.","email":"b***@example.org","phone":null,"birthDate":"1942",
		"addresses":[],"orders":[{"id":"B-1","total":120.5,"note":null}]},
		{"id":"` + chen + `","name":"C. W.","email":"c***@example.com","phone":"*****99",
		"addresses":[{"type":"work","street":null,"city":"Springfield","postcode":"123**"},
		{"type":"home","street":null,"city":"Springfield","postcode":"123**"}],"orders":[]}]}`
}

func TestProcessingFailures(t *testing.T) {
	runFailingExamples(t, []failingExampleCase{
		{"processing/validation/main.fql", nil, []string{"missing parameter", "@minAge"}},
		{"processing/change-detection/main.fql", []string{"--param", "before=absent.json", "--param", "after=snapshot-v2.json"},
			[]string{"absent.json", "no such file"}},
		// Scripts can only read below their own directory.
		{"processing/change-detection/main.fql", []string{"--param", "before=../../../go.mod", "--param", "after=snapshot-v2.json"},
			[]string{"path escapes from parent"}},
	})
}

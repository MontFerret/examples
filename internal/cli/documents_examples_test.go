package cli

import "testing"

// Binary fixtures were checked with independent tools: Python's zipfile and
// tarfile for the archives and the generator's inputs for the workbook and PDF
// (see examples/documents/README.md).

func TestDocumentsExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// Revenue: 25, 30, 20, 20 | 10, 27, 99.99, 50 | 190. The August row has no units.
			// North 25+20+10+190. East 20+99.99. South 30+27+50.
			"documents/csv-analytics/main.fql", nil,
			`{"rows":10,"skipped":[{"date":"2024-08-21","rep":"Hopper, Grace","notes":"units missing"}],
				"total":{"orders":9,"units":47,"revenue":471.99},
				"byQuarter":[{"quarter":"2024-Q1","orders":4,"units":23,"revenue":95},
				{"quarter":"2024-Q2","orders":4,"units":22,"revenue":186.99},
				{"quarter":"2024-Q3","orders":1,"units":2,"revenue":190}],
				"byRegion":[{"region":"North","orders":4,"units":18,"revenue":245},
				{"region":"East","orders":2,"units":9,"revenue":119.99},
				{"region":"South","orders":3,"units":20,"revenue":107}],
				"reps":[{"rep":"Hopper, Grace","revenue":129.99,"topProduct":"Gizmo"},
				{"rep":"Kernighan, Brian","revenue":107,"topProduct":"Gadget"},
				{"rep":"Lovelace, Ada","revenue":235,"topProduct":"Gizmo"}]}`,
		},
		{
			// SFO holds 3 keyboards and 5 monitors. The headset has an empty warehouse list
			// and no attributes. Speakers has no products.
			"documents/json-transformation/main.fql", nil,
			`{"source":{"request":"r-7f3a","store":"Corner Electronics"},
				"products":[
				{"sku":"KB-01","name":"Keyboard","path":"Computers / Peripherals","price":49,"stock":15,"attributes":{"layout":"US","wireless":true}},
				{"sku":"MS-02","name":"Mouse","path":"Computers / Peripherals","price":25,"stock":0,"attributes":{}},
				{"sku":"MN-03","name":"Monitor","path":"Computers / Displays","price":199.99,"stock":7,"attributes":{"size":27}},
				{"sku":"HD-05","name":"Headset","path":"Audio / Headphones","price":79,"stock":0,"attributes":{}}],
				"bySku":{"KB-01":{"name":"Keyboard","price":49},"MS-02":{"name":"Mouse","price":25},
				"MN-03":{"name":"Monitor","price":199.99},"HD-05":{"name":"Headset","price":79}},
				"warehouses":[{"code":"AUS","units":2,"skus":["MN-03"]},{"code":"NYC","units":12,"skus":["KB-01"]},
				{"code":"SFO","units":8,"skus":["KB-01","MN-03"]}],
				"outOfStock":["MS-02","HD-05"],"emptyCategories":["Speakers"]}`,
		},
		{
			// web omits replicas (default 1). The search service selects no deployment.
			"documents/yaml-config/main.fql", nil,
			`{"documents":5,"deployments":[
				{"name":"catalog","team":"commerce","replicas":3,"images":[{"container":"app","tag":"1.8.2"}],
				"ports":[8080],"env":["DB_HOST","LOG_LEVEL"]},
				{"name":"checkout","team":"commerce","replicas":1,
				"images":[{"container":"app","tag":"latest"},{"container":"metrics","tag":"0.4.0"}],
				"ports":[8081,9090,9100],"env":["PAYMENT_URL"]},
				{"name":"web","team":"storefront","replicas":1,"images":[{"container":"nginx","tag":"1.27"}],"ports":[80],"env":[]}],
				"findings":{"latestTags":["registry.example.com/checkout:latest"],
				"missingLimits":["checkout/app","web/nginx"],"singleReplica":["checkout","web"],
				"brokenServices":[{"service":"search","reason":"no deployment"}]},
				"teams":["commerce","storefront"]}`,
		},
		{
			"documents/toml-manifest/main.fql", nil,
			`[{"manifest":"Cargo.toml","name":"ledger","version":"2.3.0","license":"MIT OR Apache-2.0",
				"dependencies":[
				{"name":"cc","kind":"build","source":"registry","version":"1.0","features":[],"optional":false},
				{"name":"insta","kind":"dev","source":"registry","version":"1.39","features":[],"optional":false},
				{"name":"tempfile","kind":"dev","source":"registry","version":"3","features":[],"optional":false},
				{"name":"anyhow","kind":"normal","source":"registry","version":"1.0","features":[],"optional":false},
				{"name":"chrono","kind":"normal","source":"registry","version":"0.4","features":["clock"],"optional":false},
				{"name":"clap","kind":"normal","source":"registry","version":"4.5","features":["derive","env"],"optional":false},
				{"name":"ledger-core","kind":"normal","source":"path","version":null,"features":[],"optional":false},
				{"name":"rust_decimal","kind":"normal","source":"git","version":"1.35.0","features":[],"optional":false},
				{"name":"serde","kind":"normal","source":"registry","version":"1","features":["derive"],"optional":true}],
				"features":{"default":["json"],"json":["dep:serde"]}},
				{"manifest":"pyproject.toml","name":"ledger-reports","version":"0.9.1","license":"MIT","python":">=3.10",
				"dependencies":[
				{"name":"pytest","group":"dev","extras":[],"version":">=8","marker":null},
				{"name":"ruff","group":"dev","extras":[],"version":"==0.5.0","marker":null},
				{"name":"httpx","group":"main","extras":["http2"],"version":">=0.27,<1.0","marker":null},
				{"name":"jinja2","group":"main","extras":[],"version":"~=3.1","marker":null},
				{"name":"pandas","group":"main","extras":[],"version":">=2.2","marker":null},
				{"name":"tomli","group":"main","extras":[],"version":null,"marker":"python_version < '3.11'"},
				{"name":"weasyprint","group":"pdf","extras":[],"version":">=62","marker":null}]}]`,
		},
		{
			// 1 catalog + 3 books + 3 titles + 3 authors + 5 author + 2 published + 3 price
			// + 2 tags + 3 tag + 1 summary = 26 elements. catalog/book/authors/author is depth 3.
			"documents/xml-processing/main.fql", nil,
			`{"publisher":"Analytical Press","books":[
				{"id":"b1","language":"en","title":"Notes on the Analytical Engine","authors":["Ada Lovelace"],"editors":[],
				"published":1843,"price":{"amount":12.5,"currency":"GBP"},"tags":["computing","history"],
				"summary":"Includes the first published <algorithm> & commentary."},
				{"id":"b2","language":"en","title":"The C Programming Language","authors":["Brian Kernighan","Dennis Ritchie"],
				"editors":[],"published":1978,"price":{"amount":45,"currency":"USD"},"tags":["programming"],"summary":null},
				{"id":"b3","language":"de","title":"Rechnende Maschinen","authors":["Konrad Zuse"],"editors":["Unknown"],
				"published":null,"price":{"amount":null,"currency":"EUR"},"tags":[],"summary":null}],
				"structure":{"elements":26,"maxDepth":3,"counts":[
				{"element":"author","count":5},{"element":"authors","count":3},{"element":"book","count":3},
				{"element":"price","count":3},{"element":"tag","count":3},{"element":"title","count":3},
				{"element":"published","count":2},{"element":"tags","count":2},
				{"element":"catalog","count":1},{"element":"summary","count":1}]},
				"index":"<index count=\"3\"><entry id=\"b1\">Notes on the Analytical Engine</entry><entry id=\"b2\">The C Programming Language</entry><entry id=\"b3\">Rechnende Maschinen</entry></index>"}`,
		},
		{
			// Cloud 3800.50+4100+4600.25=12500.75 of 12000 (104%). Ads 3000+6000 of 8000 (112.5%).
			// Office 2999.99 of 3000 (99.9997%). Travel 450 has no budget line.
			// Months: 3800.50+1200 | 4100+3000+2999.99 | 4600.25+6000+1500+450.
			"documents/excel-analytics/main.fql", nil,
			`{"sheets":["Budget","Actuals"],"lines":[
				{"department":"Engineering","category":"Cloud","budget":12000,"actual":12500.75,"remaining":-500.75,"usedPercent":104,"status":"over"},
				{"department":"Engineering","category":"Software","budget":4000,"actual":1200,"remaining":2800,"usedPercent":30,"status":"within"},
				{"department":"Marketing","category":"Ads","budget":8000,"actual":9000,"remaining":-1000,"usedPercent":113,"status":"over"},
				{"department":"Marketing","category":"Events","budget":5000,"actual":1500,"remaining":3500,"usedPercent":30,"status":"within"},
				{"department":"Operations","category":"Office","budget":3000,"actual":2999.99,"remaining":0.01,"usedPercent":100,"status":"within"}],
				"unbudgeted":[{"department":"Operations","category":"Travel","amount":450,"note":"not budgeted"}],
				"byMonth":[{"month":"2024-01","spent":5000.5},{"month":"2024-02","spent":10099.99},{"month":"2024-03","spent":12550.25}],
				"totals":{"computed":27650.74,"reported":27650.74,"matches":true}}`,
		},
		{
			// 25.00+30.00+99.99=154.99. Tax 20% is 30.998, printed as 31.00. 154.99+31.00=185.99.
			"documents/pdf-extraction/main.fql", nil,
			`{"pages":2,"invoice":"INV-2024-0042","date":"2024-05-14","customer":"Globex Corporation",
				"items":[{"page":1,"item":"Widget","quantity":10,"unitPrice":2.5,"amount":25},
				{"page":1,"item":"Gadget","quantity":3,"unitPrice":10,"amount":30},
				{"page":2,"item":"Gizmo","quantity":1,"unitPrice":99.99,"amount":99.99}],
				"totals":{"subtotal":154.99,"tax":31,"total":185.99},
				"checks":{"linesMatchSubtotal":true,"quantitiesMatchAmounts":true,"taxMatchesRate":true,"totalMatches":true}}`,
		},
		{
			// zipfile: 8 entries, 5 files, 365 bytes, 279 compressed. tarfile: 7 entries, 353 bytes.
			// The tarball lacks config/extra.yaml. The manifest lists LICENSE and a 24-byte default.yaml (23 bytes).
			"documents/archive-inventory/main.fql", nil,
			`{"release":"tool 1.4.0","archives":[
				{"file":"release.zip","format":"zip","entries":8,"files":5,"directories":3,"bytes":365,"compressedBytes":279,"executables":["release/bin/tool"]},
				{"file":"release.tar.gz","format":"tar.gz","entries":7,"files":4,"directories":3,"bytes":353,"compressedBytes":null,"executables":["release/bin/tool"]}],
				"onlyInZip":["release/config/extra.yaml"],"onlyInTar":[],"sizeMismatches":[],
				"manifest":{"listed":4,"missing":["release/LICENSE"],
				"wrongSize":[{"path":"release/config/default.yaml","listed":24,"actual":23}],
				"unlisted":["release/config/extra.yaml"]},
				"timestamps":["2024-05-01T12:00:00Z"]}`,
		},
	})
}

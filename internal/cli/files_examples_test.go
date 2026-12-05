package cli

import "testing"

// Sizes come from `wc -c` and hashes from `shasum -a 256` over the committed
// fixtures, not from Ferret. The fixtures use LF line endings (.gitattributes).

func TestFilesExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// 13 readable files: 55+99+99+0+22+22+50+50+0+39+66+60+94 = 656 bytes in 7 directories.
			// src/removed.js does not exist and ../../../go.mod is outside the script's directory.
			"files/inventory.fql", nil,
			`{"files":[
				{"path":"README.md","dir":".","name":"README.md","ext":".md","depth":0,"bytes":55},
				{"path":"assets/logo-old.svg","dir":"assets","name":"logo-old.svg","ext":".svg","depth":1,"bytes":99},
				{"path":"assets/logo.svg","dir":"assets","name":"logo.svg","ext":".svg","depth":1,"bytes":99},
				{"path":"assets/placeholder.txt","dir":"assets","name":"placeholder.txt","ext":".txt","depth":1,"bytes":0},
				{"path":"data/backup/users.csv","dir":"data/backup","name":"users.csv","ext":".csv","depth":2,"bytes":22},
				{"path":"data/users.csv","dir":"data","name":"users.csv","ext":".csv","depth":1,"bytes":22},
				{"path":"docs/guide-copy.md","dir":"docs","name":"guide-copy.md","ext":".md","depth":1,"bytes":50},
				{"path":"docs/guide.md","dir":"docs","name":"guide.md","ext":".md","depth":1,"bytes":50},
				{"path":"notes.txt","dir":".","name":"notes.txt","ext":".txt","depth":0,"bytes":0},
				{"path":"scripts/build.sh","dir":"scripts","name":"build.sh","ext":".sh","depth":1,"bytes":39},
				{"path":"src/app.js","dir":"src","name":"app.js","ext":".js","depth":1,"bytes":66},
				{"path":"src/util.js","dir":"src","name":"util.js","ext":".js","depth":1,"bytes":60},
				{"path":"src/util.test.js","dir":"src","name":"util.test.js","ext":".js","depth":1,"bytes":94}],
				"unreadable":["src/removed.js","../../../go.mod"],
				"summary":{"files":13,"bytes":656,"directories":7,"emptyFiles":2}}`,
		},
		{
			// Medium (64 bytes or more): app.js 66, util.test.js 94 and both logos (99).
			"files/classification.fql", nil,
			`{"byKind":[
				{"kind":"image","files":2,"bytes":198,"paths":["assets/logo-old.svg","assets/logo.svg"]},
				{"kind":"documentation","files":3,"bytes":155,"paths":["README.md","docs/guide-copy.md","docs/guide.md"]},
				{"kind":"source","files":2,"bytes":126,"paths":["src/app.js","src/util.js"]},
				{"kind":"test","files":1,"bytes":94,"paths":["src/util.test.js"]},
				{"kind":"data","files":2,"bytes":44,"paths":["data/backup/users.csv","data/users.csv"]},
				{"kind":"script","files":1,"bytes":39,"paths":["scripts/build.sh"]},
				{"kind":"text","files":2,"bytes":0,"paths":["assets/placeholder.txt","notes.txt"]}],
				"bySize":[{"size":"empty","files":2},{"size":"medium","files":4},{"size":"small","files":7}]}`,
		},
		{
			// Three pairs share a SHA-256. Wasted bytes: 99+50+22 = 171.
			"files/duplicates.fql", nil,
			`{"scanned":13,"groups":[
				{"sha256":"96686f02fad4","bytes":99,"keep":"assets/logo.svg","remove":["assets/logo-old.svg"],"wastedBytes":99},
				{"sha256":"87bd2c17e966","bytes":50,"keep":"docs/guide.md","remove":["docs/guide-copy.md"],"wastedBytes":50},
				{"sha256":"5a9f1ba2f75a","bytes":22,"keep":"data/users.csv","remove":["data/backup/users.csv"],"wastedBytes":22}],
				"wastedBytes":171,"emptyFiles":["assets/placeholder.txt","notes.txt"]}`,
		},
		{
			"files/config-merge/main.fql", []string{"--param", "env=production", "--param", `overrides={"service":{"timeout":"10s"}}`},
			`{"config":{
				"service":{"name":"catalog","port":80,"timeout":"10s"},
				"database":{"host":"db.internal","port":5432,"pool":{"min":2,"max":50}},
				"logging":{"level":"warn","format":"json"},
				"features":["search"]},
				"origins":{
				"database.host":"env/production.toml","database.pool.max":"env/production.toml",
				"database.pool.min":"defaults.yaml","database.port":"defaults.yaml",
				"features":"overrides.json","logging.format":"overrides.json","logging.level":"env/production.toml",
				"service.name":"defaults.yaml","service.port":"env/production.toml","service.timeout":"--param overrides"}}`,
		},
		{
			// Staging changes only the database host and log level. Empty overrides change nothing.
			"files/config-merge/main.fql", []string{"--param", "env=staging", "--param", "overrides={}"},
			`{"config":{
				"service":{"name":"catalog","port":8080,"timeout":"5s"},
				"database":{"host":"db.staging","port":5432,"pool":{"min":2,"max":10}},
				"logging":{"level":"debug","format":"json"},
				"features":["search"]},
				"origins":{
				"database.host":"env/staging.toml","database.pool.max":"defaults.yaml",
				"database.pool.min":"defaults.yaml","database.port":"defaults.yaml",
				"features":"overrides.json","logging.format":"overrides.json","logging.level":"env/staging.toml",
				"service.name":"defaults.yaml","service.port":"defaults.yaml","service.timeout":"defaults.yaml"}}`,
		},
		{
			"files/config-validation/main.fql", []string{"--param", "file=valid.yaml"},
			`{"file":"valid.yaml","valid":true,"errors":[]}`,
		},
		{
			// The port is quoted, so it is a string. The second feature is a number.
			"files/config-validation/main.fql", []string{"--param", "file=invalid.yaml"},
			`{"file":"invalid.yaml","valid":false,"errors":[
				{"path":"service.name","rule":"pattern","actual":"Catalog API"},
				{"path":"service.port","rule":"type","actual":"8080"},
				{"path":"service.replicas","rule":"maximum","actual":50},
				{"path":"database.url","rule":"required","actual":null},
				{"path":"logging.level","rule":"oneOf","actual":"verbose"},
				{"path":"features[1]","rule":"type","actual":42}]}`,
		},
		{
			// An unclosed flow sequence is not valid YAML.
			"files/config-validation/main.fql", []string{"--param", "file=broken.yaml"},
			`{"file":"broken.yaml","valid":false,"errors":[{"path":"","rule":"parse","actual":null}]}`,
		},
		{
			// Lines per file (awk): README 4, package.json 8, index.ts 4, api.ts 9, Cargo.toml 12,
			// main.rs 9, go.mod 8, main.go 7, setup.md 4. Total 65.
			"files/project-analyzer/main.fql", nil,
			`{"summary":{"files":9,"lines":65,"todos":3,"dependencies":10},
				"languages":[{"language":"Go","files":2,"lines":15},{"language":"TypeScript","files":2,"lines":13},
				{"language":"TOML","files":1,"lines":12},{"language":"Rust","files":1,"lines":9},
				{"language":"JSON","files":1,"lines":8},{"language":"Markdown","files":2,"lines":8}],
				"todos":[
				{"file":"service/src/main.rs","line":5,"kind":"TODO","text":"read the port from the environment"},
				{"file":"web/api.ts","line":7,"kind":"FIXME","text":"handle HTTP errors"},
				{"file":"web/index.ts","line":3,"kind":"TODO","text":"render a table instead of logging"}],
				"manifests":[
				{"ecosystem":"npm","manifest":"package.json","name":"inventory-web","version":"0.4.0","dependencies":[
				{"name":"react","version":"^18.3.1","scope":"runtime"},{"name":"zod","version":"^3.23.8","scope":"runtime"},
				{"name":"typescript","version":"~5.4.5","scope":"dev"},{"name":"vitest","version":"^1.6.0","scope":"dev"}]},
				{"ecosystem":"cargo","manifest":"service/Cargo.toml","name":"inventory-service","version":"0.2.1","dependencies":[
				{"name":"axum","version":"0.7","scope":"runtime"},{"name":"serde","version":"1.0","scope":"runtime"},
				{"name":"tokio","version":"1","scope":"runtime"},{"name":"reqwest","version":"0.12","scope":"dev"}]},
				{"ecosystem":"go","manifest":"tools/go.mod","name":"example.com/inventory/tools","version":"go1.22","dependencies":[
				{"name":"github.com/spf13/cobra","version":"v1.8.0","scope":"runtime"},
				{"name":"golang.org/x/sync","version":"v0.7.0","scope":"indirect"}]}]}`,
		},
	})
}

func TestFilesFailures(t *testing.T) {
	runFailingExamples(t, []failingExampleCase{
		{"files/config-validation/main.fql", []string{"--param", "file=absent.yaml"}, []string{"absent.yaml", "no such file"}},
		{"files/config-merge/main.fql", []string{"--param", "env=qa", "--param", "overrides={}"}, []string{"env/qa.toml", "no such file"}},
	})
}

package cli

import "testing"

// The expected values below are derived by hand from each example's data, not
// copied from runner output. Comments show the arithmetic where it matters.

func TestBasicsExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// Lines: 450*3=1350, 199*4=796, 1299*1=1299. Subtotal 3445.
			// Tax: 3445*8/100=275.6, rounded to 276. Total 3721.
			"basics/shopping-cart.fql", []string{"--param", "taxPercent=8"},
			`{"lines":[{"sku":"notebook","quantity":3,"lineTotal":1350},
				{"sku":"pen","quantity":4,"lineTotal":796},
				{"sku":"bag","quantity":1,"lineTotal":1299}],
				"itemCount":8,"subtotal":3445,"tax":276,"total":3721}`,
		},
		{
			// Gold with 4 years gives 15. Twelve orders add a volume bonus of 2.
			"basics/pattern-matching.fql", []string{"--param", `customer={"name":"Ada","tier":"gold","years":4,"orders":12}`},
			`{"name":"Ada","discountPercent":17,"label":"premium discount","freeShipping":true}`,
		},
		{
			// No tier arm and no bonus select the literal 0 arm.
			"basics/pattern-matching.fql", []string{"--param", `customer={"name":"Lin","tier":"bronze","years":1,"orders":3}`},
			`{"name":"Lin","discountPercent":0,"label":"standard pricing","freeShipping":false}`,
		},
		{
			// false is kept by ??, and merge_deep keeps the nested sms default.
			"basics/defaults.fql", []string{"--param", `overrides={"theme":"dark","notifications":{"email":false}}`},
			`{"pageSize":20,"firstShortcut":"ctrl+k","emailEnabled":false,
				"settings":{"theme":"dark","language":"en","pageSize":20,"notifications":{"email":false,"sms":false}},
				"missing":null}`,
		},
		{
			// withVat(100)=120. discounted(200,10)=180. An 80% discount is capped at 50%, giving 100.
			// final=withVat(180)=216. 50*0.75=37.5 then *1.2=45. 120*0.75=90 then *1.2=108.
			"basics/functions.fql", nil,
			`{"vat":120,"discounted":180,"capped":100,"final":216,"prices":[45,108]}`,
		},
		{
			// Six employees in four levels, from Grace down to Ken.
			"basics/recursion.fql", nil,
			`{"headcount":6,"depth":4,"chainToKen":["Grace","Alan","Linus","Ken"],
				"directory":[{"name":"Grace","title":"CEO","level":0},
				{"name":"Alan","title":"CTO","level":1},
				{"name":"Ada","title":"Engineer","level":2},
				{"name":"Linus","title":"Engineering Manager","level":2},
				{"name":"Ken","title":"Engineer","level":3},
				{"name":"Barbara","title":"CFO","level":1}]}`,
		},
		{
			// a: 120/4=30. b: division by zero. c: "n/a" is not a number. d: 45/5=9.
			"basics/error-handling.fql", nil,
			`{"results":[{"sensor":"a","total":120,"average":30},
				{"sensor":"b","total":96,"average":null},
				{"sensor":"c","total":null,"average":null},
				{"sensor":"d","total":45,"average":9}],
				"validCount":2,"strictAverages":null,"lenientTotal":39}`,
		},
		{
			// Stock 30: -6=24, -9=15, -4=11, ships 11 of 13 so 0 and +25=25,
			// -7=18, -8=10 and +25=35, -5=30. Next week: 30<60 orders 25, 55<60 orders 50, 80 is enough.
			"basics/mutable-state.fql", nil,
			`{"ledger":[{"day":1,"demand":6,"shipped":6,"unmet":0,"closingStock":24},
				{"day":2,"demand":9,"shipped":9,"unmet":0,"closingStock":15},
				{"day":3,"demand":4,"shipped":4,"unmet":0,"closingStock":11},
				{"day":4,"demand":13,"shipped":11,"unmet":2,"closingStock":25},
				{"day":5,"demand":7,"shipped":7,"unmet":0,"closingStock":18},
				{"day":6,"demand":8,"shipped":8,"unmet":0,"closingStock":35},
				{"day":7,"demand":5,"shipped":5,"unmet":0,"closingStock":30}],
				"restocks":2,"closingStock":30,"unmetDemand":2,"nextWeekOrders":[25,50],"projectedStock":80}`,
		},
	})
}

func TestCollectionsExamples(t *testing.T) {
	runExamples(t, []exampleCase{
		{
			// Averages: Ada 275/3, Dana 275/3, Chen 81, Eli 63, Brian 164/3 (fails).
			// Ada and Dana tie at 91.67 and are ordered by name.
			"collections/student-grades.fql", []string{"--param", "passMark=60"},
			`[{"rank":1,"name":"Ada","average":92,"best":95,"grade":"A"},
				{"rank":2,"name":"Dana","average":92,"best":95,"grade":"A"},
				{"rank":3,"name":"Chen","average":81,"best":85,"grade":"B"},
				{"rank":4,"name":"Eli","average":63,"best":70,"grade":"D"}]`,
		},
		{
			// 45*1, 180*2, 20*3, 180*1. Ada spends 45+60+180=285. Chen has no orders.
			"collections/customer-orders.fql", nil,
			`{"orderLines":[{"order":101,"customer":"Ada","product":"Keyboard","amount":45},
				{"order":102,"customer":"Brian","product":"Monitor","amount":360},
				{"order":103,"customer":"Ada","product":"Mouse","amount":60},
				{"order":104,"customer":"Ada","product":"Monitor","amount":180}],
				"summaries":[{"customer":"Ada","city":"London","orders":3,"spent":285},
				{"customer":"Brian","city":"Paris","orders":1,"spent":360},
				{"customer":"Chen","city":"London","orders":0,"spent":0}]}`,
		},
		{
			// North 48+15+24=87, South 32+50+12=94, East 12. Total 193.
			// Shares: 9400/193=48.7 rounds to 49, 8700/193=45.1 to 45, 1200/193=6.2 to 6.
			"collections/sales-report.fql", nil,
			`{"totals":{"units":48,"revenue":193,"orders":7},
				"regions":[
				{"region":"South","orders":3,"revenue":94,"sharePercent":49,"topProduct":"Juice",
				"products":[{"product":"Juice","units":10,"revenue":50},{"product":"Coffee","units":8,"revenue":32},{"product":"Tea","units":4,"revenue":12}]},
				{"region":"North","orders":3,"revenue":87,"sharePercent":45,"topProduct":"Coffee",
				"products":[{"product":"Coffee","units":18,"revenue":72},{"product":"Tea","units":5,"revenue":15}]},
				{"region":"East","orders":1,"revenue":12,"sharePercent":6,"topProduct":"Coffee",
				"products":[{"product":"Coffee","units":3,"revenue":12}]}],
				"productReach":[{"product":"Coffee","regions":3},{"product":"Tea","regions":2},{"product":"Juice","regions":1}]}`,
		},
		{
			// Prices descending: 399, 149, 129 | 89, 59, 35 | 25, 19. Eight items make 3 pages.
			"collections/product-catalog.fql", []string{"--param", "page=2", "--param", "pageSize=3"},
			`{"categories":["Accessories","Furniture","Lighting"],"page":2,"pageSize":3,"totalPages":3,
				"items":[{"sku":"p06","name":"Floor lamp","price":89},
				{"sku":"p03","name":"Monitor arm","price":59},
				{"sku":"p01","name":"Desk lamp","price":35}]}`,
		},
		{
			// The last page is partial.
			"collections/product-catalog.fql", []string{"--param", "page=3", "--param", "pageSize=3"},
			`{"categories":["Accessories","Furniture","Lighting"],"page":3,"pageSize":3,"totalPages":3,
				"items":[{"sku":"p08","name":"Desk mat","price":25},{"sku":"p05","name":"Cable tray","price":19}]}`,
		},
		{
			"collections/normalization.fql", nil,
			`{"customers":[{"name":"Ada Lovelace","email":"ada@example.com","orderCount":2},
				{"name":"Brian Kernighan","email":"brian@example.com","orderCount":1},
				{"name":"Chen Wei","email":"chen@example.com","orderCount":0}],
				"lineItems":[{"email":"ada@example.com","orderId":"A-1","sku":"KB","quantity":1},
				{"email":"ada@example.com","orderId":"A-1","sku":"MS","quantity":2},
				{"email":"ada@example.com","orderId":"A-2","sku":"MN","quantity":1},
				{"email":"brian@example.com","orderId":"B-1","sku":"KB","quantity":3}],
				"itemsByOrder":{"A-1":["KB","MS"],"A-2":["MN"],"B-1":["KB"]},
				"skus":["KB","MN","MS"]}`,
		},
		{
			// "an" appears in Alan, Joan, Manager, and Mathematician. Joan's phone is unlisted.
			"collections/employee-directory.fql", []string{"--param", "search=an"},
			`{"search":"an","matches":4,"departments":[
				{"department":"Engineering","count":1,"members":[{"name":"Grace Hopper","title":"Engineering Manager","reachable":true}]},
				{"department":"Research","count":3,"members":[
				{"name":"Alan Turing","title":"Scientist","reachable":true},
				{"name":"Joan Clarke","title":"Analyst","reachable":false},
				{"name":"Katherine Johnson","title":"Mathematician","reachable":true}]}]}`,
		},
		{
			// Matching ignores the case of the search text.
			"collections/employee-directory.fql", []string{"--param", "search=ENGINEER"},
			`{"search":"ENGINEER","matches":3,"departments":[
				{"department":"Engineering","count":2,"members":[
				{"name":"Ada Lovelace","title":"Principal Engineer","reachable":true},
				{"name":"Grace Hopper","title":"Engineering Manager","reachable":true}]},
				{"department":"Platform","count":1,"members":[{"name":"Dennis Ritchie","title":"Engineer","reachable":true}]}]}`,
		},
		{
			// [1 2 3; 4 5 6] x [7 8; 9 10; 11 12]:
			// 7+18+33=58, 8+20+36=64, 28+45+66=139, 32+50+72=154.
			"collections/matrix.fql", nil,
			`{"size":[2,3],"transposed":[[1,4],[2,5],[3,6]],"product":[[58,64],[139,154]],
				"rowSums":[6,15],"columnSums":[5,7,9],
				"cells":[{"row":0,"column":1,"value":2},{"row":1,"column":0,"value":4},{"row":1,"column":2,"value":6}],
				"identity":[[1,0,0],[0,1,0],[0,0,1]]}`,
		},
	})
}

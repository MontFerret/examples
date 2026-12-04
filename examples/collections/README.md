# Collections

These examples use declarative `for` queries to filter, join, group and
reshape data. Start with [data/filter.fql](../data/filter.fql) and
[data/group.fql](../data/group.fql), then continue in this order. Build with
`make build` and run the commands from the repository root.

Background reading: [For Loops](https://ferretlang.org/docs/language/control-flow/for/)
and [Collections](https://ferretlang.org/docs/standard-library/collections/).
A `for` used as a value, for example in a `let` or as an argument, must be
wrapped in parentheses.

## 1. Student grades

[student-grades.fql](student-grades.fql) computes averages, filters by a pass
mark, sorts by two keys, and uses the loop counter (`for student, index in`)
to assign ranks. Ada and Dana tie, and their names break the tie.

```sh
./bin/ferret-examples run examples/collections/student-grades.fql --param passMark=60
```

Expected output: `[{"rank":1,"name":"Ada","average":92,"best":95,"grade":"A"},{"rank":2,"name":"Dana","average":92,"best":95,"grade":"A"},{"rank":3,"name":"Chen","average":81,"best":85,"grade":"B"},{"rank":4,"name":"Eli","average":63,"best":70,"grade":"D"}]`

## 2. Customer orders

[customer-orders.fql](customer-orders.fql) joins customers, orders and
products with nested `for` and `filter`. A correlated subquery then keeps
customers who have no orders, like a left join.

```sh
./bin/ferret-examples run examples/collections/customer-orders.fql
```

Expected output (abbreviated): `{"orderLines":[{"order":101,"customer":"Ada","product":"Keyboard","amount":45},…],"summaries":[{"customer":"Ada","city":"London","orders":3,"spent":285},{"customer":"Brian","city":"Paris","orders":1,"spent":360},{"customer":"Chen","city":"London","orders":0,"spent":0}]}`

## 3. Sales report

[sales-report.fql](sales-report.fql) builds a two-level report. It produces
an ungrouped `collect aggregate` summary, groups by region with `into`, runs a
nested `collect` with several aggregates per product, computes revenue shares,
and counts groups with `with count into`.

```sh
./bin/ferret-examples run examples/collections/sales-report.fql
```

Expected output (abbreviated): `{"totals":{"units":48,"revenue":193,"orders":7},"regions":[{"region":"South","orders":3,"revenue":94,"sharePercent":49,…},…],"productReach":[{"product":"Coffee","regions":3},{"product":"Tea","regions":2},{"product":"Juice","regions":1}]}`

## 4. Product catalog

[product-catalog.fql](product-catalog.fql) lists categories with
`return distinct` and pages through products with `sort` and
`limit offset, count`. `limit` accepts values, variables and parameters, so the
example computes the offset first.

```sh
./bin/ferret-examples run examples/collections/product-catalog.fql --param page=2 --param pageSize=3
```

Expected output: `{"categories":["Accessories","Furniture","Lighting"],"page":2,"pageSize":3,"totalPages":3,"items":[{"sku":"p06","name":"Floor lamp","price":89},{"sku":"p03","name":"Monitor arm","price":59},{"sku":"p01","name":"Desk lamp","price":35}]}`

## 5. Data normalization

[normalization.fql](normalization.fql) cleans inconsistent strings, flattens
customer, order and item records into one row per item with nested iteration,
and reshapes data into an object with `object::from_entries`.

```sh
./bin/ferret-examples run examples/collections/normalization.fql
```

Expected output (abbreviated): `{"customers":[…],"lineItems":[…],"itemsByOrder":{"A-1":["KB","MS"],"A-2":["MN"],"B-1":["KB"]},"skus":["KB","MN","MS"]}`

Docs: [Strings](https://ferretlang.org/docs/standard-library/strings/) ·
[Arrays](https://ferretlang.org/docs/standard-library/arrays/) ·
[Objects](https://ferretlang.org/docs/standard-library/objects/)

## 6. Employee directory

[employee-directory.fql](employee-directory.fql) searches names and titles
with `like` and groups the matches by department with `collect … into`. It
also validates phone numbers with the `=~` regular-expression operator. `like`
uses glob syntax: `*` matches any sequence and `?` matches one character.

```sh
./bin/ferret-examples run examples/collections/employee-directory.fql --param search=an
```

Expected output (abbreviated): `{"search":"an","matches":4,"departments":[{"department":"Engineering","count":1,…},{"department":"Research","count":3,…}]}`

Docs: [Operators](https://ferretlang.org/docs/language/operators/) ·
[Strings](https://ferretlang.org/docs/standard-library/strings/)

## 7. Matrix transformation

[matrix.fql](matrix.fql) transposes and multiplies matrices with nested loops
and loop counters. It also builds an identity matrix from inclusive ranges.

```sh
./bin/ferret-examples run examples/collections/matrix.fql
```

Expected output: `{"size":[2,3],"transposed":[[1,4],[2,5],[3,6]],"product":[[58,64],[139,154]],"rowSums":[6,15],"columnSums":[5,7,9],"cells":[{"row":0,"column":1,"value":2},{"row":1,"column":0,"value":4},{"row":1,"column":2,"value":6}],"identity":[[1,0,0],[0,1,0],[0,0,1]]}`

Docs: [Range operator](https://ferretlang.org/docs/language/operators/range/)

## Known Core issues

These examples target Ferret Core `v2.0.0-alpha.64`. Several equally idiomatic
forms are avoided until upstream fixes land:

- [MontFerret/ferret#1150](https://github.com/MontFerret/ferret/issues/1150):
  in nested loops, a `sort` after an inner `filter` that rejects rows never
  terminates. The join example sorts on the outer loop.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  a grouped `collect` in a subquery overwrites the `let` it iterates. This is
  fixed on Core `main` but not released. The sales report groups `sales` only
  once and counts each region's rows before grouping them again.
- [MontFerret/ferret#1156](https://github.com/MontFerret/ferret/issues/1156):
  reserved words such as `@query` can't be used as parameter names. The
  directory example uses `@search`.
- [MontFerret/ferret#1157](https://github.com/MontFerret/ferret/issues/1157):
  range bounds can't be parenthesized expressions such as `0..(n - 1)`. The
  matrix example binds the bound with `let` first.
- [MontFerret/ferret#1158](https://github.com/MontFerret/ferret/issues/1158):
  `limit` rejects expressions such as `(page - 1) * pageSize`. The catalog
  example computes the offset first.

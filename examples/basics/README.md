# Basics

These examples introduce FQL expressions, one feature at a time. Read them in
order. Build the runner first with `make build`, then run each command from
the repository root. Each run prints one JSON value on stdout.

Background reading: [Language overview](https://ferretlang.org/docs/language/)
and [Values and Types](https://ferretlang.org/docs/language/types/).

## 1. Hello and parameters

[hello.fql](hello.fql) returns a single value. [parameters.fql](parameters.fql)
reads a bind parameter.

```sh
./bin/ferret-examples run examples/basics/hello.fql
./bin/ferret-examples run examples/basics/parameters.fql --param name=Ada
```

Docs: [Bind Parameters](https://ferretlang.org/docs/language/parameters/)

## 2. Shopping cart

[shopping-cart.fql](shopping-cart.fql) projects cart items into priced lines
and totals them with a tax rate supplied as a parameter. It covers `let`
bindings, objects and arrays, arithmetic, `[*]` expansion and `math::` functions.
Prices are integer cents, which keeps the arithmetic exact.

```sh
./bin/ferret-examples run examples/basics/shopping-cart.fql --param taxPercent=8
```

Expected output (abbreviated): `{"lines":[…],"itemCount":8,"subtotal":3445,"tax":276,"total":3721}`

Docs: [Variables](https://ferretlang.org/docs/language/variables/) ·
[Arithmetic operators](https://ferretlang.org/docs/language/operators/arithmetic/) ·
[Math](https://ferretlang.org/docs/standard-library/math/)

## 3. Customer discount

[pattern-matching.fql](pattern-matching.fql) chooses a discount with `match`.
It shows object patterns that bind fields, `when` guards, guard-only `match`,
literal arms, the required `_` default arm, and the ternary operator.

```sh
./bin/ferret-examples run examples/basics/pattern-matching.fql \
  --param 'customer={"name":"Ada","tier":"gold","years":4,"orders":12}'
```

Expected output: `{"name":"Ada","discountPercent":17,"label":"premium discount","freeShipping":true}`

Docs: [Match Expressions](https://ferretlang.org/docs/language/control-flow/match/)

## 4. Configuration defaults

[defaults.fql](defaults.fql) merges optional overrides into defaults. A
missing property reads as `none`. Optional chaining (`?.`, `?.[0]`) stops at
`none`, and `??` falls back only for `none`, so it keeps `false`, `0` and `""`.

```sh
./bin/ferret-examples run examples/basics/defaults.fql \
  --param 'overrides={"theme":"dark","notifications":{"email":false}}'
```

Expected output: `{"pageSize":20,"firstShortcut":"ctrl+k","emailEnabled":false,"settings":{"theme":"dark","language":"en","pageSize":20,"notifications":{"email":false,"sms":false}},"missing":null}`

Docs: [none-coalescing operator](https://ferretlang.org/docs/language/operators/coalescing/) ·
[Operators](https://ferretlang.org/docs/language/operators/) ·
[Objects](https://ferretlang.org/docs/standard-library/objects/)

## 5. Reusable calculations

[functions.fql](functions.fql) defines arrow and block functions, nests a
helper inside a block function, reads an enclosing `let`, and composes small
functions into larger ones.

```sh
./bin/ferret-examples run examples/basics/functions.fql
```

Expected output: `{"vat":120,"discounted":180,"capped":100,"final":216,"prices":[45,108]}`

Docs: [User-defined functions](https://ferretlang.org/docs/language/functions/user-defined/)

## 6. Organization hierarchy

[recursion.fql](recursion.fql) walks a nested org chart with recursive
functions. It counts employees, measures depth, finds a management chain, and
flattens the tree into rows. A `for` used as a function argument is wrapped in
parentheses.

```sh
./bin/ferret-examples run examples/basics/recursion.fql
```

Expected output (abbreviated): `{"headcount":6,"depth":4,"chainToKen":["Grace","Alan","Linus","Ken"],"directory":[…]}`

Docs: [User-defined functions](https://ferretlang.org/docs/language/functions/user-defined/) ·
[Arrays](https://ferretlang.org/docs/standard-library/arrays/)

## 7. Fault-tolerant calculations

[error-handling.fql](error-handling.fql) keeps going past invalid sensor
readings. Postfix `?` turns a failed call into `none`, and `on error return`
supplies a fallback for a call or for a whole subquery.

```sh
./bin/ferret-examples run examples/basics/error-handling.fql
```

Expected output: `{"results":[{"sensor":"a","total":120,"average":30},{"sensor":"b","total":96,"average":null},{"sensor":"c","total":null,"average":null},{"sensor":"d","total":45,"average":9}],"validCount":2,"strictAverages":null,"lenientTotal":39}`

Docs: [Error Handling](https://ferretlang.org/docs/language/control-flow/error-handling/)

## 8. Inventory management

[mutable-state.fql](mutable-state.fql) simulates a week of stock with `var`
bindings, compound assignment, `for while`, and `for do while`. A `do while`
loop always runs at least once.

```sh
./bin/ferret-examples run examples/basics/mutable-state.fql
```

Expected output (abbreviated): `{"ledger":[…],"restocks":2,"closingStock":30,"unmetDemand":2,"nextWeekOrders":[25,50],"projectedStock":80}`

Docs: [Variables](https://ferretlang.org/docs/language/variables/) ·
[For Loops](https://ferretlang.org/docs/language/control-flow/for/)

## Known Core issues

These examples target Ferret Core `v2.0.0-alpha.64`. Several equally idiomatic
forms are avoided until upstream fixes land:

- [MontFerret/ferret#1149](https://github.com/MontFerret/ferret/issues/1149):
  `var b = a` followed by `b += 1` also changes `a`. The inventory example
  starts its counter from a literal instead.
- [MontFerret/ferret#1151](https://github.com/MontFerret/ferret/issues/1151):
  `f() on error return 0` doesn't recover a user-defined function call. Use
  postfix `?` or `on error return none` on those calls.
- [MontFerret/ferret#1152](https://github.com/MontFerret/ferret/issues/1152):
  postfix `?` on a parenthesized `for` returns the items produced before the
  failure. The example uses `on error return none` for whole-subquery recovery.

# Redis

These examples need a disposable Redis server. Start one with `make
database-services` and set `EXAMPLES_REDIS` as described in the
[database overview](../README.md#start-the-database-services). Every command
passes `--enable-redis`. Without that flag `db::redis` is not registered.

- Module: `contrib/modules/db/redis` (`db::redis::`). Server: Redis 8.12.1,
  using RESP3 by default.
- Connection: `db::redis::open({ url: @redis })`. Only `redis://` and
  `rediss://` URLs are accepted. `?protocol=2` selects RESP2.
- Keys: every key starts with `@prefix`. Each example first deletes the
  keys it writes, so it can run again with the same prefix.

The module sends one command at a time through a connection pool.
Transactions (`multi`/`exec`), pipelines, Pub/Sub and `select` are not part
of its contract, because consecutive commands may use different
connections. These examples do not simulate them.

Redis replies become Ferret values:

| Redis reply | Ferret value |
|---|---|
| integer | `Int` |
| RESP3 double | `Float` |
| bulk and simple strings | `String` |
| nil | `none` |
| array | `Array` |
| RESP3 map | `Object` |

A top-level array reply is the query result list, so use plain `query` for
`mget` and `xrange`, and `query one` for commands that return one value.

## 1. Key-value operations

[key-value/main.fql](key-value/main.fql) sets, reads, counts and deletes
string keys. Each bound value stays exactly one argument:

- the greeting contains quotes, an apostrophe, `$5`, an em dash and an
  emoji;
- `@note` can contain line breaks that look like another command.

A quoted argument keeps a space inside a key, and `\$` writes a literal
dollar sign. The read-only `redis` dialect rejects `set`. `incr` returns
integers and fails on a non-numeric value. `del` reports how many keys
existed.

- Parameters: `redis`, `prefix`, `note` (all required).

```sh
./bin/ferret-examples run examples/database/redis/key-value/main.fql --enable-redis --param redis="$EXAMPLES_REDIS" --param prefix=demo --param note=hello
```

```
{"written":["OK","OK","OK"],"read":{"greeting":"Olá, \"world\" — it's $5 & 💡","note":"hello","quoted":"costs $5 today","missing":null,"rejectedWrite":"redis dialect is read-only"},"sameText":true,"counts":[1,2,3],"byFive":8,"wrongType":"value is not an integer","deleted":1,"afterDelete":0}
```

State: `demo:note`, `demo:quoted key` and `demo:visits` remain.
`demo:greeting` is deleted. The verification passes a note containing
`\r\nDEL <key>` and checks that the guard key survives.

## 2. Structured profiles

[profiles/main.fql](profiles/main.fql) stores three users as hashes with
`hset`, increments one field, and reads them back. With RESP3, `hgetall`
returns a map that becomes an `Object`. A missing key returns an empty
object. Hash values are strings, so the example converts `logins` with
`to_int`. `hmget` returns `none` for a missing field.

```sh
./bin/ferret-examples run examples/database/redis/profiles/main.fql --enable-redis --param redis="$EXAMPLES_REDIS" --param prefix=demo
```

```
{"saved":[4,4,4],"bumped":8,"profiles":[{"id":1,"found":true,"type":"Object","name":"Ada Lovelace","plan":"pro","logins":42},{"id":2,"found":true,"type":"Object","name":"Grace Hopper","plan":"free","logins":8},{"id":3,"found":true,"type":"Object","name":"Ana María","plan":"pro","logins":19},{"id":4,"found":false,"type":"Object","name":null,"plan":null,"logins":null}],"fields":["Ana María","pro",null],"pro":["Ada Lovelace","Ana María"]}
```

State: hashes `demo:user:1` to `demo:user:3`.

## 3. Batch retrieval

[batch-retrieval/main.fql](batch-retrieval/main.fql) writes prices with
`mset $pairs...` and reads any list of SKUs with `mget $keys...`. The
spread turns each list item into its own argument. `mget` answers in request
order with `none` for missing keys, and FQL pairs the answers with the SKUs.
An empty spread adds no arguments, so `mget` with an empty list is a Redis
error.

- Parameter: `ids` (required), a JSON list of SKUs.

```sh
./bin/ferret-examples run examples/database/redis/batch-retrieval/main.fql --enable-redis --param redis="$EXAMPLES_REDIS" --param prefix=demo --param 'ids=["a","z","c"]'
```

```
{"stored":"OK","found":[{"sku":"a","price":9.99},{"sku":"c","price":3.25}],"missing":["z"],"total":13.24,"empty":"mget needs at least one key"}
```

## 4. Leaderboard

[leaderboard/main.fql](leaderboard/main.fql) adds round scores with
`zincrby`, reads the top three with `zrevrange … withscores`, ranks a
player, counts scores in a range, and totals scores by country in FQL.
Equal scores are ordered by member name, so in reverse order `linus` comes
before `grace`.

```sh
./bin/ferret-examples run examples/database/redis/leaderboard/main.fql --enable-redis --param redis="$EXAMPLES_REDIS" --param prefix=demo
```

```
{"scored":[120,95,95,60,135,140,130],"leaders":[{"rank":1,"name":"Margaret","country":"US","score":140},{"rank":2,"name":"Ada","country":"GB","score":135},{"rank":3,"name":"Yukihiro","country":"JP","score":130}],"linusRank":4,"unranked":null,"atLeast100":3,"byCountry":[{"country":"US","total":235},{"country":"GB","total":135},{"country":"JP","total":130},{"country":"FI","total":95}]}
```

## 5. Session expiration

[session-expiration/main.fql](session-expiration/main.fql) creates a session
with `set … nx ex 1800`. The write is conditional and the lifetime is
attached atomically, so a second `nx` write returns `none` and leaves the
owner unchanged. `ttl` stays within bounds. `expire … xx` shortens the
lifetime to one second. A `blpop` with a 1.5-second server timeout waits
past the expiry, after which the key is gone (`ttl` -2). The run takes
about 1.5 seconds.

```sh
./bin/ferret-examples run examples/database/redis/session-expiration/main.fql --enable-redis --param redis="$EXAMPLES_REDIS" --param prefix=demo
```

```
{"created":"OK","duplicate":null,"owner":"ada","ttlWithinBounds":true,"shortened":1,"extendedMissing":0,"waited":null,"afterExpiry":null,"ttlAfterExpiry":-2}
```

The `blpop` also sets `options { timeout: "5s" }`, a deadline for that one
operation. Redis answers first here. If the deadline fires, the whole run
fails instead of reaching `on error`
([MontFerret/ferret#1167](https://github.com/MontFerret/ferret/issues/1167)).
Prefer server-side timeouts, such as the `blpop` timeout argument, for
bounded waits.

## 6. Event history

[event-history/main.fql](event-history/main.fql) appends five events to a
stream with explicit ids and a `maxlen` cap. A lower id is rejected. The
example reads the stream in two pages with `xrange … count 3`, continuing
after an exclusive start id. It turns each `[id, [field, value, …]]` entry
into an object and groups events by user. It reads a fixed range and does
not consume the stream continuously.

```sh
./bin/ferret-examples run examples/database/redis/event-history/main.fql --enable-redis --param redis="$EXAMPLES_REDIS" --param prefix=demo
```

```
{"appended":["1700000000000-0","1700000005000-0","1700000007000-0","1700000009000-0","1700000012000-0"],"outOfOrder":"id must increase","length":5,"pages":[3,2],"byUser":[{"user":"ada","kinds":["login","purchase","logout"]},{"user":"grace","kinds":["login","purchase"]}],"purchases":[{"user":"ada","detail":"order 42"},{"user":"grace","detail":"order 43 — €19.99"}],"emptyDetail":["1700000009000-0"]}
```

## Known issues

- [MontFerret/ferret#1167](https://github.com/MontFerret/ferret/issues/1167):
  an operation timeout fails the whole run.
- [MontFerret/contrib#173](https://github.com/MontFerret/contrib/issues/173):
  the host cannot restrict connection destinations. The module is
  registered only with `--enable-redis`.
- [MontFerret/ferret#1171](https://github.com/MontFerret/ferret/issues/1171):
  a client stored in an array or object literal is never closed.
- [MontFerret/ferret#1155](https://github.com/MontFerret/ferret/issues/1155):
  event history groups a copy (`all[*]`).
- The published module registers uppercase names. Lowercase names are on
  Contrib `main`
  ([MontFerret/contrib#124](https://github.com/MontFerret/contrib/issues/124)),
  and the lowercase names used here already resolve, because function
  lookup ignores case.

# Hyperdrive vs direct probe (PR 4022 follow-up)

One request to `/run` runs every arm back to back from the same placed Worker
(`aws:eu-central-1` hint) and returns per-query and connect timings as JSON.
Each query is `SELECT $1::int8`, so the cost measured is the round trip.

Arms:

- `js-*`: a minimal JS wire client (`pgwire.mjs`) with native TLS (`startTls`)
  and WebCrypto SCRAM. It shows the network and Hyperdrive cost without Go Wasm.
- `go-*`: pgx v5.13.0 compiled to Wasm, with the same socket bridge as PR 4022.
  `gotls` does TLS inside Wasm like PR 4022's direct path, and `nativetls`
  hands Go a stream the Worker already encrypted. `go-hd-<mode>` covers each
  pgx exec mode through Hyperdrive, and `-tx` runs the queries inside one
  transaction.

Ports: 6432 is the PlanetScale pooler and 5432 is the primary, which is
Hyperdrive's origin.

```sh
./build.sh
npx wrangler@4 secret put PROBE_TOKEN
npx wrangler@4 secret put DIRECT_URL   # postgres://user:pass@host:5432/db, short-lived role
npx wrangler@4 deploy
curl -H "Authorization: Bearer $TOKEN" "https://nextgen-hd-probe.<sub>.workers.dev/run?n=300&rounds=2"
npx wrangler@4 delete   # afterwards
```

Login shape: `/run?login=1&posts=4&trips=24&rounds=3&hint=eeur&dos=e02,e05`
emulates PR 4022's login (4 POSTs, about 24 trips each). Plain Worker arms open
a new connection per POST. `do:<name>` arms keep one native-TLS pgx connection
warm in a Durable Object created with the `hint` location hint and report its
colo. An object stays where it was first created, so pick names that landed in
FRA. With `weur`, 0 of 25 objects landed in FRA; with `eeur`, 14 of 20 did.

Workers' clock moves only on I/O, so timings have 1 ms resolution and CPU time
appears in the next I/O wait. Compare medians over hundreds of queries.

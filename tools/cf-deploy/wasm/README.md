# Wasm login experiment on PR 4022

The normal preview serves the console as static assets. A request to the API
goes through the gateway and the private API Worker. With no benchmark cookie
that Worker calls its usual Go Container. With the correct cookie it strips
the cookie and calls a second private Worker, `nextgen-cf-pr-4022-wasm`,
with a placement hint for Frankfurt.

```text
                           ┌─ Go Container ───────────────────┐
Browser → gateway → API ───┤                                  ├→ PlanetScale
                           └─ Go Wasm Worker ─────────────────┘
                                    │
                              private EU object
                                    │
                              Go verifier Container
```

Both engines use the same application role, master key and seeded preview
database. Only the native launcher migrates and seeds. The verifier has no
database credentials, no public endpoint and no outbound internet. Its private
request contains a password, a stored hash where applicable and the policy
selected by Go. Keep request bodies out of logs. It uses the native
`HasherFactory` to hash, verify or upgrade under that policy. Transport errors
map to the existing hashing-busy response. A busy verifier never approves a
login or doubles as a password-mismatch signal.

## Run a comparison

1. Generate a random 32-byte token as 64 lowercase hex characters. Keep the
   token file local and private. Set the GitHub environment variable
   `CF_WASM_BENCH_SHA256` on `cloudflare-preview` to its SHA-256 digest
   computed over the hex text without a newline. Only this PR reads the switch.
2. Deploy the PR and wait for the gateway checks. Without that variable a
   redeploy restores native-only routing. PR cleanup removes both Containers,
   their Workers and image tags.
3. Use the repository's e2e Playwright installation. Point
   `PREVIEW_ADMIN_FILE` at the preview-only email/password JSON and
   `BENCHMARK_TOKEN_FILE` at the token file. From the repository root run

   ```sh
   node tools/cf-deploy/wasm/benchmark.mjs "$(git rev-parse HEAD)" container wasm wasm container
   ```

Each run opens a fresh Chromium context. The host and revision are checked
before login. The runner measures navigation to the email form, signed-in
account menu, then a successful explicit projects read. It separately reports
the four authentication POSTs, checks routing and signs out. Keep warmups
separate and alternate order. The client blocks other origins.

## Scope

A Go build overlay adapts this revision's launcher and HTTP handler for
js/wasm. It skips SQLite, embedded console, periodic ping and telemetry
exporters. Binaryen reduces the code. The build splits out constant data,
compresses it, and verifies the restored initial memory against the optimized
module. Cloudflare compiles the code at deploy time.

The Wasm API opens TLS connections to the configured PlanetScale pooler
through Workers sockets. pgx verifies the server certificate against a
bundled CA store. Each isolate serializes requests and closes sockets between
requests. Linear memory measurements exclude JS and runtime overhead.
This is a single-user latency experiment. It does not establish throughput,
cold-start frequency, or suitability for serving other workloads.

## Hyperdrive

For the third path use `hyperdrive` as an engine name. Its cookie has the
same local token with an `hd.` prefix. The private API Worker selects the
path after verifying that token. The same Wasm module calls the binding's
local socket using its transient credentials. Hyperdrive owns the encrypted
upstream connection. The direct variant still verifies TLS with pgx.
The Hyperdrive path checks the upstream database and restricted role
privileges in PostgreSQL before using each new connection. This extra
round trip is included in its connection timing.

The temporary comparison uses a separate cache-disabled pool on
`preview_cf_pr_4022_454ae7bf` with a four-hour application role and five
origin connections at most. The GitHub preview variable `CF_TRACE_4022`
contains only its binding ID, role name and role ID. While set, this preview
captures all login traces. The `nextgen.login` spans measure the private API
Worker from dispatch through reading the response. Match the four spans with
the trace and span IDs in the runner output. Summing them excludes client
travel and time between requests.

After the experiment unset the variable, redeploy without the binding and
retire only the temporary pool and role by their recorded IDs. The preview
deployment token does not need Hyperdrive management permissions.

## Warm direct connection in a Durable Object

Use `durable` as an engine name. The runner prefixes the opt-in cookie with
`do.`. After verifying and stripping the cookie, the API Worker sends the
request through the private Wasm Worker to an EU Login object in Frankfurt,
next to the database. Location hints apply only when an object is created
and are best effort: `weur` never landed in FRA in 25 tries, `eeur` did in
14 of 20. The Worker creates candidates per release with `eeur`, asks each
for its colo and uses the first one in FRA. It answers 503 with
`X-Nextgen-Wasm-Error: placement` if none of 12 candidates lands there. The ordinary native route,
direct Wasm and Hyperdrive modes remain available.

The object owns the Go instance, callbacks and direct pgx pool. The Worker
runtime negotiates TLS (`startTls` with host verification). The pool checks the preview database and role on connect. It allows two
connections, checks for idle clients every 15 seconds and retires them
after a minute idle or ten minutes of age. An eviction or disconnect can
force a new connection. Each object serializes requests while its Go
callbacks are active. The queue is separate from the ordinary Worker.
The object writes no persistent state.

Check `X-Nextgen-Wasm-Pool` on the four login POSTs. A warm-capable runtime
sets `warm` to 1. A request using an existing connection reports zero
`opened`. Check pgx acquisitions and queries alongside these counts.
`queue` measures time before dispatch using the Worker clock. Exclude the
initial warmup and report reconnects separately. A fast sequential login
does not establish concurrent throughput.

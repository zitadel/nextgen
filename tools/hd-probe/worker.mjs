// Hyperdrive vs direct probe. One request runs every arm back to back from the
// same placed Worker, in rotating order, and returns per-trip and connect costs.
import { connect } from "cloudflare:sockets";
import { DurableObject } from "cloudflare:workers";
import "./wasm_exec.js";
import goModule from "./probe.wasm";
import roots from "./roots.pem";
import { Wire } from "./pgwire.mjs";

let goReady;
function bootGo() {
  goReady ??= new Promise((resolve, reject) => {
    globalThis.hdProbeReady = resolve;
    const go = new globalThis.Go();
    globalThis.fs.writeSync = (_fd, b) => b.length;
    const inst = new WebAssembly.Instance(goModule, go.importObject);
    go.run(inst).then(() => reject(Error("go exited")));
  });
  return goReady;
}

const stats = (xs) => {
  if (!xs?.length) return null;
  const s = [...xs].sort((a, b) => a - b);
  const q = (p) => s[Math.min(s.length - 1, Math.floor(p * s.length))];
  const mean = xs.reduce((a, b) => a + b, 0) / xs.length;
  return { n: xs.length, min: s[0], p50: q(0.5), p90: q(0.9), p99: q(0.99), max: s.at(-1), mean: +mean.toFixed(3) };
};

function direct(env, port) {
  const u = new URL(env.DIRECT_URL);
  return {
    host: u.hostname,
    // LOCAL_PORT only for wrangler dev smoke tests.
    port: env.LOCAL_PORT ? Number(env.LOCAL_PORT) : (port ?? Number(u.port || 5432)),
    user: decodeURIComponent(u.username),
    password: decodeURIComponent(u.password),
    database: u.pathname.slice(1),
  };
}

async function nativeTlsSocket(d) {
  const plain = connect({ hostname: d.host, port: d.port }, { secureTransport: "starttls" });
  await plain.opened;
  const w = plain.writable.getWriter();
  await w.write(new Uint8Array([0, 0, 0, 8, 4, 210, 22, 47]));
  const r = plain.readable.getReader();
  const a = (await r.read()).value;
  r.releaseLock();
  w.releaseLock();
  if (!a || a[0] !== 0x53) throw Error("server refused TLS");
  const tls = plain.startTls({ expectedServerHostname: d.host });
  await tls.opened;
  return tls;
}

async function goArm(env, arm, n, warmup) {
  await bootGo();
  const port = arm.port;
  globalThis.hdProbeConnect = async (name) => {
    let socket;
    if (name === "hyperdrive") socket = env.HYPERDRIVE.connect();
    else if (arm.nativeTls) socket = await nativeTlsSocket(direct(env, port));
    else socket = connect({ hostname: direct(env, port).host, port: direct(env, port).port });
    await socket.opened;
    const reader = socket.readable.getReader();
    const writer = socket.writable.getWriter();
    return { read: () => reader.read(), write: (b) => writer.write(b), close: () => socket.close().catch(() => {}) };
  };
  let url, sni;
  if (arm.target === "hyperdrive") {
    const h = env.HYPERDRIVE;
    url = `postgres://${encodeURIComponent(h.user)}:${encodeURIComponent(h.password)}@hyperdrive.local/${encodeURIComponent(h.database)}?sslmode=disable`;
  } else {
    const d = direct(env, port);
    sni = d.host;
    url = `postgres://${encodeURIComponent(d.user)}:${encodeURIComponent(d.password)}@${d.host}:${d.port}/${encodeURIComponent(d.database)}?sslmode=${arm.goTls ? "verify-full" : "disable"}`;
  }
  const raw = await new Promise((resolve) =>
    globalThis.hdProbeRun(
      JSON.stringify({ url, socket: arm.target, goTLS: !!arm.goTls, mode: arm.mode, n, warmup, tx: !!arm.tx, keep: !!arm.keep, ca: roots, sni }),
      resolve,
    ),
  );
  const r = JSON.parse(raw);
  return { connectMs: r.connectMs, reused: r.reused, query: stats(r.queriesMs), beginMs: r.beginMs, commitMs: r.commitMs, params: r.params, error: r.error, stage: r.stage };
}

async function jsArm(env, arm, n, warmup) {
  let c;
  if (arm.target === "hyperdrive") {
    const h = env.HYPERDRIVE;
    c = await Wire.connect({ open: async () => h.connect(), tls: null, user: h.user, password: h.password, database: h.database });
  } else {
    const d = direct(env, arm.port);
    c = await Wire.connect({
      open: async (tls) => connect({ hostname: d.host, port: d.port }, tls ? { secureTransport: "starttls" } : {}),
      tls: d.host,
      user: d.user,
      password: d.password,
      database: d.database,
    });
  }
  try {
    const run = (i) => (arm.simple ? c.simple(`SELECT ${i}::int8`) : c.extended("SELECT $1::int8", i));
    for (let i = 0; i < warmup; i++) await run(i);
    let beginMs;
    if (arm.tx) {
      const t = Date.now();
      await c.simple("BEGIN");
      beginMs = Date.now() - t;
    }
    const xs = [];
    for (let i = 0; i < n; i++) {
      const t = Date.now();
      await run(i);
      xs.push(Date.now() - t);
    }
    let commitMs;
    if (arm.tx) {
      const t = Date.now();
      await c.simple("COMMIT");
      commitMs = Date.now() - t;
    }
    return { connect: c.timing, auth: c.auth, scramIterations: c.scramIterations, params: c.params, query: stats(xs), beginMs, commitMs };
  } finally {
    await c.close();
  }
}

// Arms. Ports: PlanetScale pooler 6432, direct primary 5432 (Hyperdrive's origin).
const ARMS = {
  "js-direct-5432": { kind: "js", target: "direct", port: 5432 },
  "js-direct-6432": { kind: "js", target: "direct", port: 6432 },
  "js-hd": { kind: "js", target: "hyperdrive" },
  "js-hd-tx": { kind: "js", target: "hyperdrive", tx: true },
  "js-hd-simple": { kind: "js", target: "hyperdrive", simple: true },
  "go-direct-6432-gotls": { kind: "go", target: "direct", port: 6432, goTls: true, mode: "exec" },
  "go-direct-6432-nativetls": { kind: "go", target: "direct", port: 6432, nativeTls: true, mode: "exec" },
  "go-direct-5432-nativetls": { kind: "go", target: "direct", port: 5432, nativeTls: true, mode: "exec" },
  "go-hd-exec": { kind: "go", target: "hyperdrive", mode: "exec" },
  "go-hd-cache_describe": { kind: "go", target: "hyperdrive", mode: "cache_describe" },
  "go-hd-cache_statement": { kind: "go", target: "hyperdrive", mode: "cache_statement" },
  "go-hd-describe_exec": { kind: "go", target: "hyperdrive", mode: "describe_exec" },
  "go-hd-simple_protocol": { kind: "go", target: "hyperdrive", mode: "simple_protocol" },
  "go-hd-exec-tx": { kind: "go", target: "hyperdrive", mode: "exec", tx: true },
};

// Login-shaped arms: PR 4022's login makes 4 POSTs with about 24 database
// trips each. A plain Worker opens a new connection per POST; the Durable
// Object keeps one warm connection across POSTs.
const LOGIN = {
  "login-hd": { kind: "go", target: "hyperdrive", mode: "exec", check: 1 },
  "login-direct-6432-gotls": { kind: "go", target: "direct", port: 6432, goTls: true, mode: "exec" },
  "login-direct-6432-nativetls": { kind: "go", target: "direct", port: 6432, nativeTls: true, mode: "exec" },
  "login-direct-5432-nativetls": { kind: "go", target: "direct", port: 5432, nativeTls: true, mode: "exec" },
};
const DO_ARM = { kind: "go", target: "direct", port: 6432, nativeTls: true, mode: "exec", keep: true };

async function loginArm(env, arm, posts, trips) {
  const wall = [];
  const inner = [];
  for (let p = 0; p < posts; p++) {
    const t = Date.now();
    // check: PR 4022's Hyperdrive path runs one origin check query per new connection.
    const r = await goArm(env, arm, trips, arm.check ?? 0);
    wall.push(Date.now() - t);
    inner.push({ connectMs: r.connectMs, p50: r.query?.p50, mean: r.query?.mean, error: r.error, stage: r.stage });
    if (r.error) break;
  }
  return { postsMs: wall, sumMs: wall.reduce((a, b) => a + b, 0), inner };
}

async function doArm(env, name, posts, trips, hint) {
  const stub = env.WARM.get(env.WARM.idFromName(`${hint}:${name}`), { locationHint: hint });
  const call = async () => (await stub.fetch("https://do.invalid/post", { method: "POST", body: JSON.stringify({ trips }) })).json();
  const prime = await call(); // untimed: boots Go and opens the warm connection
  const wall = [];
  const inner = [];
  for (let p = 0; p < posts; p++) {
    const t = Date.now();
    const r = await call();
    wall.push(Date.now() - t);
    inner.push({ colo: r.colo, reused: r.reused, connectMs: r.connectMs, p50: r.query?.p50, mean: r.query?.mean, doMs: r.doMs, error: r.error });
  }
  return { colo: prime.colo, primeConnectMs: prime.connectMs, primeError: prime.error, postsMs: wall, sumMs: wall.reduce((a, b) => a + b, 0), inner };
}

// Holds one warm pgx connection (native TLS, pooler port). Reachable only
// through the WARM binding, which the Worker uses after checking the token.
export class Warm extends DurableObject {
  async fetch(req) {
    const { trips } = await req.json();
    this.colo ??= (await where()).colo;
    const t = Date.now();
    let r;
    try {
      r = await goArm(this.env, DO_ARM, Math.min(Number(trips) || 24, 200), 0);
    } catch (e) {
      r = { error: String(e?.message ?? e) };
    }
    return Response.json({ colo: this.colo, doMs: Date.now() - t, ...r, params: undefined });
  }
}

async function where() {
  try {
    const t = await (await fetch("https://www.cloudflare.com/cdn-cgi/trace")).text();
    return Object.fromEntries(t.trim().split("\n").map((l) => l.split("=")).filter(([k]) => ["colo", "loc", "ip"].includes(k)));
  } catch (e) {
    return { error: String(e) };
  }
}

async function safeEqual(a, b) {
  const h = async (s) => new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(s)));
  const [x, y] = await Promise.all([h(a), h(b)]);
  return x.every((v, i) => v === y[i]);
}

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    const auth = req.headers.get("Authorization") ?? "";
    if (!env.PROBE_TOKEN || !(await safeEqual(auth, `Bearer ${env.PROBE_TOKEN}`))) return new Response(null, { status: 404 });
    if (url.pathname !== "/run") return new Response(null, { status: 404 });
    const n = Math.min(Number(url.searchParams.get("n") ?? 200), 2000);
    const warmup = Math.min(Number(url.searchParams.get("warmup") ?? 5), 50);
    const rounds = Math.min(Number(url.searchParams.get("rounds") ?? 1), 5);
    const names = (url.searchParams.get("arms") ?? Object.keys(ARMS).join(",")).split(",").filter((a) => ARMS[a]);
    const started = Date.now();
    const out = { worker: await where(), cf: { colo: req.cf?.colo }, n, warmup, rounds, results: [] };
    if (url.searchParams.has("login")) {
      const posts = Math.min(Number(url.searchParams.get("posts") ?? 4), 10);
      const trips = Math.min(Number(url.searchParams.get("trips") ?? 24), 200);
      const dos = (url.searchParams.get("dos") ?? "fra-1,fra-2,fra-3").split(",").filter((d) => /^[a-z0-9-]{1,32}$/.test(d));
      const lnames = Object.keys(LOGIN).concat(dos.map((d) => `do:${d}`));
      const hint = ["weur", "eeur"].includes(url.searchParams.get("hint")) ? url.searchParams.get("hint") : "weur";
      out.hint = hint;
      out.posts = posts;
      out.trips = trips;
      for (let r = 0; r < rounds; r++) {
        const order = lnames.slice(r % lnames.length).concat(lnames.slice(0, r % lnames.length));
        for (const name of order) {
          let res;
          try {
            res = name.startsWith("do:") ? await doArm(env, name.slice(3), posts, trips, hint) : await loginArm(env, LOGIN[name], posts, trips);
          } catch (e) {
            res = { error: String(e?.message ?? e) };
          }
          out.results.push({ round: r, arm: name, ...res });
        }
      }
      out.totalMs = Date.now() - started;
      return Response.json(out);
    }
    for (let r = 0; r < rounds; r++) {
      const order = names.slice(r % names.length).concat(names.slice(0, r % names.length));
      for (const name of order) {
        const arm = ARMS[name];
        const t = Date.now();
        let res;
        try {
          res = arm.kind === "go" ? await goArm(env, arm, n, warmup) : await jsArm(env, arm, n, warmup);
        } catch (e) {
          res = { error: String(e?.message ?? e) };
        }
        out.results.push({ round: r, arm: name, wallMs: Date.now() - t, ...res });
      }
    }
    out.totalMs = Date.now() - started;
    return Response.json(out);
  },
};

import { connect } from "cloudflare:sockets";
import { DurableObject } from "cloudflare:workers";
import { restore } from "./restore.mjs";
import { LoginRuntime } from "./runtime.mjs";
import roots from "./roots.bin";
import release from "./release.json" with { type: "json" };

// The port is reachable only through this object. Never proxy a caller's request here.
export class Hasher extends DurableObject {
  async fetch(req) {
    if (req.method !== "POST" || new URL(req.url).pathname !== "/hash")
      return new Response(null, { status: 404 });
    const container = this.ctx.container;
    if (!container.running) {
      this.ready = undefined;
      container.start({
        image: container.images.base,
        instance: "standard-1",
        enableInternet: false,
      });
    }
    await container.setInactivityTimeout(180000);
    const port = container.getTcpPort(8080);
    try {
      this.ready ??= this.waitForPort(port);
      await this.ready;
      return await port.fetch(new Request("http://container/hash", req));
    } catch {
      this.ready = undefined;
      return new Response(null, { status: 503 });
    }
  }

  async waitForPort(port) {
    for (let i = 0; i < 80; i++) {
      try {
        const res = await port.fetch("http://container/readyz", {
          signal: AbortSignal.timeout(1000),
        });
        await res.body?.cancel();
        if (res.ok) return;
      } catch {}
      await scheduler.wait(125);
    }
    throw Error("hash startup");
  }
}

async function boot(env, host, key) {
  // pgx uses the bundled roots in socket.go. There is no system trust store on js/wasm.
  const dsn = new URL(env.CLOUD_DATABASE_URL);
  dsn.searchParams.delete("sslrootcert");
  const { go, local } = await restore({
    ...release.launcher,
    NG_WASM_HOST: key,
    PORT: "8080",
    NEXTGEN_SERVER_DATA_DIR: "/tmp",
    NEXTGEN_PLATFORM_ROOT_USER_ID: "user_platformadmin",
    NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE: "false",
    GOMEMLIMIT: "92MiB",
    CLOUD_DATABASE_URL: dsn.href,
    MASTER_KEY_PEM_B64: env.MASTER_KEY_PEM_B64,
    CRON_SECRET: env.CRON_SECRET,
  });
  host.ngCA = new TextDecoder().decode(roots);
  const ready = new Promise((resolve, reject) => {
    host.ngReady = resolve;
    host.ngFail = (stage) => reject(new Error(stage));
  });
  await Promise.race([
    ready,
    go.run(local).then(() => {
      throw Error("exit");
    }),
  ]);
  return local;
}

async function execute(req, env, runtime, wait) {
  const { host } = runtime;
  const db = new URL(env.CLOUD_DATABASE_URL);
  if (!db.hostname.endsWith(".psdb.cloud") || db.port !== "6432") throw Error("target");
  const pooled = req.headers.get("X-Nextgen-Database") === "hyperdrive";
  const hd = pooled ? env.HYPERDRIVE : null;
  if (pooled && (!hd?.database || !hd.user || !hd.password)) throw Error("binding");
  host.ngHyper = hd;
  const timings = [`queue;dur=${wait}`];
  const sockets = new Set();
  // First socket dial to first usable pgx connection, including TLS and authentication.
  let dialStart;
  host.ngConnected = () => {
    if (typeof dialStart === "number") timings.push(`pg;dur=${Date.now() - dialStart}`);
    dialStart = false;
  };
  host.ngConnect = async (usePool) => {
    if (usePool !== pooled) throw Error("target");
    dialStart ??= Date.now();
    const start = Date.now();
    let socket = pooled
      ? hd.connect()
      : connect({ hostname: db.hostname, port: Number(db.port) }, { secureTransport: "starttls" });
    sockets.add(socket);
    socket.closed.catch(() => {});
    await socket.opened;
    if (!pooled) {
      // Native TLS: PostgreSQL SSLRequest, then the runtime's own TLS with
      // certificate and host verification. pgx sees a plaintext stream and
      // skips TLS in Wasm, which cost ~40 ms per connection.
      const w = socket.writable.getWriter();
      await w.write(new Uint8Array([0, 0, 0, 8, 4, 210, 22, 47]));
      const r = socket.readable.getReader();
      const answer = (await r.read()).value;
      r.releaseLock();
      w.releaseLock();
      if (!answer || answer.length !== 1 || answer[0] !== 0x53) throw Error("target");
      const plain = socket;
      socket = plain.startTls({ expectedServerHostname: db.hostname });
      sockets.delete(plain);
      sockets.add(socket);
      socket.closed.catch(() => {});
      await socket.opened;
    }
    const reader = socket.readable.getReader(),
      writer = socket.writable.getWriter();
    timings.push(`tcp;dur=${Date.now() - start}`);
    return {
      read: () => reader.read(),
      write: (bytes) => writer.write(bytes),
      close: () => socket.close().catch(() => {}),
    };
  };
  host.ngHash = async (payload, done) => {
    const start = Date.now();
    let answer = "";
    try {
      const ns = env.HASH.jurisdiction("eu");
      const response = await ns
        .get(ns.idFromName(release.slot))
        .fetch("https://private.invalid/hash", {
          method: "POST",
          body: payload,
          signal: AbortSignal.timeout(25000),
        });
      if (response.ok) answer = await response.text();
    } catch {
    } finally {
      timings.push(`${answer ? "hash" : "hash_failed"};dur=${Date.now() - start}`);
      done(answer);
    }
  };
  try {
    if (!runtime.instance) {
      const start = Date.now();
      await runtime.start((key) => boot(env, host, key));
      timings.push(`boot;dur=${Date.now() - start}`);
    }
    const headers = Object.fromEntries([...req.headers].map(([k, v]) => [k, [v]]));
    delete headers["x-nextgen-database"];
    const body = new Uint8Array(await req.arrayBuffer());
    const { status, raw, data } = await new Promise((resolve) => {
      host.ngHandle(req.method, req.url, JSON.stringify(headers), body, (status, raw, data) =>
        resolve({ status, raw, data }),
      );
    });
    const output = new Headers();
    for (const [k, values] of Object.entries(JSON.parse(raw))) {
      if (/^(?:content-length|transfer-encoding|connection)$/i.test(k)) continue;
      for (const value of values) output.append(k, value);
    }
    output.set(
      "X-Nextgen-Wasm-Pool",
      JSON.stringify({ warm: Number(host.warm), opened: sockets.size }),
    );
    output.set("Server-Timing", timings.join(", "));
    output.set("X-Nextgen-Wasm-Timing", timings.join(", "));
    output.set("X-Nextgen-Wasm-Memory", String(runtime.instance.exports.mem.buffer.byteLength));
    return new Response([204, 205, 304].includes(status) || req.method === "HEAD" ? null : data, {
      status,
      headers: output,
    });
  } finally {
    // Warm sockets live inside the object. pgx closes them on idle timeout,
    // expiry or failure. Other Workers must finish all I/O in this request.
    if (!host.warm || !runtime.instance) {
      await Promise.allSettled([...sockets].map((socket) => socket.close()));
    }
    host.ngHyper = null;
    host.ngHash = host.ngConnect = host.ngConnected = undefined;
  }
}

async function serve(req, env, runtime) {
  try {
    return await runtime.run((wait) => execute(req, env, runtime, wait));
  } catch (e) {
    const stage = [
      "target",
      "binding",
      "configuration",
      "config",
      "key",
      "server",
      "exit",
    ].includes(e.message)
      ? e.message
      : "runtime";
    return new Response(null, { status: 503, headers: { "X-Nextgen-Wasm-Error": stage } });
  }
}

// Only reachable through the private Worker after the API verified the
// benchmark cookie. The object name changes with the code and credentials.
export class Login extends DurableObject {
  runtime = new LoginRuntime(true);

  // Colo this object runs in. An object never moves after creation.
  async where() {
    this.colo ??= (async () => {
      const trace = await (await fetch("https://www.cloudflare.com/cdn-cgi/trace")).text();
      return /^colo=(\w+)$/m.exec(trace)?.[1] ?? "";
    })().catch((e) => {
      this.colo = undefined;
      throw e;
    });
    return this.colo;
  }

  fetch(req) {
    if (req.headers.get("X-Nextgen-Database") !== "durable") {
      return new Response(null, { status: 403 });
    }
    return serve(req, this.env, this.runtime);
  }
}

// The database is in AWS eu-central-1 (Frankfurt). Location hints are best
// effort and apply only when an object is created: "weur" never produced an
// FRA object in 25 tries, "eeur" did in 14 of 20. Create candidates with
// "eeur" and keep the first that runs in FRA. Unused candidates stay idle.
const COLO = "FRA";
const CANDIDATES = 12;
let chosen;
async function loginObject(env) {
  const ns = env.LOGIN.jurisdiction("eu");
  chosen ??= (async () => {
    for (let i = 0; i < CANDIDATES; i++) {
      const stub = ns.get(ns.idFromName(`${release.slot}:${i}`), { locationHint: "eeur" });
      if ((await stub.where()) === COLO) return i;
    }
    throw Error("placement");
  })().catch((e) => {
    chosen = undefined;
    throw e;
  });
  const i = await chosen;
  return ns.get(ns.idFromName(`${release.slot}:${i}`));
}

const plain = new LoginRuntime(false);
export default {
  async fetch(req, env) {
    if (req.headers.get("X-Nextgen-Database") === "durable") {
      try {
        return await (await loginObject(env)).fetch(req);
      } catch {
        return new Response(null, { status: 503, headers: { "X-Nextgen-Wasm-Error": "placement" } });
      }
    }
    return serve(req, env, plain);
  },
};

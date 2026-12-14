import { connect } from "cloudflare:sockets";
import { DurableObject } from "cloudflare:workers";
import { restore } from "./restore.mjs";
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

let runtime,
  queue = Promise.resolve();
async function boot(env) {
  // pgx uses the bundled roots in socket.go. There is no system trust store on js/wasm.
  const dsn = new URL(env.CLOUD_DATABASE_URL);
  dsn.searchParams.delete("sslrootcert");
  const { go, local } = await restore({
    ...release.launcher,
    PORT: "8080",
    NEXTGEN_SERVER_DATA_DIR: "/tmp",
    NEXTGEN_PLATFORM_ROOT_USER_ID: "user_platformadmin",
    NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE: "false",
    GOMEMLIMIT: "92MiB",
    CLOUD_DATABASE_URL: dsn.href,
    MASTER_KEY_PEM_B64: env.MASTER_KEY_PEM_B64,
    CRON_SECRET: env.CRON_SECRET,
  });
  globalThis.ngCA = new TextDecoder().decode(roots);
  const ready = new Promise((resolve, reject) => {
    globalThis.ngReady = resolve;
    globalThis.ngFail = (stage) => reject(new Error(stage));
  });
  await Promise.race([
    ready,
    go.run(local).then(() => {
      throw Error("exit");
    }),
  ]);
  return local;
}

async function execute(req, env) {
  const db = new URL(env.CLOUD_DATABASE_URL);
  if (!db.hostname.endsWith(".psdb.cloud") || db.port !== "6432") throw Error("target");
  const pooled = req.headers.get("X-Nextgen-Database") === "hyperdrive";
  const hd = pooled ? env.HYPERDRIVE : null;
  if (pooled && (!hd?.database || !hd.user || !hd.password)) throw Error("binding");
  globalThis.ngHyper = hd;
  const timings = [];
  const sockets = new Set();
  // First socket dial to first usable pgx connection, including TLS and authentication.
  let dialStart;
  globalThis.ngConnected = () => {
    if (typeof dialStart === "number") timings.push(`pg;dur=${Date.now() - dialStart}`);
    dialStart = false;
  };
  globalThis.ngConnect = async (usePool) => {
    if (usePool !== pooled) throw Error("target");
    dialStart ??= Date.now();
    const start = Date.now();
    const socket = pooled
      ? hd.connect()
      : connect({ hostname: db.hostname, port: Number(db.port) });
    sockets.add(socket);
    socket.closed.catch(() => {});
    await socket.opened;
    const reader = socket.readable.getReader(),
      writer = socket.writable.getWriter();
    timings.push(`tcp;dur=${Date.now() - start}`);
    return {
      read: () => reader.read(),
      write: (bytes) => writer.write(bytes),
      close: () => socket.close().catch(() => {}),
    };
  };
  globalThis.ngHash = async (payload, done) => {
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
    if (!runtime) {
      const start = Date.now();
      runtime = await boot(env);
      timings.push(`boot;dur=${Date.now() - start}`);
    }
    const headers = Object.fromEntries([...req.headers].map(([k, v]) => [k, [v]]));
    delete headers["x-nextgen-database"];
    const body = new Uint8Array(await req.arrayBuffer());
    const { status, raw, data } = await new Promise((resolve) => {
      globalThis.ngHandle(req.method, req.url, JSON.stringify(headers), body, (status, raw, data) =>
        resolve({ status, raw, data }),
      );
    });
    const output = new Headers();
    for (const [k, values] of Object.entries(JSON.parse(raw))) {
      if (/^(?:content-length|transfer-encoding|connection)$/i.test(k)) continue;
      for (const value of values) output.append(k, value);
    }
    output.set("Server-Timing", timings.join(", "));
    output.set("X-Nextgen-Wasm-Timing", timings.join(", "));
    output.set("X-Nextgen-Wasm-Memory", String(runtime.exports.mem.buffer.byteLength));
    return new Response([204, 205, 304].includes(status) || req.method === "HEAD" ? null : data, {
      status,
      headers: output,
    });
  } finally {
    await Promise.allSettled([...sockets].map((socket) => socket.close()));
    globalThis.ngHyper = null;
    globalThis.ngHash = globalThis.ngConnect = globalThis.ngConnected = undefined;
  }
}

export default {
  async fetch(req, env) {
    // This benchmark runs one journey at a time. Never reuse request I/O in another invocation.
    const previous = queue;
    let release;
    queue = new Promise((resolve) => {
      release = resolve;
    });
    await previous;
    try {
      return await execute(req, env);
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
      return new Response(null, {
        status: 503,
        headers: { "X-Nextgen-Wasm-Error": stage },
      });
    } finally {
      release();
    }
  },
};

import { DurableObject, tracing } from "cloudflare:workers";
import release from "./release.json" with { type: "json" };
import { route } from "./routes.mjs";

type Env = {
  WASM?: Fetcher;
  API: DurableObjectNamespace<Zitadel>;
  CLOUD_DATABASE_URL: string;
  MASTER_KEY_PEM_B64: string;
  CRON_SECRET: string;
};

const idle = 180_000;
const noStore = { "Cache-Control": "no-store" };
const unavailable = () =>
  new Response("Temporarily unavailable", { status: 503, headers: noStore });

export class Zitadel extends DurableObject<Env> {
  private ready?: Promise<void>;

  private async start() {
    const container = this.ctx.container;
    if (!container) throw new Error("Missing API Container");
    if (!container.running) {
      container.start({
        image: container.images.base,
        instance: "standard-1",
        enableInternet: true,
        env: {
          ...release.launcher,
          NEXTGEN_PLATFORM_ROOT_USER_ID: "user_platformadmin",
          PORT: "8080",
          GOMEMLIMIT: "1500MiB",
          NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE: "false",
          CLOUD_DATABASE_URL: this.env.CLOUD_DATABASE_URL,
          MASTER_KEY_PEM_B64: this.env.MASTER_KEY_PEM_B64,
          CRON_SECRET: this.env.CRON_SECRET,
        },
      });
    }
    await container.setInactivityTimeout(idle);
    const port = container.getTcpPort(8080);
    const deadline = Date.now() + 35_000;
    while (container.running && Date.now() < deadline) {
      try {
        const check = await port.fetch("http://container/readyz", {
          signal: AbortSignal.timeout(1500),
        });
        await check.body?.cancel();
        if (check.ok) return;
      } catch {
        // The process is still binding its port.
      }
      await scheduler.wait(250);
    }
    throw new Error("Readiness failed");
  }

  async fetch(req: Request) {
    const container = this.ctx.container;
    if (!container) return unavailable();
    if (!container.running) this.ready = undefined;
    try {
      this.ready ??= this.start();
      await this.ready;
      const url = new URL(req.url);
      url.protocol = "http:";
      url.host = "container";
      const next = new Request(url, req);
      next.headers.delete("Host");
      return await container.getTcpPort(8080).fetch(next);
    } catch {
      this.ready = undefined;
      console.error({ event: "origin_failed" });
      return unavailable();
    }
  }
}

async function serve(req: Request, env: Env) {
  if (!route(new URL(req.url).pathname).api) return new Response(null, { status: 404 });

  try {
    if (env.WASM && release.benchmarkHash) {
      const cookies = (req.headers.get("Cookie") ?? "").split(";").map((c) => c.trim());
      const choice = cookies.filter((c) => c.startsWith("__Host-ng4022="));
      if (choice.length) {
        const value = choice[0].slice("__Host-ng4022=".length);
        const hyperdrive = value.startsWith("hd.");
        const durable = value.startsWith("do.");
        const token = hyperdrive || durable ? value.slice(3) : value;
        if (
          (hyperdrive && !release.experiment) ||
          choice.length !== 1 ||
          !/^[0-9a-f]{64}$/.test(token)
        )
          return new Response(null, { status: 403 });
        const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(token));
        if (new Uint8Array(hash).toHex() !== release.benchmarkHash)
          return new Response(null, { status: 403 });
        const next = new Request(req);
        const remaining = cookies.filter((c) => c !== choice[0]).join("; ");
        if (remaining) next.headers.set("Cookie", remaining);
        else next.headers.delete("Cookie");
        next.headers.set(
          "X-Nextgen-Database",
          hyperdrive ? "hyperdrive" : durable ? "durable" : "direct",
        );
        const res = await env.WASM.fetch(next);
        const result = new Response(res.body, res);
        result.headers.set("Cache-Control", "no-store");
        result.headers.set(
          "X-Nextgen-Engine",
          hyperdrive ? "hyperdrive" : durable ? "durable" : "wasm",
        );
        return result;
      }
    }
    // A running container keeps its original image and secrets. A new release
    // needs a new object even if the PR and database are unchanged.
    const ns = env.API.jurisdiction("eu");
    const response = await ns.get(ns.idFromName(release.slot)).fetch(req);
    const result = new Response(response.body, response);
    result.headers.set("Cache-Control", "no-store");

    return result;
  } catch {
    console.error({
      event: "slot_failed",
      request_id: req.headers.get("X-Vercel-Id"),
    });
    return unavailable();
  }
}

// A span starts in the API Worker, downstream of the gateway. Drain the small
// login response before ending it so both engines cover the complete response.
function loginStep(path: string) {
  if (path === "/api/v1/flows") return "start";
  if (/^\/api\/v1\/flows\/[^/]+\/submit$/.test(path)) return "submit";
  if (path === "/api/v1/sessions/exchange") return "exchange";
  return null;
}

async function traced(req: Request, env: Env, step: string) {
  return tracing.enterSpan("nextgen.login", async (span) => {
    const start = Date.now();
    const response = await serve(req, env);
    const data = response.body ? await response.arrayBuffer() : null;
    const elapsed = Date.now() - start;
    const result = new Response(data, response);
    const engine = result.headers.get("X-Nextgen-Engine") ?? "container";
    const { traceId, spanId } = span.spanContext();
    span.setAttribute("nextgen.step", step);
    span.setAttribute("nextgen.engine", engine);
    span.setAttribute("nextgen.status", result.status);
    span.setAttribute("nextgen.wall_ms", elapsed);
    result.headers.set("X-Nextgen-Trace", traceId);
    result.headers.set("X-Nextgen-Span", spanId);
    result.headers.set("X-Nextgen-Wall", String(elapsed));
    console.log({
      event: "login_span",
      traceId,
      spanId,
      engine,
      step,
      status: result.status,
      elapsed,
    });
    return result;
  });
}

export default {
  async fetch(req: Request, env: Env) {
    const step =
      release.experiment && req.method === "POST" ? loginStep(new URL(req.url).pathname) : null;
    const res = step ? await traced(req, env, step) : await serve(req, env);
    const result = new Response(res.body, res);
    result.headers.set("X-Nextgen-Service", "api");
    result.headers.set("X-Nextgen-Service-Release", release.slot);
    return result;
  },
};

import { DurableObject } from "cloudflare:workers";
import release from "./release.json" with { type: "json" };
import { forward, route } from "./routes.mjs";
import sites from "./sites.json" with { type: "json" };
import { site } from "./sites.mjs";

type Env = {
  ASSETS: Fetcher;
  DOCS?: Fetcher;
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
  const url = new URL(req.url);
  const base = release.launcher.NEXTGEN_SERVER_PUBLIC_BASE;
  if (url.host !== release.host) return new Response(null, { status: 404 });
  if (release.expires && Date.now() >= release.expires) {
    return new Response("Preview expired", { status: 410, headers: noStore });
  }
  if (url.protocol !== "https:") return Response.redirect(base + url.pathname + url.search, 308);
  const target = route(url.pathname, !!release.docsWorker);
  if (target.redirect)
    return new Response(null, {
      status: target.status,
      headers: { Location: target.redirect + url.search },
    });
  if (target.asset) {
    if (!["GET", "HEAD"].includes(req.method)) return new Response(null, { status: 405 });
    const file = await env.ASSETS.fetch(new Request(base + target.asset, { method: req.method }));
    const res = new Response(file.body, file);
    if (target.schema) {
      res.headers.set("Content-Type", "application/schema+json");
      res.headers.set("Access-Control-Allow-Origin", "*");
      res.headers.set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'");
    } else if (target.asset === "/console/index.html") {
      res.headers.set("Content-Security-Policy", release.csp);
      res.headers.set("Cache-Control", "no-store");
    }
    return res;
  }
  if (!target.api) {
    if (release.docsWorker) return site(req, env, sites);
    return new Response(null, { status: 404 });
  }
  const id = crypto.randomUUID();
  try {
    // A running container keeps its original image and secrets. A new release
    // needs a new object even if the PR and database are unchanged.
    const ns = env.API.jurisdiction("eu");
    const response = await ns
      .get(ns.idFromName(release.slot))
      .fetch(forward(req, release.host, id));
    const result = new Response(response.body, response);
    result.headers.set("Cache-Control", "no-store");
    result.headers.set("X-Request-Id", id);
    return result;
  } catch {
    console.error({ event: "slot_failed", request_id: id });
    return unavailable();
  }
}

export default {
  async fetch(req: Request, env: Env) {
    const res = await serve(req, env);
    const result = new Response(res.body, res);
    result.headers.set("X-Content-Type-Options", "nosniff");
    result.headers.set("Referrer-Policy", "no-referrer");
    result.headers.set("X-Frame-Options", "DENY");
    result.headers.set("Permissions-Policy", "camera=(), microphone=(), geolocation=()");
    result.headers.set("X-Nextgen-Release", release.slot);
    if (release.expires) result.headers.set("X-Robots-Tag", "noindex, nofollow");
    return result;
  },
};

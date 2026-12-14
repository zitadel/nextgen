import release from "./release.json" with { type: "json" };
import { forward, publicRequest, route } from "./routes.mjs";

type Env = { API: Fetcher; PUBLIC: Fetcher; CONSOLE: Fetcher };
const noStore = { "Cache-Control": "no-store" };

async function serve(req: Request, env: Env) {
  const url = new URL(req.url);
  const base = release.launcher.NEXTGEN_SERVER_PUBLIC_BASE;
  if (url.host !== release.host) return new Response(null, { status: 404 });
  if (release.expires && Date.now() >= release.expires) {
    return new Response("Preview expired", { status: 410, headers: noStore });
  }
  if (url.protocol !== "https:") return Response.redirect(base + url.pathname + url.search, 308);
  const target = route(url.pathname);
  if (target.redirect)
    return new Response(null, {
      status: target.status,
      headers: { Location: target.redirect + url.search },
    });

  if (target.api) {
    const id = crypto.randomUUID();
    const response = await env.API.fetch(forward(req, release.host, id));
    const result = new Response(response.body, response);
    result.headers.set("X-Request-Id", id);
    return result;
  }
  if (target.asset && !target.schema) {
    if (!["GET", "HEAD"].includes(req.method)) return new Response(null, { status: 405 });
    return env.CONSOLE.fetch(new Request(base + target.asset, { method: req.method }));
  }
  return env.PUBLIC.fetch(publicRequest(req));
}

export default {
  async fetch(req: Request, env: Env) {
    const res = await serve(req, env).catch(() => {
      console.error({ event: "upstream_failed" });
      return new Response("Temporarily unavailable", { status: 503, headers: noStore });
    });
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

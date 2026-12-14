import release from "./release.json" with { type: "json" };

export default {
  async fetch(req: Request, env: { ASSETS: Fetcher }) {
    const path = new URL(req.url).pathname;
    if (!path.startsWith("/console/")) return new Response(null, { status: 404 });
    const file = await env.ASSETS.fetch(req);
    const result = new Response(file.body, file);
    if (path === "/console/index.html") {
      result.headers.set("Content-Security-Policy", release.csp);
      result.headers.set("Cache-Control", "no-store");
    }
    result.headers.set("X-Nextgen-Service", "console");
    result.headers.set("X-Nextgen-Service-Release", release.slot);
    return result;
  },
};

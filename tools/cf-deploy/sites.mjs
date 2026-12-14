import { isMarkdownPreferred } from "fumadocs-core/negotiation";

const methods = new Map([
  ["/docs/api/search", ["GET"]],
  ["/docs/api/mcp", ["GET", "POST", "DELETE"]],
  ["/docs/api/feedback", ["POST"]],
]);

export async function site(req, env, { assets, pages, moved }, api) {
  const url = new URL(req.url);
  const allowed = methods.get(url.pathname);
  if (allowed) {
    if (!allowed.includes(req.method))
      return new Response(null, { status: 405, headers: { Allow: allowed.join(", ") } });
    const response = await api(req);
    const result = new Response(response.body, response);
    result.headers.delete("Set-Cookie");
    result.headers.set("Cache-Control", "no-store");
    return result;
  }
  if (!["GET", "HEAD"].includes(req.method)) return new Response(null, { status: 405 });
  if (url.pathname.startsWith("/schemas/v1/")) {
    url.pathname = `/__site${url.pathname}`;
    const file = await env.ASSETS.fetch(new Request(url, { method: req.method }));
    const res = new Response(file.body, file);
    res.headers.set("Content-Type", "application/schema+json");
    res.headers.set("Access-Control-Allow-Origin", "*");
    res.headers.set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'");
    return res;
  }
  const path = url.pathname.replace(/\/$/, "") || "/";
  if (path === "/.well-known/security.txt")
    return Response.redirect("https://zitadel.com/.well-known/security.txt", 307);
  const docs = path === "/docs" || path.startsWith("/docs/");
  const legacy = path.replace(/\.md$/, "");
  if (Object.hasOwn(moved, legacy)) {
    url.pathname = moved[legacy] + (path.endsWith(".md") ? ".md" : "");
    return Response.redirect(url, 308);
  }

  // Never expose the raw HTML at its internal asset path without the page policy.
  const page = Object.hasOwn(pages, path) && path !== "/404" && path !== "/docs/404";
  let asset = path;
  if (page && docs && isMarkdownPreferred(req))
    asset = path === "/docs" ? "/docs/index.md" : `${path}.md`;
  let policy;
  let status = 200;
  if (!Object.hasOwn(assets, asset)) {
    status = page ? 200 : 404;
    [asset, policy] = pages[page ? path : docs ? "/docs/404" : "/404"];
  }
  url.pathname = `/__site${asset}`;
  url.search = "";
  const file = await env.ASSETS.fetch(new Request(url, { method: req.method }));
  if (file.status !== 200) return new Response(null, { status: 502 });
  const headers = new Headers(file.headers);
  if (policy) headers.set("Content-Security-Policy", policy);
  if (page && docs) headers.append("Vary", "Accept");
  if (asset.endsWith(".md")) headers.set("Content-Type", "text/markdown; charset=utf-8");
  if (asset.endsWith(".md") || ["/docs/openapi.json", "/docs/llms-full.txt"].includes(asset))
    headers.set("CDN-Cache-Control", "public, max-age=60");
  if (asset === "/docs/mock-service-worker.js") {
    headers.set(
      "Content-Security-Policy",
      "object-src 'none'; base-uri 'self'; frame-ancestors 'none'",
    );
    headers.set("Service-Worker-Allowed", "/docs/");
  }
  if (asset === "/changelog/feed.xml")
    headers.set("Content-Type", "application/atom+xml; charset=utf-8");
  headers.set(
    "Cache-Control",
    asset.includes("/_next/static/") ? "public, max-age=31536000, immutable" : "no-cache",
  );
  return new Response(file.body, { status, headers });
}

import { isMarkdownPreferred } from "fumadocs-core/negotiation";

const methods = new Map([
  ["/docs/api/search", ["GET"]],
  ["/docs/api/mcp", ["GET", "POST", "DELETE"]],
  ["/docs/api/feedback", ["POST"]],
]);

// Never send the console session, Access headers or service credentials to vinext.
async function docsApi(req, binding) {
  const headers = new Headers();
  for (const key of ["accept", "content-type", "mcp-protocol-version", "mcp-session-id"]) {
    const value = req.headers.get(key);
    if (value) headers.set(key, value);
  }
  const response = await binding.fetch(req.url, {
    method: req.method,
    redirect: "manual",
    headers,
    body: req.body,
  });
  const result = new Response(response.body, response);
  result.headers.delete("Set-Cookie");
  result.headers.set("Cache-Control", "no-store");
  return result;
}

export async function site(req, env, { assets, pages, moved }) {
  const url = new URL(req.url);
  const allowed = methods.get(url.pathname);
  if (allowed) {
    if (!allowed.includes(req.method))
      return new Response(null, { status: 405, headers: { Allow: allowed.join(", ") } });
    return docsApi(req, env.DOCS);
  }
  if (!["GET", "HEAD"].includes(req.method)) return new Response(null, { status: 405 });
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
  url.pathname = asset;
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

// Same public Go routes as vercel.json. The two cron endpoints stay private.
const api =
  /^\/(?:api\/|console\/runtime\.json$|livez$|readyz$|csp-report$|(?:__nextgen\/)?idp\/[^/]+\/callback$|oauth\/|\.well-known\/(?:oauth-authorization-server|oauth-protected-resource)\/|(?:auth_attempts|branding|deployments|events|flow|flow_definitions|grants|idps|policies|projects|releases|schemas|sessions|teams|users|variables)(?:\/|$))/;

export function route(path) {
  if (path === "/console") return { redirect: "/console/", status: 308 };
  if (path === "/ui/console") return { redirect: "/console/", status: 307 };
  if (path.startsWith("/ui/console/")) return { redirect: path.slice(3), status: 307 };
  if (path.startsWith("/schemas/v1/")) return { asset: path, schema: true };
  if (api.test(path)) return { api: true };
  if (path.startsWith("/console/")) {
    return { asset: /^\/console\/(assets|favicons)\//.test(path) ? path : "/console/index.html" };
  }
  return {};
}

// A service binding is private, but the incoming request can still contain
// a signed-in user's cookies or an Access token. Only Go receives credentials.
export function publicRequest(req) {
  const headers = new Headers();
  for (const key of ["accept", "content-type", "mcp-protocol-version", "mcp-session-id"]) {
    const value = req.headers.get(key);
    if (value) headers.set(key, value);
  }
  const init = { method: req.method, headers, redirect: "manual" };
  if (req.body) Object.assign(init, { body: req.body, duplex: "half" });
  return new Request(req.url, init);
}

export function forward(req, host, id) {
  const request = new Request(req);
  const ip = req.headers.get("cf-connecting-ip");
  for (const key of [...request.headers.keys()]) {
    if (
      /^(?:forwarded$|x-forwarded-|x-vercel-|x-real-ip$|x-request-id$|cf-access-|traceparent$|tracestate$|baggage$)/i.test(
        key,
      )
    )
      request.headers.delete(key);
  }
  request.headers.set("X-Forwarded-Host", host);
  const cookies = (req.headers.get("cookie") || "")
    .split(";")
    .map((cookie) => cookie.trim())
    .filter((cookie) => cookie && !cookie.startsWith("CF_Authorization="));
  if (cookies.length) request.headers.set("Cookie", cookies.join("; "));
  else request.headers.delete("Cookie");
  request.headers.set("X-Forwarded-Proto", "https");
  if (ip) request.headers.set("X-Forwarded-For", ip);
  request.headers.set("X-Vercel-Id", id);
  return request;
}

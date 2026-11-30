// zitadel-cli: managed-file v1
const PROXY_PATH = "/__nextgen";
const METADATA_PATH = "/.well-known/oauth-authorization-server/__nextgen";
const ISSUER_PATH = "/.well-known/oauth-authorization-server";
const EXCHANGE_PATHS = ["/sessions/exchange", "/api/v1/sessions/exchange"];

const forwardedRequests = new WeakSet();

function isLocalHost(host) {
  try {
    const hostname = new URL(`http://${host}`).hostname.toLowerCase();
    return (
      hostname === "localhost" || hostname === "[::1]" || /^127(?:\.\d{1,3}){3}$/.test(hostname)
    );
  } catch {
    return false;
  }
}

function encodeProjectId(projectId) {
  return [...new TextEncoder().encode(projectId)]
    .map((byte) => {
      const char = String.fromCharCode(byte);
      return /[A-Za-z0-9_-]/.test(char)
        ? char
        : `%${byte.toString(16).toUpperCase().padStart(2, "0")}`;
    })
    .join("");
}

function cookieName(req, projectId) {
  const proto = (
    firstForwarded(req.headers["x-forwarded-proto"]) ?? (req.socket.encrypted ? "https" : "http")
  ).toLowerCase();
  const host = firstForwarded(req.headers["x-forwarded-host"]) ?? req.headers.host ?? "";
  const prefix =
    proto === "http" && isLocalHost(host) ? "zitadel_session" : "__Host-zitadel_session";
  return `${prefix}_${encodeProjectId(projectId)}`;
}

/** The cookie name without the `__Host-` prefix the server and the app put on a secure cookie. */
function cookieBaseName(cookie) {
  const name = cookie.split("=")[0].trim();
  return name.toLowerCase().startsWith("__host-") ? name.slice("__Host-".length) : name;
}

/** Whether a cookie is one of the session cookies of Zitadel or of an app of this server. */
function isSessionCookie(cookie) {
  const base = cookieBaseName(cookie);
  return base === "zitadel_session" || base.startsWith("zitadel_session_");
}

/** Whether a cookie is the server's own session cookie, which the proxy renames to the app's. */
function isServerSessionCookie(cookie) {
  const name = cookie.split("=")[0].trim();
  return name === "zitadel_session" || name === "__Host-zitadel_session";
}

/** Whether a cookie has one of the names an earlier release used, which the proxy neither reads nor passes on. */
function isEarlierSessionCookie(cookie) {
  const name = cookie.split("=")[0].trim();
  return name === "__nextgen_session" || name.startsWith("__nextgen_session_");
}

function parseCookies(header) {
  return (header ?? "")
    .split(";")
    .map((cookie) => cookie.trim())
    .filter((cookie) => cookie !== "");
}

function firstForwarded(value) {
  return value?.split(",")[0]?.trim() || undefined;
}

function isSameOrigin(req) {
  const site = req.headers["sec-fetch-site"];
  if (site !== undefined) {
    return site === "same-origin";
  }
  const origin = req.headers.origin;
  if (origin === undefined) {
    return true;
  }
  const host = firstForwarded(req.headers["x-forwarded-host"]);
  try {
    return host !== undefined && new URL(origin).host === host;
  } catch {
    return false;
  }
}

function isExchange(req, path) {
  return req.method === "POST" && EXCHANGE_PATHS.includes(path.split("?")[0]);
}

function attachSecret(req, path, secret) {
  if (isExchange(req, path) && isSameOrigin(req) && !req.headers.authorization) {
    req.headers.authorization = `Bearer ${secret}`;
  }
}

function forwardSessionCookie(req, projectId) {
  const name = cookieName(req, projectId);
  const cookies = parseCookies(req.headers.cookie);
  const own = cookies.find((cookie) => cookie.startsWith(`${name}=`));
  const others = cookies.filter(
    (cookie) => !isSessionCookie(cookie) && !isEarlierSessionCookie(cookie),
  );
  const next = own ? [...others, `__Host-zitadel_session=${own.slice(name.length + 1)}`] : others;
  if (next.length > 0) {
    req.headers.cookie = next.join("; ");
  } else {
    delete req.headers.cookie;
  }
}

function forwardRequest(req, path, settings) {
  if (forwardedRequests.has(req)) {
    return;
  }
  forwardedRequests.add(req);
  req.headers["x-forwarded-prefix"] = PROXY_PATH;
  req.headers["x-zitadel-login-path"] = "/login";
  attachSecret(req, path, settings.secret);
  if (settings.projectId) {
    forwardSessionCookie(req, settings.projectId);
  }
}

function renameSessionCookie(setCookie, name) {
  const [pair, ...attributes] = setCookie.split(";").map((part) => part.trim());
  const equals = pair.indexOf("=");
  const value = equals === -1 ? "=" : pair.slice(equals);
  const kept = attributes.filter((part) => /^(max-age|expires)=/i.test(part));
  const parts = [`${name}${value}`, "Path=/", ...kept, "HttpOnly", "SameSite=Lax"];
  return (name.startsWith("__Host-") ? [...parts, "Secure"] : parts).join("; ");
}

function rewriteSetCookies(proxyRes, req, projectId) {
  const setCookies = proxyRes.headers["set-cookie"];
  if (!setCookies || !projectId) {
    return;
  }
  const name = cookieName(req, projectId);
  const others = setCookies.filter(
    (cookie) => !isSessionCookie(cookie) && !isEarlierSessionCookie(cookie),
  );
  const sessions = setCookies
    .filter(isServerSessionCookie)
    .map((cookie) => renameSessionCookie(cookie, name));
  proxyRes.headers["set-cookie"] = [...others, ...sessions];
}

/** Cuts the `/.well-known/{name}` that RFC 8414 puts before an issuer path off a path. */
function issuerPart(path) {
  return path.replace(/^\/\.well-known\/[^/]+(?=\/oauth(?:\/|$))/, "");
}

/**
 * Whether a request path names an `oauth` segment, once percent-decoded. Only those
 * requests are judged by {@link refusesOAuth}; a path that is not decodable and names none
 * is forwarded as sent, as the server rejects it.
 */
function namesOAuth(path) {
  let decoded = path;
  try {
    decoded = decodeURIComponent(path);
  } catch {
    // Malformed encoding: judge the path as it was sent.
  }
  return /(?:^|\/)oauth(?:\/|$)/.test(decoded);
}

function refusesOAuth(url, prefix, projectId) {
  if (prefix !== METADATA_PATH && !namesOAuth(url.split("?")[0])) {
    return false;
  }
  try {
    const raw = decodeURIComponent(url.split("?")[0]);
    if (
      /[?#\\]/.test(raw) ||
      [...raw].some((char) => char.charCodeAt(0) < 0x20 || char === "\x7f")
    ) {
      return true;
    }
    const dotted = /(?:^|\/)\.\.?(?:\/|$)|%2e/i.test(raw);
    const path = new URL(`http://zitadel.local${raw}`).pathname;
    const at = path.indexOf(prefix);
    if (at === -1) {
      return true;
    }
    const segments = issuerPart(path.slice(at + prefix.length))
      .split("/")
      .filter((segment) => segment !== "");
    const own =
      Boolean(projectId) && !dotted && segments[0] === "oauth" && segments[1] === projectId;
    if (prefix === METADATA_PATH) {
      return !(own && segments.length === 2);
    }
    return segments[0] === "oauth" && !own;
  } catch {
    return true;
  }
}

function isUnder(path, prefix) {
  return path === prefix || path.startsWith(`${prefix}/`);
}

function notFoundPlain(res) {
  res.statusCode = 404;
  res.end();
  return false;
}

function notFound(res) {
  res.statusCode = 404;
  res.setHeader("content-type", "application/json");
  res.setHeader("cache-control", "no-store");
  res.end(
    JSON.stringify({
      error: "invalid_request",
      error_description: "no authorization server at this issuer",
    }),
  );
  return false;
}

const SECRET_MISSING =
  "ZITADEL_PROJECT_SECRET is not set; add it to .env.local (zitadel setup writes it).";

function misconfigured(res, message) {
  res.statusCode = 500;
  res.setHeader("content-type", "application/json");
  res.end(JSON.stringify({ error: "server_error", error_description: message }));
  return false;
}

function entry(target, prefix, rewrite, settings) {
  return {
    target,
    changeOrigin: true,
    xfwd: true,
    rewrite,
    bypass: (req, res) => {
      if (!isUnder(req.url.split("?")[0], prefix)) {
        return notFoundPlain(res);
      }
      if (settings.urlProblem) {
        return misconfigured(res, settings.urlProblem);
      }
      if (refusesOAuth(req.url, prefix, settings.projectId)) {
        return notFound(res);
      }
      req.headers["x-forwarded-host"] ??= req.headers[":authority"] ?? req.headers.host;
      const upstream = rewrite(req.url);
      if (
        !settings.secret &&
        isExchange(req, upstream) &&
        isSameOrigin(req) &&
        !req.headers.authorization
      ) {
        return misconfigured(res, SECRET_MISSING);
      }
      forwardRequest(req, upstream, settings);
      return undefined;
    },
    configure: (proxy) => {
      proxy.on("proxyRes", (proxyRes, req) => rewriteSetCookies(proxyRes, req, settings.projectId));
    },
  };
}

function rewriteProxyPath(path) {
  const rest = path.slice(PROXY_PATH.length);
  return rest.startsWith("/") ? rest : `/${rest}`;
}

function rewriteMetadataPath(path) {
  return path.replace(METADATA_PATH, ISSUER_PATH);
}

function urlProblemOf(url) {
  if (!url) {
    return "ZITADEL_URL is not set; add it to .env.local (zitadel setup writes it).";
  }
  if (!URL.canParse(url) || !["http:", "https:"].includes(new URL(url).protocol)) {
    return "ZITADEL_URL is not an http(s) URL; set it to the origin of your Zitadel server.";
  }
  const parsed = new URL(url);
  if (parsed.pathname !== "/" || parsed.search !== "" || parsed.hash !== "") {
    return "ZITADEL_URL must be an origin with no path, query or fragment.";
  }
  return undefined;
}

/**
 * Builds the two proxy entries. It never throws: Vite evaluates the config for every
 * command, so a missing or bad variable is answered per request, with a 500 that names
 * it, and `vite build` loads the config regardless.
 */
export function zitadelProxy(env, fallbackUrl) {
  const url = env.ZITADEL_URL || fallbackUrl;
  const urlProblem = urlProblemOf(url);
  const settings = {
    secret: env.ZITADEL_PROJECT_SECRET || undefined,
    projectId: env.ZITADEL_PROJECT_ID,
    urlProblem,
  };
  const target = urlProblem ? "http://localhost" : new URL(url).origin;
  return {
    [PROXY_PATH]: entry(target, PROXY_PATH, rewriteProxyPath, settings),
    [METADATA_PATH]: entry(target, METADATA_PATH, rewriteMetadataPath, settings),
  };
}

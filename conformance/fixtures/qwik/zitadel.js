import { existsSync, readFileSync } from "node:fs";

const PROXY_PATH = "/__nextgen";
const METADATA_PATH = "/.well-known/oauth-authorization-server/__nextgen";
const ISSUER_PATH = "/.well-known/oauth-authorization-server";
const EXCHANGE_PATHS = ["/sessions/exchange", "/api/v1/sessions/exchange"];
const ENV_FILES = [".env", ".env.local", ".env.development", ".env.development.local"];
const LOCAL_HOSTS = ["localhost", "127.0.0.1", "[::1]"];

function readEnvFile(file) {
  const values = {};
  for (const line of readFileSync(file, "utf8").split("\n")) {
    const at = line.indexOf("=");
    if (at !== -1) {
      values[line.slice(0, at).replace("export ", "").trim()] = line.slice(at + 1).trim();
    }
  }
  return values;
}

function loadFileEnv() {
  const values = {};
  for (const file of ENV_FILES) {
    if (existsSync(file)) {
      Object.assign(values, readEnvFile(file));
    }
  }
  return values;
}

function env(name, fileEnv) {
  return process.env[name] ?? fileEnv[name];
}

function isLocalHost(host) {
  return LOCAL_HOSTS.some((local) => host.startsWith(local));
}

function cookieName(req, projectId) {
  const proto = req.headers["x-forwarded-proto"] ?? (req.socket.encrypted ? "https" : "http");
  const host = req.headers["x-forwarded-host"] ?? req.headers.host ?? "";
  const prefix =
    proto === "http" && isLocalHost(host) ? "zitadel_session" : "__Host-zitadel_session";
  return `${prefix}_${encodeURIComponent(projectId)}`;
}

function isSessionCookie(cookie) {
  return cookie.includes("zitadel_session");
}

function parseCookies(header) {
  return (header ?? "")
    .split(";")
    .map((cookie) => cookie.trim())
    .filter((cookie) => cookie !== "");
}

function attachSecret(proxyReq, secret) {
  const pathname = new URL(proxyReq.path, "http://zitadel.local").pathname;
  const isExchange = proxyReq.method === "POST" && EXCHANGE_PATHS.includes(pathname);
  if (isExchange && !proxyReq.getHeader("authorization")) {
    proxyReq.setHeader("authorization", `Bearer ${secret}`);
  }
}

function forwardSessionCookie(proxyReq, req, projectId) {
  const name = cookieName(req, projectId);
  const cookies = parseCookies(proxyReq.getHeader("cookie"));
  const own = cookies.find((cookie) => cookie.startsWith(`${name}=`));
  const others = cookies.filter((cookie) => !isSessionCookie(cookie));
  const next = own ? [...others, `__Host-zitadel_session=${own.slice(name.length + 1)}`] : others;
  if (next.length > 0) {
    proxyReq.setHeader("cookie", next.join("; "));
  } else {
    proxyReq.removeHeader("cookie");
  }
}

function forwardRequest(proxyReq, req, settings) {
  proxyReq.setHeader("x-forwarded-prefix", PROXY_PATH);
  proxyReq.setHeader("x-zitadel-login-path", "/login");
  attachSecret(proxyReq, settings.secret);
  if (settings.projectId) {
    forwardSessionCookie(proxyReq, req, settings.projectId);
  }
}

function renameSessionCookie(setCookie, name) {
  const [pair, ...attributes] = setCookie.split(";").map((part) => part.trim());
  const kept = attributes.filter((part) => /^(max-age|expires)=/i.test(part));
  const parts = [
    `${name}${pair.slice(pair.indexOf("="))}`,
    "Path=/",
    ...kept,
    "HttpOnly",
    "SameSite=Lax",
  ];
  return (name.startsWith("__Host-") ? [...parts, "Secure"] : parts).join("; ");
}

function rewriteSetCookies(proxyRes, req, projectId) {
  const setCookies = proxyRes.headers["set-cookie"];
  if (!setCookies || !projectId) {
    return;
  }
  const name = cookieName(req, projectId);
  const others = setCookies.filter((cookie) => !isSessionCookie(cookie));
  const sessions = setCookies
    .filter(isSessionCookie)
    .map((cookie) => renameSessionCookie(cookie, name));
  proxyRes.headers["set-cookie"] = [...others, ...sessions];
}

function isForeignOAuth(url, projectId) {
  const path = decodeURIComponent(url.split("?")[0]);
  const parts = path.slice(path.indexOf(PROXY_PATH) + PROXY_PATH.length).split("/");
  if (!parts.includes("oauth")) {
    return false;
  }
  const own = parts[1] === "oauth" && parts[2] === projectId;
  return !own || parts.includes(".") || parts.includes("..");
}

function refusesOAuth(req, projectId) {
  try {
    return isForeignOAuth(req.url, projectId);
  } catch {
    return true;
  }
}

function notFound(res) {
  res.statusCode = 404;
  res.setHeader("content-type", "application/json");
  res.end(
    JSON.stringify({
      error: "invalid_request",
      error_description: "no authorization server at this issuer",
    }),
  );
  return false;
}

function entry(target, rewrite, settings) {
  return {
    target,
    changeOrigin: true,
    xfwd: true,
    rewrite,
    pathRewrite: rewrite,
    bypass: (req, res) => (refusesOAuth(req, settings.projectId) ? notFound(res) : undefined),
    onProxyReq: (proxyReq, req) => forwardRequest(proxyReq, req, settings),
    onProxyRes: (proxyRes, req) => rewriteSetCookies(proxyRes, req, settings.projectId),
    configure: (proxy) => {
      proxy.on("proxyReq", (proxyReq, req) => forwardRequest(proxyReq, req, settings));
      proxy.on("proxyRes", (proxyRes, req) => rewriteSetCookies(proxyRes, req, settings.projectId));
    },
  };
}

function rewriteProxyPath(path) {
  return path.slice(PROXY_PATH.length) || "/";
}

function rewriteMetadataPath(path) {
  return path.replace(METADATA_PATH, ISSUER_PATH);
}

export function zitadelProxy() {
  const fileEnv = loadFileEnv();
  const url = env("ZITADEL_URL", fileEnv);
  const secret = env("ZITADEL_PROJECT_SECRET", fileEnv);
  if (!url) {
    throw new Error("ZITADEL_URL is not set; add it to .env.local (zitadel setup writes it).");
  }
  if (!secret) {
    throw new Error(
      "ZITADEL_PROJECT_SECRET is not set; add it to .env.local (zitadel setup writes it).",
    );
  }
  const settings = { secret, projectId: env("ZITADEL_PROJECT_ID", fileEnv) };
  const target = new URL(url).origin;
  return {
    [PROXY_PATH]: entry(target, rewriteProxyPath, settings),
    [METADATA_PATH]: entry(target, rewriteMetadataPath, settings),
  };
}

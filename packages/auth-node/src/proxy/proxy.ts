import { defaultLoginPath } from "../config/config.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelHostedSession } from "../session/sources.ts";
import { readCookies } from "../session/sources.ts";

/**
 * The reserved path of the web components.
 */
export const hostedProxyPath = "/__nextgen";

/**
 * Where RFC 8414 puts the metadata of the OAuth issuers that are served under
 * {@link hostedProxyPath}. It is outside that path.
 */
export const wellKnownPath: string = `/.well-known/oauth-authorization-server${hostedProxyPath}/oauth/`;

// The address that a Node server saw, which `toNodeHandler` notes.
const peerAddress = Symbol.for("zitadel.auth.peer");

const maxBody = 1 << 20;
const serverCookie = "zitadel_session";

const dropped = [
  "proxy-authorization",
  "accept-encoding",
  "cookie",
  "forwarded",
  "host",
  "connection",
  "content-length",
  "keep-alive",
  "transfer-encoding",
  "te",
  "upgrade",
];

/**
 * A cookie name without the `__Host-` prefix.
 */
function bare(name: string): string {
  return name.replace(/^__Host-/, "");
}

/**
 * A session cookie of the server or of any application.
 */
function isSessionCookie(name: string): boolean {
  return bare(name) === serverCookie || bare(name).startsWith(`${serverCookie}_`);
}

/**
 * Moves a redirect onto the application: only the path, the query and the
 * fragment of the answer survive.
 */
function location(value: string, request: URL): string | undefined {
  if (value === "" || /[\\\r\n]/.test(value) || /^(?!https?:)[a-z][a-z0-9+.-]*:/i.test(value)) {
    return undefined;
  }
  const target = URL.parse(value, request);
  if (target === null) {
    return undefined;
  }
  return `/${target.pathname.replace(/^\/+/, "")}${target.search}${target.hash}`;
}

/**
 * Decides which headers and cookies pass between the browser and ZITADEL.
 *
 * @example
 * ```ts
 * const headers = new ZitadelProxyHeaders({ appCookie, app: new URL("https://app.example.com") });
 * ```
 */
export class ZitadelProxyHeaders {
  readonly appCookie: string;
  readonly app: URL;
  readonly #options: {
    /**
     * The name of the session cookie of the application.
     */
    readonly appCookie: string;
    /**
     * The public address of the application.
     */
    readonly app: URL;
    /**
     * The login page of the application.
     */
    readonly loginPath?: string | undefined;
    /**
     * The address that the request came from.
     */
    readonly peer?: string | undefined;
    /**
     * Keeps the `X-Forwarded-For` of the request.
     */
    readonly trusted?: boolean | undefined;
    /**
     * The value of the cookie of the server that goes up, only with the session
     * probe of a browser without a cookie of the application.
     */
    readonly sharedCookie?: string | undefined;
  };

  constructor(options: {
    /**
     * The name of the session cookie of the application.
     */
    readonly appCookie: string;
    /**
     * The public address of the application.
     */
    readonly app: URL;
    /**
     * The login page of the application.
     */
    readonly loginPath?: string | undefined;
    /**
     * The address that the request came from.
     */
    readonly peer?: string | undefined;
    /**
     * Keeps the `X-Forwarded-For` of the request.
     */
    readonly trusted?: boolean | undefined;
    /**
     * The value of the cookie of the server that goes up, only with the session
     * probe of a browser without a cookie of the application.
     */
    readonly sharedCookie?: string | undefined;
  }) {
    this.appCookie = options.appCookie;
    this.app = options.app;
    this.#options = options;
  }

  /**
   * Removes what must not reach ZITADEL, renames the session cookie and says how
   * the request reached the application. The `Authorization` of the caller
   * passes.
   */
  request(incoming: Headers): Headers {
    const { loginPath, peer, trusted, sharedCookie } = this.#options;
    const out = new Headers(incoming);
    const hops = (incoming.get("connection") ?? "").split(",").map((one) => one.trim());
    for (const name of [...dropped, ...hops.filter((one) => /^[\w-]+$/.test(one))]) {
      out.delete(name);
    }
    for (const name of [...out.keys()]) {
      if (
        (name.startsWith("x-zitadel-") && name !== "x-zitadel-csrf") ||
        name.startsWith("x-forwarded-")
      ) {
        out.delete(name);
      }
    }
    const cookies: string[] = [];
    let own = sharedCookie;
    for (const part of (incoming.get("cookie") ?? "").split(";")) {
      const at = part.indexOf("=");
      const name = part.slice(0, at).trim();
      const value = part.slice(at + 1).trim();
      if (at <= 0) {
        continue;
      }
      if (name === this.appCookie) {
        own = value;
        // Only the cookies of ZITADEL go up: those of the application stay with it.
      } else if (bare(name).startsWith("_z")) {
        cookies.push(`${name}=${value}`);
      }
    }
    if (own) {
      cookies.push(`__Host-${serverCookie}=${own}`);
    }
    if (cookies.length > 0) {
      out.set("cookie", cookies.join("; "));
    }
    out.set("x-forwarded-prefix", hostedProxyPath);
    out.set("x-forwarded-host", this.app.host);
    out.set("x-forwarded-proto", this.app.protocol.replace(":", ""));
    if (loginPath) {
      // The server accepts a path only, without a query.
      out.set("x-zitadel-login-path", loginPath.split(/[?#]/, 1)[0] as string);
    }
    const sent = trusted ? incoming.get("x-forwarded-for") : null;
    const chain = [sent, peer].filter(Boolean).join(", ");
    if (chain) {
      out.set("x-forwarded-for", chain);
    }
    return out;
  }

  /**
   * Removes encodings, moves redirects onto the application and renames the
   * session cookie of the server to the one of the application. An answer that
   * writes a session cookie is kept by no cache.
   */
  response(incoming: Headers, request: URL): Headers {
    const out = new Headers(incoming);
    for (const name of ["set-cookie", "content-encoding", "content-length", "location"]) {
      out.delete(name);
    }
    for (const cookie of incoming.getSetCookie()) {
      const [pair = "", ...attributes] = cookie.split(";").map((part) => part.trim());
      const at = pair.indexOf("=");
      const name = pair.slice(0, at);
      if (bare(name) === serverCookie) {
        const kept = attributes.filter(
          (one) => !/^(path|domain|httponly|samesite|secure)(=|$)/i.test(one),
        );
        const secure = this.appCookie.startsWith("__Host-") ? ["Secure"] : [];
        out.append(
          "set-cookie",
          [
            `${this.appCookie}=${pair.slice(at + 1)}`,
            "Path=/",
            ...kept,
            "HttpOnly",
            "SameSite=Lax",
            ...secure,
          ].join("; "),
        );
        out.set("cache-control", "private, no-store");
      } else if (!isSessionCookie(name)) {
        out.append("set-cookie", cookie);
      }
    }
    const moved = incoming.get("location");
    const kept = moved === null ? undefined : location(moved, request);
    if (kept !== undefined) {
      out.set("location", kept);
    }
    return out;
  }
}

async function limited(
  stream: ReadableStream<Uint8Array>,
  signal: AbortSignal,
): Promise<Uint8Array<ArrayBuffer> | undefined> {
  const reader = stream.getReader();
  const late = new Promise<never>((_done, fail) => {
    signal.addEventListener("abort", () => fail(signal.reason), { once: true });
  });
  const chunks: Uint8Array[] = [];
  let length = 0;
  for (;;) {
    const { done, value } = await Promise.race([reader.read(), late]);
    if (done) {
      break;
    }
    length += value.length;
    if (length > maxBody) {
      await reader.cancel();
      return undefined;
    }
    chunks.push(value);
  }
  const data = new Uint8Array(length);
  let at = 0;
  for (const chunk of chunks) {
    data.set(chunk, at);
    at += chunk.length;
  }
  return data;
}

function decoded(path: string): string | undefined {
  try {
    return decodeURIComponent(path);
  } catch {
    return undefined;
  }
}

// The answer of the server for an issuer that it does not serve.
function foreignIssuer(): Response {
  const body = {
    error: "invalid_request",
    error_description: "no authorization server at this issuer",
  };
  return new Response(JSON.stringify(body), {
    status: 404,
    headers: { "content-type": "application/json", "cache-control": "no-store" },
  });
}

/**
 * Serves the web components of the hosted login on the origin of the
 * application, under the reserved path and {@link wellKnownPath}, and passes the
 * calls to ZITADEL.
 *
 * @example
 * ```ts
 * const response = await proxy.fetch(request);
 * ```
 */
export class ZitadelHostedProxy {
  readonly #hosted: ZitadelHostedSession;
  readonly #server: URL;
  readonly #app: URL | undefined;
  readonly #loginPath: string;
  readonly #clientAddress: ((request: Request) => string | undefined) | undefined;

  /**
   * @throws ZitadelAuthError `config_invalid`
   */
  constructor(options: {
    readonly hosted: ZitadelHostedSession;
    /**
     * The address of ZITADEL, the issuer.
     */
    readonly server: string;
    /**
     * The public address of the application. Without it, each request names it.
     */
    readonly app?: string | undefined;
    /**
     * The login page that ZITADEL is told. Default `/login`.
     */
    readonly loginPath?: string | undefined;
    /**
     * The address of the peer. Default: what `toNodeHandler` saw.
     */
    readonly clientAddress?: ((request: Request) => string | undefined) | undefined;
  }) {
    const server = URL.parse(options.server);
    const app = options.app === undefined ? undefined : URL.parse(options.app);
    if (server === null || !["https:", "http:"].includes(server.protocol)) {
      throw new ZitadelAuthError("config_invalid", { field: "issuer" });
    }
    if (app === null || app?.host === "") {
      throw new ZitadelAuthError("config_invalid", { field: "redirectUrl" });
    }
    this.#hosted = options.hosted;
    this.#server = server;
    this.#app = app;
    this.#loginPath = options.loginPath ?? defaultLoginPath;
    this.#clientAddress = options.clientAddress;
  }

  /**
   * Passes a call of the reserved path to ZITADEL. Every other path gives 404.
   */
  readonly fetch = async (request: Request): Promise<Response> => {
    const url = new URL(request.url);
    const found = this.#allowed(url);
    if (found === "foreign") {
      return foreignIssuer();
    }
    if (found === undefined) {
      return new Response(null, { status: 404 });
    }
    const jar = readCookies(request);
    const { own, shared } = this.#hosted.cookies(request);
    const theirs = jar.get(shared);
    const probes =
      request.method === "GET" && !jar.has(own) && this.#isSession(found, "/sessions/me");
    const app = this.#app ?? this.#hosted.origin(request);
    const headers = new ZitadelProxyHeaders({
      appCookie: own,
      app,
      loginPath: this.#loginPath,
      peer:
        this.#clientAddress?.(request) ??
        (request as Request & { [peerAddress]?: string })[peerAddress],
      trusted: this.#hosted.trustsForwardedHeaders,
      sharedCookie: probes ? theirs : undefined,
    });
    const sent = headers.request(request.headers);
    // Only the exchange of a login that the application itself makes carries
    // the secret of the project.
    if (!sent.has("authorization") && this.#needsSecret(request, found, app)) {
      sent.set("authorization", `Bearer ${this.#hosted.projectSecret.reveal()}`);
    }
    let body: Uint8Array<ArrayBuffer> | undefined;
    const timeout = AbortSignal.timeout(this.#hosted.timeoutMs);
    if (request.body !== null) {
      try {
        body = await limited(request.body, timeout);
      } catch {
        return new Response(null, { status: timeout.aborted ? 408 : 400 });
      }
      if (body === undefined) {
        return new Response(null, { status: 413 });
      }
    }
    const base = this.#server.href.replace(/\/$/, "");
    const path = encodeURI(found).replaceAll("?", "%3F").replaceAll("#", "%23");
    try {
      const response = await this.#hosted.fetch(`${base}${path}${url.search}`, {
        method: request.method,
        headers: sent,
        redirect: "manual",
        signal: AbortSignal.any([request.signal, timeout]),
        ...(body !== undefined && { body }),
      });
      const probed = probes && Boolean(theirs);
      return await this.#answer(request, found, response, headers, probed, timeout);
    } catch {
      return new Response(JSON.stringify({ title: "ZITADEL is not reachable", status: 502 }), {
        status: 502,
        headers: { "content-type": "application/problem+json" },
      });
    }
  };

  // Rewrites the headers and keeps the cookie of the server and the one of the
  // application in step: a session that only the server's cookie holds is copied
  // when it is used, and retired when the application signs in or out.
  async #answer(
    request: Request,
    path: string,
    response: Response,
    headers: ZitadelProxyHeaders,
    probed: boolean,
    deadline: AbortSignal,
  ): Promise<Response> {
    const signedIn = response.headers
      .getSetCookie()
      .some((one) => bare(one.split("=", 1)[0]?.trim() ?? "") === serverCookie);
    const out = headers.response(response.headers, new URL(request.url));
    const { shared } = this.#hosted.cookies(request);
    const token = readCookies(request).get(shared);
    let body: BodyInit | null = response.body;
    const add = (cookie: string): void => {
      out.append("set-cookie", cookie);
      out.set("cache-control", "private, no-store");
    };
    if (token) {
      const signsOut = request.method === "DELETE" && this.#isSession(path, "/sessions/me");
      const signsIn =
        request.method === "POST" &&
        this.#isSession(path, "/sessions/exchange") &&
        response.status < 300 &&
        signedIn;
      if (signsOut || signsIn) {
        if (await this.#hosted.retire(token, signsOut)) {
          add(this.#hosted.cookie(request, shared, "", 0));
        }
      } else if (probed && response.status === 200 && !signedIn) {
        // Only the probe is kept in memory, so it has the limit of a request.
        const data = response.body === null ? undefined : await limited(response.body, deadline);
        if (data === undefined) {
          throw new ZitadelAuthError("server_unavailable", {});
        }
        const text = new TextDecoder().decode(data);
        body = data;
        const copied = await this.#hosted.copy(request, token, response.status, text);
        if (copied !== undefined) {
          add(copied);
        }
      }
    }
    return new Response(body, {
      status: response.status,
      statusText: response.statusText,
      headers: out,
    });
  }

  // Whether a path names an operation on the sessions of the project, with or
  // without the API prefix.
  #isSession(path: string, operation: string): boolean {
    const project = this.#hosted.projectId;
    return path.replace(/^\/api\/v1/, "") === `/projects/${project}${operation}`;
  }

  #needsSecret(request: Request, path: string, app: URL): boolean {
    if (request.method !== "POST" || !this.#isSession(path, "/sessions/exchange")) {
      return false;
    }
    const site = request.headers.get("sec-fetch-site");
    if (site !== null) {
      return site === "same-origin";
    }
    const origin = request.headers.get("origin");
    return origin === null || URL.parse(origin)?.host.toLowerCase() === app.host;
  }

  // The path at ZITADEL, for the API, the login providers and the OAuth issuer of
  // the own project. `foreign` is a path that names another issuer.
  #allowed(url: URL): string | undefined {
    const path = decoded(url.pathname);
    if (path === undefined) {
      return undefined;
    }
    const clean = !/%2f/i.test(url.pathname) && !/(^|\/)\.{1,2}(\/|$)|\/\/|\\/.test(path);
    const own = `/oauth/${this.#hosted.projectId}`;
    if (path.startsWith(wellKnownPath)) {
      return clean && path.slice(wellKnownPath.length) === this.#hosted.projectId
        ? `/.well-known/oauth-authorization-server${own}`
        : "foreign";
    }
    if (!path.startsWith(`${hostedProxyPath}/`)) {
      return undefined;
    }
    const rest = path.slice(hostedProxyPath.length);
    // An escaped form of oauth or .well-known cannot be shown to be the issuer.
    const head = url.pathname.slice(hostedProxyPath.length + 1).split("/", 1)[0] ?? "";
    const read = decoded(head);
    if (read !== head && ["oauth", ".well-known"].includes(read?.toLowerCase() ?? "")) {
      return "foreign";
    }
    const issuer = rest.replace(
      /^\/\.well-known\/(oauth-authorization-server|openid-configuration)/,
      "",
    );
    if (issuer === "/oauth" || issuer.startsWith("/oauth/")) {
      return clean && (issuer === own || issuer.startsWith(`${own}/`)) ? rest : "foreign";
    }
    return clean && (rest.startsWith("/api/v1/") || rest.startsWith("/idp/")) ? rest : undefined;
  }
}

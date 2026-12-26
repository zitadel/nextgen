import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelHostedSession } from "../session/hosted.ts";

/**
 * The reserved path of the web components.
 */
export const hostedProxyPath = "/__nextgen";

const maxBody = 1 << 20;
const serverCookie = "zitadel_session";

const dropped = [
  "authorization",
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

  constructor(options: {
    /**
     * The name of the session cookie of the application.
     */
    readonly appCookie: string;
    /**
     * The public address of the application.
     */
    readonly app: URL;
  }) {
    this.appCookie = options.appCookie;
    this.app = options.app;
  }

  /**
   * Removes what must not reach ZITADEL and renames the session cookie.
   */
  request(incoming: Headers): Headers {
    const out = new Headers(incoming);
    for (const name of dropped) {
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
    for (const part of (incoming.get("cookie") ?? "").split(";")) {
      const at = part.indexOf("=");
      const name = part.slice(0, at).trim();
      const value = part.slice(at + 1).trim();
      if (at <= 0) {
        continue;
      }
      if (name === this.appCookie) {
        cookies.push(`__Host-${serverCookie}=${value}`);
      } else if (!isSessionCookie(name) && !bare(name).startsWith("zitadel-")) {
        cookies.push(`${name}=${value}`);
      }
    }
    if (cookies.length > 0) {
      out.set("cookie", cookies.join("; "));
    }
    out.set("x-forwarded-prefix", hostedProxyPath);
    out.set("x-forwarded-host", this.app.host);
    out.set("x-forwarded-proto", this.app.protocol.replace(":", ""));
    return out;
  }

  /**
   * Removes encodings, moves redirects onto the application and renames the
   * session cookie of the server to the one of the application.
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

async function limited(request: Request): Promise<Uint8Array<ArrayBuffer> | undefined> {
  const chunks: Uint8Array[] = [];
  let length = 0;
  for await (const chunk of request.body as ReadableStream<Uint8Array>) {
    length += chunk.length;
    if (length > maxBody) {
      return undefined;
    }
    chunks.push(chunk);
  }
  const data = new Uint8Array(length);
  let at = 0;
  for (const chunk of chunks) {
    data.set(chunk, at);
    at += chunk.length;
  }
  return data;
}

/**
 * Serves the web components of the hosted login on the origin of the
 * application, under the reserved path, and passes the calls to ZITADEL.
 *
 * @example
 * ```ts
 * const response = await proxy.fetch(request);
 * ```
 */
export class ZitadelHostedProxy {
  readonly #hosted: ZitadelHostedSession;
  readonly #server: URL;
  readonly #headers: ZitadelProxyHeaders;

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
     * The public address of the application.
     */
    readonly app: string;
  }) {
    const server = URL.parse(options.server);
    const app = URL.parse(options.app);
    if (server === null || !["https:", "http:"].includes(server.protocol)) {
      throw new ZitadelAuthError("config_invalid", { field: "issuer" });
    }
    if (app === null || app.host === "") {
      throw new ZitadelAuthError("config_invalid", { field: "redirectUrl" });
    }
    this.#hosted = options.hosted;
    this.#server = server;
    this.#headers = new ZitadelProxyHeaders({ appCookie: options.hosted.cookieName, app });
  }

  /**
   * Passes a call of the reserved path to ZITADEL. Every other path gives 404.
   */
  readonly fetch = async (request: Request): Promise<Response> => {
    const url = new URL(request.url);
    const rest = this.#allowed(url);
    if (rest === undefined) {
      return new Response(null, { status: 404 });
    }
    const headers = this.#headers.request(request.headers);
    // Only the exchange of a login that the application itself makes carries
    // the secret of the project.
    if (this.#needsSecret(request, rest)) {
      headers.set("authorization", `Bearer ${this.#hosted.projectSecret.reveal()}`);
    }
    let body: Uint8Array<ArrayBuffer> | undefined;
    if (request.body !== null) {
      body = await limited(request);
      if (body === undefined) {
        return new Response(null, { status: 413 });
      }
    }
    const base = this.#server.href.replace(/\/$/, "");
    let response: Response;
    try {
      response = await this.#hosted.fetch(`${base}${rest}${url.search}`, {
        method: request.method,
        headers,
        redirect: "manual",
        signal: request.signal,
        ...(body !== undefined && { body }),
      });
    } catch {
      return new Response(JSON.stringify({ title: "ZITADEL is not reachable", status: 502 }), {
        status: 502,
        headers: { "content-type": "application/problem+json" },
      });
    }
    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers: this.#headers.response(response.headers, url),
    });
  };

  #needsSecret(request: Request, rest: string): boolean {
    const project = encodeURIComponent(this.#hosted.projectId);
    const exchange = `/projects/${project}/sessions/exchange`;
    if (request.method !== "POST" || rest.replace(/^\/api\/v1/, "") !== exchange) {
      return false;
    }
    const site = request.headers.get("sec-fetch-site");
    if (site !== null) {
      return site === "same-origin";
    }
    const origin = request.headers.get("origin");
    return origin === null || URL.parse(origin)?.host.toLowerCase() === this.#headers.app.host;
  }

  /**
   * The path at ZITADEL, for the API, the login providers and the OAuth paths
   * of the own project.
   */
  #allowed(url: URL): string | undefined {
    if (!url.pathname.startsWith(`${hostedProxyPath}/`) || /%2f|\/\/|%2e/i.test(url.pathname)) {
      return undefined;
    }
    const rest = url.pathname.slice(hostedProxyPath.length);
    const own = `/oauth/${this.#hosted.projectId}`;
    const prefixes = [
      "/api/v1/",
      "/idp/",
      `${own}/`,
      `/.well-known/oauth-authorization-server${own}`,
    ];
    return prefixes.some((prefix) => rest.startsWith(prefix)) ? rest : undefined;
  }
}

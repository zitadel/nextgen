import { createServer } from "node:http";
import type { AddressInfo } from "node:net";

import { inject } from "vitest";

import { ZitadelAuth } from "../src/auth.ts";
import type { ZitadelLoginStartOptions } from "../src/login/redirect.ts";
import { ZitadelFakeIssuer } from "../src/node/fake-issuer.ts";
import { ZitadelSealer, ZitadelSecret } from "../src/credential/credential.ts";
import { wrap, type ZitadelGuard } from "../src/guard/guard.ts";
import { ZitadelClientId, ZitadelIssuer } from "../src/identifier/identifier.ts";
import { toNodeHandler } from "../src/node/node-handler.ts";
import type { ZitadelAuthConfig } from "../src/config/config.ts";
import type { ZitadelAuthOptions } from "../src/options.ts";
import { ZitadelMemoryStore, ZitadelStoredSession } from "../src/session/sources.ts";

export const server: string = inject("server");
export const api = "https://orders.example.com";
const secret: ZitadelSecret = ZitadelSecret.from("0123456789abcdef0123456789abcdef");
const lifetime = { idleSeconds: 3600, maxSeconds: 7200 };

type Route = (request: Request) => Promise<Response>;

/**
 * A browser: it keeps cookies and follows redirects.
 */
export class Browser {
  readonly #cookies = new Map<string, string>();

  get cookies(): ReadonlyMap<string, string> {
    return this.#cookies;
  }

  async get(url: string, follow = true, init: RequestInit = {}): Promise<Response> {
    let next = url;
    let options = init;
    for (let hop = 0; hop < 10; hop += 1) {
      const headers = new Headers(options.headers);
      if (!headers.has("accept")) {
        headers.set("accept", "text/html");
      }
      if (this.#cookies.size > 0) {
        headers.set("cookie", [...this.#cookies].map((pair) => pair.join("=")).join("; "));
      }
      const response = await fetch(next, { ...options, headers, redirect: "manual" });
      for (const cookie of response.headers.getSetCookie()) {
        const [pair = ""] = cookie.split(";");
        const at = pair.indexOf("=");
        const value = pair.slice(at + 1);
        if (value === "") {
          this.#cookies.delete(pair.slice(0, at));
        } else {
          this.#cookies.set(pair.slice(0, at), value);
        }
      }
      const location = response.headers.get("location");
      if (!follow || location === null || response.status >= 400) {
        return response;
      }
      await response.body?.cancel();
      next = new URL(location, next).href;
      options = {};
    }
    throw new Error("too many redirects");
  }
}

export interface App extends AsyncDisposable {
  readonly auth: ZitadelAuth;
  readonly url: string;
  readonly browser: Browser;
  /**
   * Adds a route under a guard. It answers with the user and their token.
   */
  protect(path: string, guard: ZitadelGuard): void;
}

/**
 * A session source that keeps sessions on the server.
 */
export function stored(): ZitadelStoredSession {
  return new ZitadelStoredSession({
    store: new ZitadelMemoryStore(),
    sealer: new ZitadelSealer([secret]),
    lifetime,
    secure: false,
  });
}

/**
 * Starts an application that logs in at one issuer of the mock server.
 */
export async function application(
  issuer: string,
  options: ZitadelAuthOptions = {},
  config: Partial<ZitadelAuthConfig> = {},
): Promise<App> {
  const routes = new Map<string, Route>();
  let auth: ZitadelAuth | undefined;
  const http = createServer(
    toNodeHandler(async (request) => {
      const { pathname } = new URL(request.url);
      const route = routes.get(pathname);
      if (route !== undefined) {
        return route(request);
      }
      return (auth as ZitadelAuth).routes()(request);
    }),
  );
  await new Promise<void>((done) => http.listen(0, "127.0.0.1", done));
  const url = `http://127.0.0.1:${(http.address() as AddressInfo).port}`;
  auth = new ZitadelAuth(
    {
      issuer: ZitadelIssuer.from(issuer.includes("://") ? issuer : `${server}/${issuer}`),
      clientId: ZitadelClientId.from("test-client"),
      clientSecret: ZitadelSecret.from("test-client-secret"),
      redirectUrl: `${url}/auth/callback`,
      secrets: [secret],
      lifetime,
      ...config,
    },
    options,
  );
  const made = auth;
  return {
    auth: made,
    url,
    browser: new Browser(),
    protect(path, guard) {
      routes.set(
        path,
        wrap(guard, async (_request, { principal, session }) => {
          const token = session?.accessToken().reveal() ?? "";
          return new Response(principal?.id ?? session?.userId, { headers: { "x-token": token } });
        }),
      );
    },
    async [Symbol.asyncDispose]() {
      http.closeAllConnections();
      await new Promise((done) => http.close(done));
    },
  };
}

/**
 * An application at a fake login server, whose answers a test can replace.
 */
export async function faked(
  options: ZitadelAuthOptions = {},
  config: Partial<ZitadelAuthConfig> = {},
): Promise<App & { readonly issuer: Awaited<ReturnType<typeof ZitadelFakeIssuer.listen>> }> {
  const issuer = await ZitadelFakeIssuer.listen();
  const app = await application(
    issuer.issuer,
    { clock: issuer.clock, ...options },
    { clientId: issuer.config().clientId, ...config },
  );
  return {
    ...app,
    issuer,
    async [Symbol.asyncDispose]() {
      await app[Symbol.asyncDispose]();
      await issuer[Symbol.asyncDispose]();
    },
  };
}

/**
 * Logs the browser in and gives its cookie header.
 */
export async function logIn(app: App, path = "/orders"): Promise<string> {
  app.protect(path, app.auth.guards.login());
  await (await app.browser.get(`${app.url}${path}`)).body?.cancel();
  return cookies(app);
}

export function cookies(app: App): string {
  return [...app.browser.cookies].map((pair) => pair.join("=")).join("; ");
}

/**
 * Logs in with own login options, such as the APIs of the login.
 */
export async function logInWith(app: App, options: ZitadelLoginStartOptions): Promise<string> {
  const { location, cookies: set } = await app.auth.login.start(options);
  const [pair = ""] = (set[0] ?? "").split(";");
  const answer = await fetch(location, { redirect: "manual" });
  const back = await fetch(answer.headers.get("location") as string, {
    headers: { cookie: pair },
    redirect: "manual",
  });
  return back.headers
    .getSetCookie()
    .map((one) => one.split(";")[0] ?? "")
    .filter((one) => !one.endsWith("="))
    .join("; ");
}

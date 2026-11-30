import { IncomingMessage, ServerResponse } from "node:http";
import { Socket } from "node:net";

import { describe, expect, it } from "vitest";

import { zitadelProxy } from "@/lib/orca/patchers/rule/zitadel.js";

const SETTINGS = {
  ZITADEL_URL: "https://zitadel.example.com",
  ZITADEL_PROJECT_SECRET: "sk_secret",
  ZITADEL_PROJECT_ID: "proj_app",
};

function aRequest(url: string, headers: Record<string, string> = {}): IncomingMessage {
  const socket = Object.assign(new Socket(), { encrypted: true });
  return Object.assign(new IncomingMessage(socket), {
    url,
    headers: {
      host: "app.example.com",
      "x-forwarded-proto": "https",
      "sec-fetch-site": "same-origin",
      ...headers,
    },
  });
}

function aResponse(): ServerResponse {
  return new ServerResponse(aRequest("/"));
}

function aProxyRequest(method: string, path: string, cookie?: string) {
  const headers = new Map<string, string>(cookie === undefined ? [] : [["cookie", cookie]]);
  return {
    method,
    path,
    getHeader: (name: string) => headers.get(name),
    setHeader: (name: string, value: string) => {
      headers.set(name, value);
    },
    removeHeader: (name: string) => {
      headers.delete(name);
    },
  };
}

function aProxyResponse(setCookie: string[]) {
  return { headers: { "set-cookie": setCookie } as Record<string, string | string[] | undefined> };
}

const entries = zitadelProxy(SETTINGS);

function bypassWith(req: IncomingMessage, res: ServerResponse) {
  return entry.bypass(req, res, entry);
}
const entry = entries["/__nextgen"];

describe("zitadelProxy", () => {
  it("throws when ZITADEL_URL is not set", () => {
    expect(() => zitadelProxy({ ...SETTINGS, ZITADEL_URL: undefined })).toThrowError(
      /ZITADEL_URL is not set/,
    );
  });

  it("throws when ZITADEL_PROJECT_SECRET is not set", () => {
    expect(() => zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_SECRET: undefined })).toThrowError(
      /ZITADEL_PROJECT_SECRET is not set/,
    );
  });

  it("forwards to the origin of ZITADEL_URL", () => {
    expect(entry.target).toBe("https://zitadel.example.com");
  });

  it("refuses another project's OAuth path with a 404", () => {
    const res = aResponse();

    expect(bypassWith(aRequest("/__nextgen/oauth/proj_other/authorize"), res)).toBe(false);
    expect(res.statusCode).toBe(404);
  });

  it("answers the app's own OAuth path", () => {
    expect(
      bypassWith(aRequest("/__nextgen/oauth/proj_app/authorize"), aResponse()),
    ).toBeUndefined();
  });

  it("refuses an OAuth path that escapes its project with dot segments", () => {
    expect(bypassWith(aRequest("/__nextgen/oauth/proj_app/../proj_other/token"), aResponse())).toBe(
      false,
    );
  });

  it("refuses an escaped OAuth segment", () => {
    expect(bypassWith(aRequest("/__nextgen/%6fauth/proj_other/token"), aResponse())).toBe(false);
  });

  it("lets through a path that is not OAuth", () => {
    expect(bypassWith(aRequest("/__nextgen/api/v1/users/me"), aResponse())).toBeUndefined();
  });

  it("strips the proxy prefix from the path", () => {
    expect(entry.rewrite("/__nextgen/api/v1/users/me")).toBe("/api/v1/users/me");
  });

  it("answers 404 for a path that only starts with the proxy prefix", () => {
    expect(bypassWith(aRequest("/__nextgenfoo"), aResponse())).toBe(false);
  });

  it("answers 404 for a metadata path that only starts with its prefix", () => {
    const metadata = entries["/.well-known/oauth-authorization-server/__nextgen"];

    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgenfoo"),
        aResponse(),
        metadata,
      ),
    ).toBe(false);
  });

  it("refuses a ZITADEL_URL that has a path", () => {
    expect(() =>
      zitadelProxy({ ...SETTINGS, ZITADEL_URL: "https://zitadel.example.com/zitadel" }),
    ).toThrowError(/must be an origin without a path/);
  });

  it("rewrites the metadata path to the issuer's metadata on the server", () => {
    const metadata = entries["/.well-known/oauth-authorization-server/__nextgen"];

    expect(
      metadata.rewrite("/.well-known/oauth-authorization-server/__nextgen/oauth/proj_app"),
    ).toBe("/.well-known/oauth-authorization-server/oauth/proj_app");
  });

  it("attaches the project secret to the session exchange only", () => {
    const exchange = aProxyRequest("POST", "/api/v1/sessions/exchange");
    entry.onProxyReq(exchange, aRequest("/"));
    expect(exchange.getHeader("authorization")).toBe("Bearer sk_secret");

    const other = aProxyRequest("GET", "/api/v1/users/me");
    entry.onProxyReq(other, aRequest("/"));
    expect(other.getHeader("authorization")).toBeUndefined();
  });

  it("sends the forwarded prefix and login path on every request", () => {
    const proxyReq = aProxyRequest("GET", "/api/v1/users/me");
    entry.onProxyReq(proxyReq, aRequest("/"));

    expect(proxyReq.getHeader("x-forwarded-prefix")).toBe("/__nextgen");
    expect(proxyReq.getHeader("x-zitadel-login-path")).toBe("/login");
  });

  it("runs the request hook once when it is called twice on the same request", () => {
    const proxyReq = aProxyRequest(
      "GET",
      "/api/v1/users/me",
      "__Host-zitadel_session_proj_app=mine; zitadel_session=console",
    );
    entry.onProxyReq(proxyReq, aRequest("/"));
    entry.onProxyReq(proxyReq, aRequest("/"));

    expect(proxyReq.getHeader("cookie")).toBe("__Host-zitadel_session=mine");
  });

  it("keeps only the app's own session cookie on the request", () => {
    const proxyReq = aProxyRequest(
      "GET",
      "/api/v1/users/me",
      "__Host-zitadel_session_proj_app=mine; zitadel_session_proj_other=theirs; theme=dark",
    );
    entry.onProxyReq(proxyReq, aRequest("/"));

    expect(proxyReq.getHeader("cookie")).toBe("theme=dark; __Host-zitadel_session=mine");
  });

  it("names a local plain-http session cookie without the __Host- prefix", () => {
    const proxyRes = aProxyResponse(["zitadel_session=abc; Path=/; HttpOnly"]);
    entry.onProxyRes(
      proxyRes,
      aRequest("/", { "x-forwarded-proto": "http", host: "localhost:3000" }),
    );

    expect(proxyRes.headers["set-cookie"]).toEqual([
      "zitadel_session_proj_app=abc; Path=/; HttpOnly; SameSite=Lax",
    ]);
  });

  it("does not treat a host that merely starts with localhost as local", () => {
    const proxyRes = aProxyResponse(["zitadel_session=abc; Path=/"]);
    entry.onProxyRes(
      proxyRes,
      aRequest("/", { "x-forwarded-proto": "http", host: "localhost.example.test" }),
    );

    expect(proxyRes.headers["set-cookie"]).toEqual([
      "__Host-zitadel_session_proj_app=abc; Path=/; HttpOnly; SameSite=Lax; Secure",
    ]);
  });
  it("refuses another project's OAuth path behind a repeated slash", () => {
    expect(bypassWith(aRequest("/__nextgen//oauth/proj_other/authorize"), aResponse())).toBe(false);
  });

  it("uses the setup address when ZITADEL_URL is empty", () => {
    const fallback = zitadelProxy({ ...SETTINGS, ZITADEL_URL: "" }, "https://fallback.example.com");

    expect(fallback["/__nextgen"].target).toBe("https://fallback.example.com");
  });

  it("names the variable when ZITADEL_URL is not an http(s) URL", () => {
    expect(() =>
      zitadelProxy({ ...SETTINGS, ZITADEL_URL: "ftp://zitadel.example.com" }),
    ).toThrowError(/ZITADEL_URL is not an http\(s\) URL/);
  });

  it("refuses another project's OAuth path reached through dot segments after the prefix", () => {
    expect(bypassWith(aRequest("/__nextgen/api/../oauth/proj_other/authorize"), aResponse())).toBe(
      false,
    );
  });

  it("refuses the bare metadata path, which would otherwise reach the platform's metadata", () => {
    const metadata = entries["/.well-known/oauth-authorization-server/__nextgen"];

    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgen"),
        aResponse(),
        metadata,
      ),
    ).toBe(false);
  });

  it("answers the app's own metadata path", () => {
    const metadata = entries["/.well-known/oauth-authorization-server/__nextgen"];

    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgen/oauth/proj_app"),
        aResponse(),
        metadata,
      ),
    ).toBeUndefined();
  });

  it("does not attach the secret to a cross-site exchange", () => {
    const exchange = aProxyRequest("POST", "/api/v1/sessions/exchange");
    entry.onProxyReq(exchange, aRequest("/", { "sec-fetch-site": "cross-site" }));

    expect(exchange.getHeader("authorization")).toBeUndefined();
  });

  it("refuses an OAuth path hidden behind an encoded question mark", () => {
    expect(
      bypassWith(
        aRequest("/__nextgen/oauth/proj_app%3F/..%2F..%2Foauth%2Fproj_other%2Fauthorize"),
        aResponse(),
      ),
    ).toBe(false);
  });

  it("does not throw on a protocol-relative exchange path", () => {
    const exchange = aProxyRequest("POST", "//[bad");

    expect(() => entry.onProxyReq(exchange, aRequest("/"))).not.toThrow();
  });
});

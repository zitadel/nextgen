import { EventEmitter } from "node:events";
import { IncomingMessage, ServerResponse } from "node:http";
import { Socket } from "node:net";

import { describe, expect, it } from "vitest";

import { zitadelProxy } from "@/lib/orca/patchers/rule/zitadel.js";

const SETTINGS = {
  ZITADEL_URL: "https://zitadel.example.com",
  ZITADEL_PROJECT_SECRET: "sk_secret",
  ZITADEL_PROJECT_ID: "proj_app",
};

function aRequest(
  url: string,
  headers: Record<string, string> = {},
  method = "GET",
): IncomingMessage {
  const socket = Object.assign(new Socket(), { encrypted: true });
  return Object.assign(new IncomingMessage(socket), {
    url,
    method,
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

function aProxyResponse(setCookie: string[]): {
  headers: Record<string, string | string[] | undefined>;
} {
  const headers: Record<string, string | string[] | undefined> = { "set-cookie": setCookie };
  return { headers };
}

const entries = zitadelProxy(SETTINGS);
const entry = entries["/__nextgen"];
const metadata = entries["/.well-known/oauth-authorization-server/__nextgen"];

function bypassWith(req: IncomingMessage, res: ServerResponse) {
  return entry.bypass(req, res, entry);
}

function responseHookOf(proxyEntry: (typeof entries)["/__nextgen"]) {
  const proxy = new EventEmitter();
  proxyEntry.configure(proxy);
  return (proxyRes: ReturnType<typeof aProxyResponse>, req: IncomingMessage) => {
    proxy.emit("proxyRes", proxyRes, req);
  };
}
const respond = responseHookOf(entry);

describe("zitadelProxy", () => {
  it("loads its entries without a secret or a URL, so vite build can read the config", () => {
    expect(Object.keys(zitadelProxy({}))).toEqual([
      "/__nextgen",
      "/.well-known/oauth-authorization-server/__nextgen",
    ]);
  });

  it("answers 500 for a request when ZITADEL_URL is not set", () => {
    const broken = zitadelProxy({ ...SETTINGS, ZITADEL_URL: undefined })["/__nextgen"];
    const res = aResponse();

    expect(broken.bypass(aRequest("/__nextgen/api/v1/users/me"), res, broken)).toBe(false);
    expect(res.statusCode).toBe(500);
  });

  it("answers 500 for the sign-in exchange when ZITADEL_PROJECT_SECRET is not set", () => {
    const broken = zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_SECRET: undefined })["/__nextgen"];
    const res = aResponse();

    expect(
      broken.bypass(aRequest("/__nextgen/api/v1/sessions/exchange", {}, "POST"), res, broken),
    ).toBe(false);
    expect(res.statusCode).toBe(500);
  });

  it("lets other requests through when ZITADEL_PROJECT_SECRET is not set", () => {
    const broken = zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_SECRET: undefined })["/__nextgen"];

    expect(
      broken.bypass(aRequest("/__nextgen/api/v1/users/me"), aResponse(), broken),
    ).toBeUndefined();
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
    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgenfoo"),
        aResponse(),
        metadata,
      ),
    ).toBe(false);
  });

  it("answers 500 for a ZITADEL_URL that has a path, rather than forwarding to its origin", () => {
    const pathed = zitadelProxy({
      ...SETTINGS,
      ZITADEL_URL: "https://zitadel.example.com/zitadel",
    })["/__nextgen"];
    const res = aResponse();

    expect(pathed.bypass(aRequest("/__nextgen/api/v1/users/me"), res, pathed)).toBe(false);
    expect(res.statusCode).toBe(500);
  });

  it("answers 500 for a ZITADEL_URL with a query", () => {
    const queried = zitadelProxy({ ...SETTINGS, ZITADEL_URL: "https://zitadel.example.com/?x=1" })[
      "/__nextgen"
    ];
    const res = aResponse();

    expect(queried.bypass(aRequest("/__nextgen/api/v1/users/me"), res, queried)).toBe(false);
    expect(res.statusCode).toBe(500);
  });

  it("answers 500 for a ZITADEL_URL that is not an http(s) URL", () => {
    const ftp = zitadelProxy({ ...SETTINGS, ZITADEL_URL: "ftp://zitadel.example.com" })[
      "/__nextgen"
    ];
    const res = aResponse();

    expect(ftp.bypass(aRequest("/__nextgen/api/v1/users/me"), res, ftp)).toBe(false);
    expect(res.statusCode).toBe(500);
  });

  it("rewrites the metadata path to the issuer's metadata on the server", () => {
    expect(
      metadata.rewrite("/.well-known/oauth-authorization-server/__nextgen/oauth/proj_app"),
    ).toBe("/.well-known/oauth-authorization-server/oauth/proj_app");
  });

  it("attaches the project secret to the session exchange only", () => {
    const exchange = aRequest("/__nextgen/api/v1/sessions/exchange", {}, "POST");
    bypassWith(exchange, aResponse());
    expect(exchange.headers.authorization).toBe("Bearer sk_secret");

    const other = aRequest("/__nextgen/api/v1/users/me");
    bypassWith(other, aResponse());
    expect(other.headers.authorization).toBeUndefined();
  });

  it("sends the forwarded prefix and login path on every request", () => {
    const req = aRequest("/__nextgen/api/v1/users/me");
    bypassWith(req, aResponse());

    expect(req.headers["x-forwarded-prefix"]).toBe("/__nextgen");
    expect(req.headers["x-zitadel-login-path"]).toBe("/login");
  });

  it("runs the request forwarding once when bypass is called twice on the same request", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__Host-zitadel_session_proj_app=mine; zitadel_session=console",
    });
    bypassWith(req, aResponse());
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBe("__Host-zitadel_session=mine");
  });

  it("keeps only the app's own session cookie on the request", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__Host-zitadel_session_proj_app=mine; zitadel_session_proj_other=theirs; theme=dark",
    });
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBe("theme=dark; __Host-zitadel_session=mine");
  });

  it("forwards only the app's session cookie when the request carries Expect: 100-continue", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__Host-zitadel_session_proj_app=mine; zitadel_session_proj_other=theirs",
      expect: "100-continue",
    });
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBe("__Host-zitadel_session=mine");
  });

  it("passes the cookies through when no project is configured", () => {
    const unscoped = zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_ID: undefined })["/__nextgen"];
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__Host-zitadel_session_proj_app=mine; theme=dark",
    });

    unscoped.bypass(req, aResponse(), unscoped);

    expect(req.headers.cookie).toBe("__Host-zitadel_session_proj_app=mine; theme=dark");
  });

  it("names a local plain-http session cookie without the __Host- prefix", () => {
    const proxyRes = aProxyResponse(["zitadel_session=abc; Path=/; HttpOnly"]);
    respond(proxyRes, aRequest("/", { "x-forwarded-proto": "http", host: "localhost:3000" }));

    expect(proxyRes.headers["set-cookie"]).toEqual([
      "zitadel_session_proj_app=abc; Path=/; HttpOnly; SameSite=Lax",
    ]);
  });

  it("does not treat a host that merely starts with localhost as local", () => {
    const proxyRes = aProxyResponse(["zitadel_session=abc; Path=/"]);
    respond(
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

  it("refuses another project's OAuth path reached through dot segments after the prefix", () => {
    expect(bypassWith(aRequest("/__nextgen/api/../oauth/proj_other/authorize"), aResponse())).toBe(
      false,
    );
  });

  it("refuses the bare metadata path, which would otherwise reach the platform's metadata", () => {
    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgen"),
        aResponse(),
        metadata,
      ),
    ).toBe(false);
  });

  it("answers the app's own metadata path", () => {
    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgen/oauth/proj_app"),
        aResponse(),
        metadata,
      ),
    ).toBeUndefined();
  });

  it("does not attach the secret to a cross-site exchange", () => {
    const exchange = aRequest(
      "/__nextgen/api/v1/sessions/exchange",
      { "sec-fetch-site": "cross-site" },
      "POST",
    );
    bypassWith(exchange, aResponse());

    expect(exchange.headers.authorization).toBeUndefined();
  });

  it("refuses an OAuth path hidden behind an encoded question mark", () => {
    expect(
      bypassWith(
        aRequest("/__nextgen/oauth/proj_app%3F/..%2F..%2Foauth%2Fproj_other%2Fauthorize"),
        aResponse(),
      ),
    ).toBe(false);
  });

  it("does not throw on a protocol-relative exchange path, and attaches no secret to it", () => {
    const exchange = aRequest("/__nextgen//[bad", {}, "POST");

    expect(() => bypassWith(exchange, aResponse())).not.toThrow();
    expect(exchange.headers.authorization).toBeUndefined();
  });

  it("attaches the secret to an exchange that has neither Origin nor Sec-Fetch-Site", () => {
    const exchange = aRequest("/__nextgen/api/v1/sessions/exchange", {}, "POST");
    delete exchange.headers["sec-fetch-site"];

    bypassWith(exchange, aResponse());

    expect(exchange.headers.authorization).toBe("Bearer sk_secret");
  });

  it("attaches the secret when the Origin matches the forwarded host", () => {
    const exchange = aRequest(
      "/__nextgen/api/v1/sessions/exchange",
      { origin: "https://public.example.com", "x-forwarded-host": "public.example.com" },
      "POST",
    );
    delete exchange.headers["sec-fetch-site"];

    bypassWith(exchange, aResponse());

    expect(exchange.headers.authorization).toBe("Bearer sk_secret");
  });

  it("does not attach the secret when the Origin is another host", () => {
    const exchange = aRequest(
      "/__nextgen/api/v1/sessions/exchange",
      { origin: "https://evil.example" },
      "POST",
    );
    delete exchange.headers["sec-fetch-site"];

    bypassWith(exchange, aResponse());

    expect(exchange.headers.authorization).toBeUndefined();
  });

  it("reads the session cookie under the name the SDK gives a project id with a dot", () => {
    const dotted = zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_ID: "a.b" })["/__nextgen"];
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__Host-zitadel_session_a%2Eb=mine",
    });

    dotted.bypass(req, aResponse(), dotted);

    expect(req.headers.cookie).toBe("__Host-zitadel_session=mine");
  });

  it("renames a session Set-Cookie that has no value to an empty one", () => {
    const proxyRes = aProxyResponse(["zitadel_session"]);

    respond(proxyRes, aRequest("/"));

    expect(proxyRes.headers["set-cookie"]).toEqual([
      "__Host-zitadel_session_proj_app=; Path=/; HttpOnly; SameSite=Lax; Secure",
    ]);
  });
});

import { readFileSync } from "node:fs";
import { EventEmitter } from "node:events";
import { IncomingMessage, ServerResponse } from "node:http";
import { Socket } from "node:net";

import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { useRemoteServer } from "@tests/helpers/remote-server";
import { aViteApp } from "@tests/helpers/vite";
import { zitadelProxy } from "@/lib/orca/patchers/rule/zitadel.js";

/** The shared proxy as the CLI copies it into a project, read from its source. */
const PROXY_SOURCE = readFileSync(
  new URL("../../../../../../src/lib/orca/patchers/rule/zitadel.js", import.meta.url),
  "utf8",
);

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

describe("the OAuth refusals", () => {
  it.each([
    ["an encoded hash", "/__nextgen/api/v1/users/a%23b"],
    ["an encoded question mark", "/__nextgen/api/v1/users/a%3Fb"],
    ["a percent sign that is not an escape", "/__nextgen/api/v1/x/100%"],
  ])("forwards a path that is not OAuth, with %s", (_label, path) => {
    expect(bypassWith(aRequest(path), aResponse())).toBeUndefined();
  });

  it("still refuses an OAuth path with an encoded hash", () => {
    expect(bypassWith(aRequest("/__nextgen/oauth/proj_app%23/authorize"), aResponse())).toBe(false);
  });
});

describe("zitadelProxy through Vite", () => {
  const remote = useRemoteServer();

  it("forwards the exchange to a remote server with the secret, the prefix and its own name", async () => {
    const app = await aViteApp(
      `import { defineConfig } from "vite";\nimport { zitadelProxy } from "./zitadel.js";\n` +
        `export default defineConfig({ server: { proxy: zitadelProxy(${JSON.stringify({
          ZITADEL_PROJECT_ID: "proj_app",
          ZITADEL_PROJECT_SECRET: "sk_secret",
        })}, ${JSON.stringify(remote.url)}) } });\n`,
      {},
      { "zitadel.js": PROXY_SOURCE, "package.json": '{ "type": "module" }\n' },
    );

    await fetch(`${app.origin}/__nextgen/api/v1/sessions/exchange`, { method: "POST" });

    const [request] = remote.requests;
    expect(request).toMatchObject({ method: "POST", path: "/api/v1/sessions/exchange" });
    expect(request?.headers).toMatchObject({
      authorization: "Bearer sk_secret",
      "x-forwarded-prefix": "/__nextgen",
    });
    expect(request?.headers.host).toMatch(/^zitadel\.test(:\d+)?$/);
  });
});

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

  it("names the missing variable in the body of the 500 the exchange answers", async ({
    serve,
  }) => {
    const broken = zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_SECRET: undefined })["/__nextgen"];
    const url = await serve((req, res) => {
      if (broken.bypass(req, res, broken) !== false) {
        res.end("forwarded");
      }
    });

    const response = await fetch(`${url}/__nextgen/api/v1/sessions/exchange`, { method: "POST" });

    expect(response.status).toBe(500);
    expect(await response.text()).toContain("ZITADEL_PROJECT_SECRET is not set");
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

  it("refuses an OAuth path that dot segments keep inside the app's project", () => {
    expect(
      bypassWith(aRequest("/__nextgen/oauth/proj_app/%2e%2e/proj_app/token"), aResponse()),
    ).toBe(false);
  });

  it.each([
    ["a raw backslash", "/__nextgen/oauth/proj_other/..\\proj_app/token"],
    ["an encoded backslash", "/__nextgen/oauth/proj_other/..%5cproj_app/token"],
    ["an encoded tab inside a dot segment", "/__nextgen/oauth/proj_other/.%09./proj_app/token"],
    [
      "an encoded line feed inside a dot segment",
      "/__nextgen/oauth/proj_other/.%0a./proj_app/token",
    ],
    [
      "an encoded carriage return inside a dot segment",
      "/__nextgen/oauth/proj_other/.%0d./proj_app/token",
    ],
  ])(
    "refuses an OAuth path with %s that a normalising parser would fold into the app's project",
    (_label, path) => {
      expect(bypassWith(aRequest(path), aResponse())).toBe(false);
    },
  );

  it("refuses the metadata path with a backslash that folds into the app's project", () => {
    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgen/oauth/proj_other/..\\proj_app"),
        aResponse(),
        metadata,
      ),
    ).toBe(false);
  });

  it("refuses an encoded dot segment that a second decode would turn into a parent segment", () => {
    expect(
      bypassWith(aRequest("/__nextgen/oauth/proj_other/%252e%252e/proj_app/token"), aResponse()),
    ).toBe(false);
  });

  it("refuses the metadata path whose encoded dot segment would reach another project", () => {
    expect(
      metadata.bypass(
        aRequest(
          "/.well-known/oauth-authorization-server/__nextgen/oauth/proj_other/%252e%252e/proj_app",
        ),
        aResponse(),
        metadata,
      ),
    ).toBe(false);
  });

  it("strips a cookie whose __Host- prefix is in another letter case", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__host-zitadel_session_proj_other=theirs; theme=dark",
    });
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBe("theme=dark");
  });

  it("refuses an encoded question mark that ends the project segment with no dot segments", () => {
    expect(bypassWith(aRequest("/__nextgen/oauth/proj_app%3F/proj_other/token"), aResponse())).toBe(
      false,
    );
  });

  it("refuses an encoded hash that ends the project segment with no dot segments", () => {
    expect(bypassWith(aRequest("/__nextgen/oauth/proj_app%23/proj_other/token"), aResponse())).toBe(
      false,
    );
  });

  it("attaches no secret when X-Forwarded-Host is present but empty and the Origin equals Host", () => {
    const exchange = aRequest(
      "/__nextgen/api/v1/sessions/exchange",
      { origin: "https://app.example.com", "x-forwarded-host": "" },
      "POST",
    );
    delete exchange.headers["sec-fetch-site"];

    bypassWith(exchange, aResponse());

    expect(exchange.headers.authorization).toBeUndefined();
  });

  it("does not take a __Host- cookie on plain-http localhost as the app's own", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      "x-forwarded-proto": "http",
      host: "localhost:3000",
      cookie: "__Host-zitadel_session_proj_app=mine",
    });
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBeUndefined();
  });

  it("refuses an escaped OAuth segment", () => {
    expect(bypassWith(aRequest("/__nextgen/%6fauth/proj_other/token"), aResponse())).toBe(false);
  });

  it("refuses another project's issuer reached through the .well-known prefix", () => {
    expect(
      bypassWith(
        aRequest("/__nextgen/.well-known/oauth-authorization-server/oauth/proj_other"),
        aResponse(),
      ),
    ).toBe(false);
  });

  it("refuses an OAuth path when no project is configured", () => {
    const unscoped = zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_ID: undefined })["/__nextgen"];

    expect(unscoped.bypass(aRequest("/__nextgen/oauth"), aResponse(), unscoped)).toBe(false);
    expect(unscoped.bypass(aRequest("/__nextgen/oauth/"), aResponse(), unscoped)).toBe(false);
  });

  it("refuses the metadata path for the app's project with a further segment", () => {
    expect(
      metadata.bypass(
        aRequest("/.well-known/oauth-authorization-server/__nextgen/oauth/proj_app/extra"),
        aResponse(),
        metadata,
      ),
    ).toBe(false);
  });

  it.each([
    ["an encoded hash", "/__nextgen/oauth/proj_app%23/../proj_other/token"],
    ["an encoded question mark", "/__nextgen/oauth/proj_app%3F/..%2F..%2Foauth%2Fproj_other"],
    ["a lower-case encoded question mark", "/__nextgen/oauth/proj_app%3f/../proj_other/token"],
  ])("refuses an OAuth path that hides a separator behind %s", (_label, path) => {
    expect(bypassWith(aRequest(path), aResponse())).toBe(false);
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

  it("sets the forwarded host to the request host when the client sent none", () => {
    const req = aRequest("/__nextgen/api/v1/users/me");
    bypassWith(req, aResponse());

    expect(req.headers["x-forwarded-host"]).toBe("app.example.com");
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

  it("strips the cookies an earlier release named __nextgen_session from the request", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__nextgen_session=old; __nextgen_session_proj_app=old; theme=dark",
    });
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBe("theme=dark");
  });

  it("keeps a cookie whose name only starts like a session cookie", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      cookie: "__Host-zitadel_sessionX=1; theme=dark",
    });
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBe("__Host-zitadel_sessionX=1; theme=dark");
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

  it("treats a loopback address other than localhost as local, with the first forwarded proto", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      "x-forwarded-proto": "HTTP, https",
      host: "127.0.0.2:5173",
      cookie: "zitadel_session_proj_app=mine",
    });
    bypassWith(req, aResponse());

    expect(req.headers.cookie).toBe("__Host-zitadel_session=mine");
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

  it("drops a Set-Cookie of another project's session and keeps the server's and other cookies", () => {
    const proxyRes = aProxyResponse([
      "zitadel_session_proj_other=theirs; Path=/",
      "zitadel_session=abc; Path=/",
      "theme=dark; Path=/",
    ]);
    respond(proxyRes, aRequest("/", { host: "app.example.com" }));

    expect(proxyRes.headers["set-cookie"]).toEqual([
      "theme=dark; Path=/",
      "__Host-zitadel_session_proj_app=abc; Path=/; HttpOnly; SameSite=Lax; Secure",
    ]);
  });

  it("drops a Set-Cookie under the earlier __nextgen_session name", () => {
    const proxyRes = aProxyResponse(["__nextgen_session=old; Path=/", "theme=dark; Path=/"]);
    respond(proxyRes, aRequest("/"));

    expect(proxyRes.headers["set-cookie"]).toEqual(["theme=dark; Path=/"]);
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

  it("answers a refusal with no-store so no cache keeps it", () => {
    const res = aResponse();
    bypassWith(aRequest("/__nextgen/oauth/proj_other/authorize"), res);

    expect(res.getHeader("cache-control")).toBe("no-store");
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

  it("does not throw on a protocol-relative exchange path, and attaches no secret to it", () => {
    const exchange = aRequest("/__nextgen//[bad", {}, "POST");

    bypassWith(exchange, aResponse());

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

  it("attaches the secret when the Origin matches the request host, as the client sees it", () => {
    const exchange = aRequest(
      "/__nextgen/api/v1/sessions/exchange",
      { origin: "https://app.example.com" },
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

  it("names the session cookie the same way on the request and the response behind Vite's appended protocol", () => {
    const req = aRequest("/__nextgen/api/v1/users/me", {
      "x-forwarded-proto": "http,http",
      host: "localhost:3000",
      cookie: "zitadel_session_proj_app=mine",
    });
    bypassWith(req, aResponse());
    const proxyRes = aProxyResponse(["zitadel_session=abc; Path=/"]);
    respond(proxyRes, req);

    expect(req.headers.cookie).toBe("__Host-zitadel_session=mine");
    expect(proxyRes.headers["set-cookie"]).toEqual([
      "zitadel_session_proj_app=abc; Path=/; HttpOnly; SameSite=Lax",
    ]);
  });

  it("attaches the secret to an exchange that carries only :authority, as HTTP/2 does", () => {
    const exchange = aRequest(
      "/__nextgen/api/v1/sessions/exchange",
      { ":authority": "public.example.com", origin: "https://public.example.com" },
      "POST",
    );
    delete exchange.headers["sec-fetch-site"];
    delete exchange.headers.host;

    bypassWith(exchange, aResponse());

    expect(exchange.headers.authorization).toBe("Bearer sk_secret");
  });

  it("forwards an exchange that brings its own Authorization when no secret is set", () => {
    const unsecured = zitadelProxy({ ...SETTINGS, ZITADEL_PROJECT_SECRET: undefined })[
      "/__nextgen"
    ];
    const exchange = aRequest(
      "/__nextgen/api/v1/sessions/exchange",
      { authorization: "Bearer browser" },
      "POST",
    );
    const res = aResponse();

    expect(unsecured.bypass(exchange, res, unsecured)).toBeUndefined();
    expect(exchange.headers.authorization).toBe("Bearer browser");
  });

  it("renames a session Set-Cookie that has no value to an empty one", () => {
    const proxyRes = aProxyResponse(["zitadel_session"]);

    respond(proxyRes, aRequest("/"));

    expect(proxyRes.headers["set-cookie"]).toEqual([
      "__Host-zitadel_session_proj_app=; Path=/; HttpOnly; SameSite=Lax; Secure",
    ]);
  });
});

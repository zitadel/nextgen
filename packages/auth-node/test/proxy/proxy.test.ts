import { ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelProjectId } from "../../src/identifier/identifiers.ts";
import { ZitadelHostedProxy, ZitadelProxyHeaders } from "../../src/proxy/proxy.ts";
import { ZitadelHostedSession } from "../../src/session/hosted.ts";

const projectSecret = ZitadelSecret.from("p".repeat(32));

function proxy(answer: () => Response | Promise<Response> = () => new Response("ok")) {
  const seen: Request[] = [];
  const hosted = new ZitadelHostedSession({
    projectId: ZitadelProjectId.from("proj-1"),
    projectSecret,
    fetch: async (input, init) => {
      seen.push(new Request(input, init));
      return answer();
    },
  }).forServer("https://zitadel.example.com", false);
  const made = new ZitadelHostedProxy({
    hosted,
    server: "https://zitadel.example.com",
    app: "https://app.example.com/auth/callback",
  });
  const call = (path: string, init?: RequestInit) =>
    made.fetch(new Request(`https://app.example.com${path}`, init));
  return { call, seen };
}

const exchange = "/__nextgen/api/v1/projects/proj-1/sessions/exchange";

describe("ZitadelHostedProxy", () => {
  it("adds the project secret to the exchange of the own origin only", async () => {
    const { call, seen } = proxy();
    await call(exchange, { method: "POST", body: "{}", headers: { authorization: "Bearer x" } });
    await call(exchange, {
      method: "POST",
      body: "{}",
      headers: { "sec-fetch-site": "cross-site" },
    });
    await call("/__nextgen/api/v1/projects/proj-1", { headers: { authorization: "Bearer x" } });
    expect(seen.map((one) => one.headers.get("authorization"))).toEqual([
      `Bearer ${"p".repeat(32)}`,
      null,
      null,
    ]);
    expect(seen[0]?.url).toBe(
      "https://zitadel.example.com/api/v1/projects/proj-1/sessions/exchange",
    );
  });

  it.each([
    "/other",
    "/__nextgen/admin/v1/users",
    "/__nextgen/oauth/another/token",
    "/__nextgen/api%2fv1/x",
  ])("answers %s with 404 and calls nothing", async (path) => {
    const { call, seen } = proxy();
    expect((await call(path)).status).toBe(404);
    expect(seen).toHaveLength(0);
  });

  it("answers 502 when ZITADEL cannot be reached, and 413 for a large body", async () => {
    const { call } = proxy(() => Promise.reject(new Error("down")));
    expect((await call("/__nextgen/api/v1/x")).status).toBe(502);
    const body = "x".repeat((1 << 20) + 1);
    expect((await call("/__nextgen/api/v1/x", { method: "POST", body })).status).toBe(413);
  });
});

describe("ZitadelProxyHeaders", () => {
  const headers = new ZitadelProxyHeaders({
    appCookie: "__Host-zitadel_session_proj-1",
    app: new URL("https://app.example.com"),
  });

  it("passes no cookie or header that must not reach ZITADEL", () => {
    const out = headers.request(
      new Headers({
        cookie: "__Host-zitadel_session_proj-1=a; zitadel_session_other=b; zitadel-attempt=c; k=v",
        "x-zitadel-user": "admin",
        "x-zitadel-csrf": "c",
        "x-forwarded-for": "1.2.3.4",
      }),
    );
    expect(out.get("cookie")).toBe("__Host-zitadel_session=a; k=v");
    expect(out.get("x-zitadel-user")).toBeNull();
    expect(out.get("x-zitadel-csrf")).toBe("c");
    expect(out.get("x-forwarded-for")).toBeNull();
    expect(out.get("x-forwarded-host")).toBe("app.example.com");
  });

  it("renames the session cookie of the server and moves redirects", () => {
    const incoming = new Headers({ location: "https://evil.example/ui/login?a=1" });
    incoming.append("set-cookie", "__Host-zitadel_session=t; Domain=x; Max-Age=60; Path=/p");
    incoming.append("set-cookie", "zitadel_session_other=u");
    const out = headers.response(incoming, new URL("https://app.example.com/__nextgen/api/v1/x"));
    expect(out.getSetCookie()).toEqual([
      "__Host-zitadel_session_proj-1=t; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure",
    ]);
    expect(out.get("location")).toBe("/ui/login?a=1");
  });

  it("drops a redirect with another scheme", () => {
    const out = headers.response(
      new Headers({ location: "javascript:alert(1)" }),
      new URL("https://app.example.com/"),
    );
    expect(out.get("location")).toBeNull();
  });
});

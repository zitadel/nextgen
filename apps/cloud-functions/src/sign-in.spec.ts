import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { SIGN_IN_CALLS, SIGN_IN_PREFIX } from "./contract";
import { botCheck, forwardSignIn, isApiPath, isSignInCall } from "./sign-in";

const human = async () => ({ isBot: false, isVerifiedBot: false });
const bot = async () => ({ isBot: true, isVerifiedBot: false });

// Unset unless a test sets it, whatever the shell running the tests exports.
beforeEach(() => vi.stubEnv("CLOUD_ZITADEL_URL", ""));

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

// The calls that sign a person in or up, which the server answers for the
// platform and for each project (root ADR 101).
const operations = ["/platform", "/projects/proj_1"].flatMap((owner) => [
  `${owner}/sign_ins`,
  `${owner}/sign_ins/att_1/verify`,
  `${owner}/sign_ups`,
]);

const post = (path: string) =>
  new Request(`https://cloud.example${path}`, { method: "POST", body: "{}" });

describe("the sign-in widget's calls", () => {
  // BotID's client marks only these; a call the check reads that the client
  // never marks is refused for every person.
  it("has BotID's client mark each call the check reads", () => {
    expect(SIGN_IN_CALLS).toEqual([
      { method: "POST", path: "/cloud/zitadel/api/v1/platform/sign_ins" },
      { method: "POST", path: "/cloud/zitadel/api/v1/platform/sign_ins/*/verify" },
      { method: "POST", path: "/cloud/zitadel/api/v1/platform/sign_ups" },
      { method: "POST", path: "/cloud/zitadel/api/v1/projects/*/sign_ins" },
      { method: "POST", path: "/cloud/zitadel/api/v1/projects/*/sign_ins/*/verify" },
      { method: "POST", path: "/cloud/zitadel/api/v1/projects/*/sign_ups" },
    ]);
    for (const { method, path } of SIGN_IN_CALLS) {
      const sent = path.slice(SIGN_IN_PREFIX.length).replaceAll("*", "id_1");
      expect(isSignInCall(method, sent), path).toBe(true);
    }
  });

  describe.each(operations)("%s", (operation) => {
    it.each(["", "/api/v1"])("is checked at '%s', as a POST and nothing more", (prefix) => {
      expect(isSignInCall("POST", `${prefix}${operation}`)).toBe(true);
      expect(isSignInCall("GET", `${prefix}${operation}`)).toBe(false);
      expect(isSignInCall("POST", `${prefix}${operation}/again`)).toBe(false);
      expect(isSignInCall("POST", `${prefix}${operation}x`)).toBe(false);
    });

    // The server answers none of these, so none signs anybody in there.
    it.each([
      `/api/v1/api/v1${operation}`,
      `/api/v2${operation}`,
      `/api/v1${operation.slice(1)}`,
      `/api/v1/x${operation}`,
    ])("is not %s", (path) => {
      expect(isSignInCall("POST", path)).toBe(false);
    });

    it("is refused from a bot in the server's error envelope, without forwarding it", async () => {
      const upstream = vi.fn();
      vi.stubGlobal("fetch", upstream);
      const answer = await forwardSignIn(post(`/cloud/zitadel/api/v1${operation}`), bot);
      expect(answer.status).toBe(403);
      expect(await answer.json()).toMatchObject({ code: "auth.bot_suspected" });
      expect(upstream).not.toHaveBeenCalled();
    });

    it("asks for the verdict, and forwards a person's to the path it came on", async () => {
      const verdict = vi.fn(human);
      const upstream = vi.fn(async () => new Response("{}"));
      vi.stubGlobal("fetch", upstream);
      await forwardSignIn(post(`/cloud/zitadel/api/v1${operation}`), verdict);
      expect(verdict).toHaveBeenCalledOnce();
      const [url] = upstream.mock.calls[0] as unknown as [URL];
      expect(url.pathname).toBe(`/api/v1${operation}`);
    });

    it.each([
      `/cloud/zitadel/api/v1${operation.replace("/sign_", "/%73ign_")}`,
      `/cloud/zitadel/api/v1${operation}/`,
      `/cloud/zitadel/api/v1/${operation}`,
    ])("is refused as %s, a spelling the server could route unchecked", async (path) => {
      const verdict = vi.fn(human);
      const upstream = vi.fn();
      vi.stubGlobal("fetch", upstream);
      const answer = await forwardSignIn(post(path), verdict);
      expect(answer.status).toBe(404);
      expect(await answer.json()).toMatchObject({ code: "req.not_found" });
      expect(verdict).not.toHaveBeenCalled();
      expect(upstream).not.toHaveBeenCalled();
    });
  });

  // `/platform%2Fsign_ins` is one escaped segment the server could decode
  // into the platform's sign-ins: refused like any other escape.
  it("refuses an escaped slash that spells the platform's sign-ins", async () => {
    const verdict = vi.fn(human);
    const upstream = vi.fn();
    vi.stubGlobal("fetch", upstream);
    const answer = await forwardSignIn(post("/cloud/zitadel/api/v1/platform%2Fsign_ins"), verdict);
    expect(answer.status).toBe(404);
    expect(verdict).not.toHaveBeenCalled();
    expect(upstream).not.toHaveBeenCalled();
  });

  it.each([
    "/platform/sessions/exchange",
    "/platform/sign_ins/att_1",
    "/platform/sign_ins/att_1/other/verify",
    "/projects/sign_ins",
    "/projects/proj_1/x/sign_ins",
    "/sign_ins",
  ])("forwards a POST to %s without asking for a verdict", async (path) => {
    const verdict = vi.fn(bot);
    const upstream = vi.fn(async () => new Response("{}"));
    vi.stubGlobal("fetch", upstream);
    const answer = await forwardSignIn(post(`/cloud/zitadel/api/v1${path}`), verdict);
    expect(answer.status).toBe(200);
    expect(verdict).not.toHaveBeenCalled();
    const [url] = upstream.mock.calls[0] as unknown as [URL];
    expect(url.href).toBe(`https://cloud.example/api/v1${path}`);
  });

  it("forwards to the server's own path with the cookie, and hands back what it set", async () => {
    const upstream = vi.fn(
      async () =>
        new Response("{}", {
          status: 200,
          headers: { "set-cookie": "__Host-zitadel_session=new; Path=/; Secure" },
        }),
    );
    vi.stubGlobal("fetch", upstream);
    const answer = await forwardSignIn(
      new Request("https://cloud.example/cloud/zitadel/api/v1/platform/sign_ins/att_1/verify?x=1", {
        method: "POST",
        headers: { cookie: "__Host-zitadel_session=old", origin: "https://cloud.example" },
        body: "{}",
      }),
      human,
    );
    const [url, init] = upstream.mock.calls[0] as unknown as [URL, RequestInit];
    expect(url.href).toBe("https://cloud.example/api/v1/platform/sign_ins/att_1/verify?x=1");
    expect(new Headers(init.headers).get("cookie")).toBe("__Host-zitadel_session=old");
    expect(answer.headers.getSetCookie()).toEqual(["__Host-zitadel_session=new; Path=/; Secure"]);
  });

  // The server's origin is every other service's too (repo-root vercel.json).
  it.each([
    "/cloud/zitadel",
    "/cloud/zitadel/sign_ins",
    "/cloud/zitadel/docs",
    "/cloud/zitadel/cron/events-retention",
    "/cloud/zitadel/cloud/api/account/ensure",
    "/cloud/zitadel/cloud/zitadel/api/v1/platform/sign_ins",
    "/cloud/zitadel/api/v1",
    "/cloud/zitadel/api/v2/platform/sign_ins",
    "/cloud/zitadel/api/v1sign_ins",
  ])("refuses %s, which is no path of the server's API", async (path) => {
    const verdict = vi.fn(human);
    const upstream = vi.fn();
    vi.stubGlobal("fetch", upstream);
    const answer = await forwardSignIn(
      new Request(`https://cloud.example${path}`, { method: "POST", body: "{}" }),
      verdict,
    );
    expect(answer.status).toBe(404);
    expect(await answer.json()).toMatchObject({ code: "req.not_found" });
    expect(verdict).not.toHaveBeenCalled();
    expect(upstream).not.toHaveBeenCalled();
  });

  // `new URL(path, server)` resolves dot segments, so one would leave the prefix.
  it.each([
    "/api/v1/../../docs",
    "/api/v1/..",
    "/api/v1/./sign_ins",
    "/api/v1/sign_ins/../../../cloud/zitadel/api/v1/sign_ins",
  ])("takes %s for no path of the API", (path) => {
    expect(isApiPath(path)).toBe(false);
  });

  it("refuses a path whose dot segments lead out of the API", async () => {
    const upstream = vi.fn();
    vi.stubGlobal("fetch", upstream);
    for (const path of ["/api/v1/../../docs", "/api/v1/%2e%2e/%2E%2E/docs"]) {
      const answer = await forwardSignIn(
        new Request(`https://cloud.example/cloud/zitadel${path}`, { method: "POST", body: "{}" }),
        human,
      );
      expect(answer.status, path).toBe(404);
    }
    expect(upstream).not.toHaveBeenCalled();
  });

  it("forwards to CLOUD_ZITADEL_URL, not its own origin, when it names the server", async () => {
    // As behind the console's dev proxy, which hands the functions their own host.
    vi.stubEnv("CLOUD_ZITADEL_URL", "http://localhost:8094");
    const upstream = vi.fn(async () => new Response("{}"));
    vi.stubGlobal("fetch", upstream);
    await forwardSignIn(
      new Request("http://localhost:5180/cloud/zitadel/api/v1/platform/sign_ins", {
        method: "POST",
        body: "{}",
      }),
      human,
    );
    const [url] = upstream.mock.calls[0] as unknown as [URL];
    expect(url.href).toBe("http://localhost:8094/api/v1/platform/sign_ins");
  });
});

describe("BotID's check", () => {
  it.each(["preview", "staging", "production"])(
    "is skipped in a container (NEXTGEN_ENV '%s'), where BotID cannot answer",
    async (env) => {
      vi.stubEnv("NEXTGEN_ENV", env);
      const check = vi.fn(bot);
      expect(await botCheck(check)()).toEqual({ isBot: false, isVerifiedBot: false });
      expect(check).not.toHaveBeenCalled();
    },
  );

  it("stays on Vercel (NEXTGEN_ENV unset)", () => {
    vi.stubEnv("NEXTGEN_ENV", "");
    expect(botCheck(bot)).toBe(bot);
  });
});

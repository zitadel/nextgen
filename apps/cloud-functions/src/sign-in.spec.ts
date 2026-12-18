import { type SetupServer, it } from "@zitadel/api-mock/vitest";
import { http } from "msw";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";

import { FLOW_COLLECTIONS, FLOW_WRITES, SIGN_IN_PREFIX } from "./contract";
import { botCheck, forwardSignIn, isApiPath, isFlowWrite } from "./sign-in";

const human = async () => ({ isBot: false, isVerifiedBot: false });
const bot = async () => ({ isBot: true, isVerifiedBot: false });

/**
 * Zitadel answering every call under `/api/v1` with `reply`, and keeping each request it receives,
 * so a test reads what was forwarded, and that nothing was when it was not.
 *
 * @param server - The test's MSW server, from the `server` fixture.
 * @param reply - The response each request gets.
 * @returns The requests that arrived, oldest first.
 */
function upstream(
  server: SetupServer,
  reply: () => Response = () => new Response("{}"),
): Request[] {
  const received: Request[] = [];
  server.use(
    http.all("*/api/v1/*", ({ request }) => {
      received.push(request.clone());
      return reply();
    }),
  );
  return received;
}

// Unset unless a test sets it, whatever the shell running the tests exports.
beforeEach(() => vi.stubEnv("CLOUD_ZITADEL_URL", ""));

afterEach(() => {
  vi.unstubAllEnvs();
});

// Where the server answers the flow operations: the platform's own and each
// project's (root ADR 101). Every check holds for both.
const collections = ["/platform/flows", "/projects/proj_1/flows"];

describe("the sign-in widget's calls", () => {
  it("knows the collections the server answers the flow operations at", () => {
    expect([...FLOW_COLLECTIONS]).toEqual(["/platform/flows", "/projects/*/flows"]);
  });

  describe.each(collections)("at %s", (collection) => {
    it.each(["", "/api/v1"])(
      "checks only the two calls that start or advance a flow at '%s'",
      (prefix) => {
        expect(isFlowWrite("POST", `${prefix}${collection}`)).toBe(true);
        expect(isFlowWrite("POST", `${prefix}${collection}/flw_1/submit`)).toBe(true);
        // A flow whose id is a collection's name is one flow all the same.
        expect(isFlowWrite("POST", `${prefix}${collection}/flow/submit`)).toBe(true);
        expect(isFlowWrite("POST", `${prefix}${collection}/flows/submit`)).toBe(true);
        expect(isFlowWrite("GET", `${prefix}${collection}/flw_1`)).toBe(false);
        expect(isFlowWrite("GET", `${prefix}${collection}`)).toBe(false);
        expect(isFlowWrite("GET", `${prefix}${collection}/flw_1/submit`)).toBe(false);
        expect(isFlowWrite("POST", `${prefix}${collection}/flw_1`)).toBe(false);
        expect(isFlowWrite("POST", `${prefix}${collection}/flw_1/submit/again`)).toBe(false);
        expect(isFlowWrite("POST", `${prefix}${collection}/flw_1/other/submit`)).toBe(false);
        expect(isFlowWrite("POST", `${prefix}/sessions/exchange`)).toBe(false);
      },
    );

    // The server answers none of these, so none starts a flow there.
    it.each([
      `/api/v1/api/v1${collection}`,
      `/api/v2${collection}`,
      `/api/v1${collection.slice(1)}`,
      `/api/v1${collection}/flw_1/submit/x`,
      `/api/v1/x${collection}`,
    ])("does not take %s for a flow write", (path) => {
      expect(isFlowWrite("POST", path)).toBe(false);
    });

    it("refuses a flow write from a bot in the server's error envelope, without forwarding it", async ({
      server,
    }) => {
      const sent = upstream(server);
      for (const path of [collection, `${collection}/flw_1/submit`]) {
        const answer = await forwardSignIn(
          new Request(`https://cloud.example/cloud/zitadel/api/v1${path}`, {
            method: "POST",
            body: "{}",
          }),
          bot,
        );
        expect(answer.status, path).toBe(403);
        expect(await answer.json(), path).toMatchObject({ code: "auth.bot_suspected" });
      }
      expect(sent).toEqual([]);
    });

    it("asks for the verdict on a flow write, and forwards a person's to the path it came on", async ({
      server,
    }) => {
      const verdict = vi.fn(human);
      const sent = upstream(server);
      for (const path of [collection, `${collection}/flw_1/submit`]) {
        await forwardSignIn(
          new Request(`https://cloud.example/cloud/zitadel/api/v1${path}`, {
            method: "POST",
            body: "{}",
          }),
          verdict,
        );
      }
      expect(verdict).toHaveBeenCalledTimes(2);
      expect(sent.map((request) => new URL(request.url).pathname)).toEqual([
        `/api/v1${collection}`,
        `/api/v1${collection}/flw_1/submit`,
      ]);
    });

    it.for([
      `/cloud/zitadel/api/v1${collection.replace("/flows", "/%66lows")}`,
      `/cloud/zitadel/api/v1${collection}/flw_1/%73ubmit`,
      `/cloud/zitadel/api/v1${collection}/`,
      `/cloud/zitadel/api/v1/${collection}`,
    ])(
      "refuses %s, a spelling the server could route to a flow write unchecked",
      async (path, { server }) => {
        const verdict = vi.fn(human);
        const sent = upstream(server);
        const answer = await forwardSignIn(
          new Request(`https://cloud.example${path}`, { method: "POST", body: "{}" }),
          verdict,
        );
        expect(answer.status).toBe(404);
        expect(await answer.json()).toMatchObject({ code: "req.not_found" });
        expect(verdict).not.toHaveBeenCalled();
        expect(sent).toEqual([]);
      },
    );
  });

  // `/platform%2Fflows` is one escaped segment the server could decode into
  // the platform's flows: refused like any other escape.
  it("refuses an escaped slash that spells the platform's flows", async ({ server }) => {
    const verdict = vi.fn(human);
    const sent = upstream(server);
    const answer = await forwardSignIn(
      new Request("https://cloud.example/cloud/zitadel/api/v1/platform%2Fflows", {
        method: "POST",
        body: "{}",
      }),
      verdict,
    );
    expect(answer.status).toBe(404);
    expect(verdict).not.toHaveBeenCalled();
    expect(sent).toEqual([]);
  });

  // BotID's client marks only these; a write the check reads that the client
  // never marks is refused for every person.
  it.each(FLOW_WRITES)("checks $method $path, which BotID's client marks", ({ method, path }) => {
    expect(path.startsWith(`${SIGN_IN_PREFIX}/`)).toBe(true);
    const sent = path.slice(SIGN_IN_PREFIX.length).replaceAll("*", "flw_1");
    expect(isFlowWrite(method, sent)).toBe(true);
  });

  it("has BotID's client mark both writes on each collection", () => {
    expect(FLOW_WRITES).toEqual([
      { method: "POST", path: "/cloud/zitadel/api/v1/platform/flows" },
      { method: "POST", path: "/cloud/zitadel/api/v1/platform/flows/*/submit" },
      { method: "POST", path: "/cloud/zitadel/api/v1/projects/*/flows" },
      { method: "POST", path: "/cloud/zitadel/api/v1/projects/*/flows/*/submit" },
    ]);
  });

  // Collections whose names only start as a flow collection's does, and the
  // paths with no project in them that the server no longer answers: none
  // starts a flow, so none is checked as one.
  it.each([
    "/platform/flow_definitions",
    "/platform/flow_definitions/flowdef_1/submit",
    "/platform/flowsx",
    "/platform/flowsx/flw_1/submit",
    "/projects/proj_1/flow_definitions",
    "/projects/proj_1/flowsx/flw_1/submit",
    "/projects/flows",
    "/projects/proj_1/x/flows",
    "/flows",
    "/flows/flw_1/submit",
    "/flow",
  ])("does not take %s for a flow write, with or without the prefix", (path) => {
    expect(isFlowWrite("POST", path)).toBe(false);
    expect(isFlowWrite("POST", `/api/v1${path}`)).toBe(false);
  });

  it.for([
    "/platform/flow_definitions",
    "/platform/flowsx",
    "/projects/proj_1/flowsx/flw_1/submit",
  ])("forwards a POST to %s without asking for a verdict", async (path, { server }) => {
    const verdict = vi.fn(bot);
    const sent = upstream(server);
    const answer = await forwardSignIn(
      new Request(`https://cloud.example/cloud/zitadel/api/v1${path}`, {
        method: "POST",
        body: "{}",
      }),
      verdict,
    );
    expect(answer.status).toBe(200);
    expect(verdict).not.toHaveBeenCalled();
    expect(sent[0]?.url).toBe(`https://cloud.example/api/v1${path}`);
  });

  it("forwards to the server's own path with the cookie, and hands back what it set", async ({
    server,
  }) => {
    const sent = upstream(
      server,
      () =>
        new Response("{}", {
          status: 200,
          headers: { "set-cookie": "__Host-zitadel_session=new; Path=/; Secure" },
        }),
    );
    const answer = await forwardSignIn(
      new Request("https://cloud.example/cloud/zitadel/api/v1/platform/flows/flw_1/submit?x=1", {
        method: "POST",
        headers: { cookie: "__Host-zitadel_session=old", origin: "https://cloud.example" },
        body: "{}",
      }),
      human,
    );
    expect(sent[0]?.url).toBe("https://cloud.example/api/v1/platform/flows/flw_1/submit?x=1");
    expect(sent[0]?.headers.get("cookie")).toBe("__Host-zitadel_session=old");
    expect(answer.headers.getSetCookie()).toEqual(["__Host-zitadel_session=new; Path=/; Secure"]);
  });

  // The server's origin is every other service's too (repo-root vercel.json).
  it.for([
    "/cloud/zitadel",
    "/cloud/zitadel/flows",
    "/cloud/zitadel/flow",
    "/cloud/zitadel/docs",
    "/cloud/zitadel/cron/events-retention",
    "/cloud/zitadel/cloud/api/account/ensure",
    "/cloud/zitadel/cloud/zitadel/api/v1/flows",
    "/cloud/zitadel/cloud/zitadel/api/v1/flow",
    "/cloud/zitadel/api/v1",
    "/cloud/zitadel/api/v2/flows",
    "/cloud/zitadel/api/v2/flow",
    "/cloud/zitadel/api/v1flows",
    "/cloud/zitadel/api/v1flow",
  ])("refuses %s, which is no path of the server's API", async (path, { server }) => {
    const verdict = vi.fn(human);
    const sent = upstream(server);
    const answer = await forwardSignIn(
      new Request(`https://cloud.example${path}`, { method: "POST", body: "{}" }),
      verdict,
    );
    expect(answer.status).toBe(404);
    expect(await answer.json()).toMatchObject({ code: "req.not_found" });
    expect(verdict).not.toHaveBeenCalled();
    expect(sent).toEqual([]);
  });

  // `new URL(path, server)` resolves dot segments, so one would leave the prefix.
  it.each([
    "/api/v1/../../docs",
    "/api/v1/..",
    "/api/v1/./flows",
    "/api/v1/./flow",
    "/api/v1/flows/../../../cloud/zitadel/api/v1/flows",
    "/api/v1/flow/../../../cloud/zitadel/api/v1/flow",
    "/api/v1/flow/../flows",
  ])("takes %s for no path of the API", (path) => {
    expect(isApiPath(path)).toBe(false);
  });

  it("refuses a path whose dot segments lead out of the API", async ({ server }) => {
    const sent = upstream(server);
    for (const path of ["/api/v1/../../docs", "/api/v1/%2e%2e/%2E%2E/docs"]) {
      const answer = await forwardSignIn(
        new Request(`https://cloud.example/cloud/zitadel${path}`, { method: "POST", body: "{}" }),
        human,
      );
      expect(answer.status, path).toBe(404);
    }
    expect(sent).toEqual([]);
  });

  it("forwards to CLOUD_ZITADEL_URL, not its own origin, when it names the server", async ({
    server,
  }) => {
    // As behind the console's dev proxy, which hands the functions their own host.
    vi.stubEnv("CLOUD_ZITADEL_URL", "http://localhost:8094");
    const sent = upstream(server);
    await forwardSignIn(
      new Request("http://localhost:5180/cloud/zitadel/api/v1/platform/flows", {
        method: "POST",
        body: "{}",
      }),
      human,
    );
    expect(sent[0]?.url).toBe("http://localhost:8094/api/v1/platform/flows");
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

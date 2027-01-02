import {
  allows,
  approvedCaller,
  bearerToken,
  browserPage,
  claimCaller,
  openSession,
  refuse,
  wrap,
  type ZitadelGuard,
  type ZitadelGuardResult,
  withSessionCookies,
} from "../../src/guard/guard.ts";
import { ZitadelPrincipal, ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { ZitadelRole } from "../../src/identifier/identifier.ts";
import {
  type ZitadelAnswer,
  type ZitadelDecider,
  type ZitadelQuestion,
  type ZitadelSubject,
  ZitadelPermissions,
  ZitadelRoleDecider,
  ZitadelScopeDecider,
} from "../../src/permission/permission.ts";
import { ZitadelChallenge } from "../../src/failure/failure.ts";
import { ZitadelRejectGuard } from "../../src/guard/guards.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelSessions } from "../../src/session/session.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import { diagnostics } from "../../src/telemetry/channel.ts";

const url = "https://app.example.com/";
const fixed = (result: object): ZitadelGuard => ({
  decide: async () => result as ZitadelGuardResult,
});
const serve = (guard: ZitadelGuard, headers: Record<string, string> = {}) =>
  wrap(guard, async () => new Response("ok", { status: 299 }))(new Request(url, { headers }));

describe("Results", () => {
  it.each([
    ["without a kind", {}, 500],
    ["that proceeds", { kind: "proceed" }, 299],
    ["that refuses", refuse(403, "permission_missing", { headers: { "x-a": "b" } }), 403],
    ["that refuses with 200", { ...refuse(403, "permission_missing"), status: 200 }, 500],
    ["with problem details", refuse(503, "try_again", { problemDetails: true }), 503],
  ])("writes a result %s", async (_name, result, status) => {
    expect((await serve(fixed(result))).status).toBe(status);
  });

  it("rejects without a guard", async () => {
    await expect(serve(undefined as never)).rejects.toThrow(TypeError);
  });
});

describe("BearerToken", () => {
  const read = (authorization: string, address = url) =>
    bearerToken(new Request(address, { headers: { authorization } }));

  it("reads the token of a lower case scheme", () => {
    expect(read("bearer abc")?.reveal()).toBe("abc");
  });

  it.each(["Bearer", "Bearer a b", "Bearer a,b"])("refuses the header %j", (header) => {
    expect(() => read(header)).toThrow("token_invalid");
  });

  it("refuses a token in the query", () => {
    expect(() => read("Bearer abc", `${url}?access_token=x`)).toThrow("token_invalid");
  });

  it("ignores another scheme", () => {
    expect(read("Basic abc")).toBeUndefined();
  });
});

describe("ABrowserPageIsAPageLoadThatAcceptsHtml", () => {
  const page = (method: string, headers: Record<string, string>) =>
    browserPage(new Request(url, { method, headers }));

  it.each([
    ["a GET that accepts html", "GET", { accept: "text/html" }],
    ["a HEAD that accepts html", "HEAD", { accept: "text/html" }],
    ["html among other types", "GET", { accept: "application/json, text/html;q=0.9" }],
    ["a media type in another case", "GET", { accept: "TEXT/HTML" }],
  ] as const)("reads %s as a page", (_name, method, headers) => {
    expect(page(method, headers)).toBe(true);
  });

  it.each([
    ["a write", "POST", { accept: "text/html" }],
    ["a GET with no accept", "GET", {}],
    ["a wildcard", "GET", { accept: "*/*" }],
    ["json only", "GET", { accept: "application/json" }],
    ["a bearer token", "GET", { accept: "text/html", authorization: "Bearer at" }],
    ["an empty authorization", "GET", { accept: "text/html", authorization: "" }],
  ] as const)("does not read %s as a page", (_name, method, headers) => {
    expect(page(method, headers)).toBe(false);
  });
});

describe("AnApprovedCallerStaysWithTheRequest", () => {
  it("reads no caller before one is approved", () => {
    expect(approvedCaller(new Request(url))).toBeUndefined();
  });

  it("reads the caller that a guard approved", () => {
    const request = new Request(url);
    const principal = new ZitadelPrincipal({ kind: "user", id: "ada" as never });
    expect(claimCaller(request, principal, undefined)).toBe(true);
    expect(approvedCaller(request)).toBe(principal);
  });
});

describe("RejectConfiguration", () => {
  const expectation = { issuer: "https://i.example" as never, audiences: [] as never };

  it("refuses to build for services without an expectation", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config());
    expect(() => auth.guards.reject({ callers: ["service"] })).toThrow(
      "config_invalid (expectation)",
    );
  });

  it.each([
    ["without callers", { callers: [] }],
    ["with an expectation without audiences", { expectation }],
  ])("refuses to build %s", (_name, options) => {
    expect(() => new ZitadelRejectGuard({} as never, options as never)).toThrow("config_invalid");
  });

  it("challenges a caller without a verifier", async () => {
    const response = await serve(new ZitadelRejectGuard({} as never));
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toMatch(/^Bearer/);
  });
});

describe("ARefusalHasNoBodyWithoutProblemDetails", () => {
  it("writes an empty 403", async () => {
    const response = await serve(fixed(refuse(403, "permission_missing")));
    expect(response.status).toBe(403);
    expect(await response.text()).toBe("");
  });
});

describe("ABearerTokenIsNotADPoPToken", () => {
  it("leaves a token of the DPoP scheme alone", () => {
    expect(
      bearerToken(new Request(url, { headers: { authorization: "DPoP at" } })),
    ).toBeUndefined();
  });
});

describe("AResultThatPassesCanAddHeaders", () => {
  it("adds them to the answer of the handler", async () => {
    const guard = fixed({ kind: "proceed", headers: new Headers({ "dpop-nonce": "n" }) });
    const response = await serve(guard);
    expect([response.status, response.headers.get("dpop-nonce")]).toEqual([299, "n"]);
  });

  it("writes several challenges of a refusal", () => {
    const challenge = [new ZitadelChallenge(), new ZitadelChallenge({ scheme: "DPoP" })];
    const refused = refuse(401, "login_required", { challenge });
    expect(refused.headers.get("www-authenticate")).toBe("Bearer, DPoP");
  });
});

describe("CookiesAreSecureExceptOnTheOwnMachine", () => {
  const cookie = "a=1; Path=/";
  const redirect = fixed({ kind: "redirect", location: "/", cookies: [cookie] });

  it.each([
    ["app.example.com", true],
    ["localhost.evil.example", true],
    ["10.0.0.2:8080", true],
    ["localhost:3000", false],
    ["127.0.0.1", false],
    ["[::1]:8080", false],
    ["app.localhost", true],
    ["127.0.0.2", true],
  ])("on %s", async (host, secure) => {
    const response = await wrap(
      redirect,
      async () => new Response(),
    )(new Request(`http://${host}/`));
    expect(response.headers.getSetCookie()).toEqual([secure ? `${cookie}; Secure` : cookie]);
  });

  it("does not add the attribute twice", async () => {
    const guard = fixed({ kind: "redirect", location: "/", cookies: [`${cookie}; secure`] });
    const response = await serve(guard);
    expect(response.headers.getSetCookie()).toEqual([`${cookie}; secure`]);
  });
});

describe("ACookieOfTheHandlerWinsByName", () => {
  it("leaves out a session cookie that the handler wrote itself", () => {
    const answer = new Response(null, { headers: { "set-cookie": "a=; Max-Age=0" } });
    const response = withSessionCookies(answer, ["a=renewed; Path=/", "b=1; Path=/"]);
    expect(response.headers.getSetCookie()).toEqual(["a=; Max-Age=0", "b=1; Path=/"]);
  });
});

describe("ASessionIsOpenedOnceForEachInstance", () => {
  it("does not give one instance the session that another opened", async () => {
    const loads = [0, 0];
    const [first, second] = loads.map(
      (_, at) =>
        new ZitadelSessions({
          source: {
            load: async () => {
              loads[at] = (loads[at] ?? 0) + 1;
              return undefined;
            },
            save: async () => [],
            end: async () => [],
          },
        }),
    ) as [ZitadelSessions, ZitadelSessions];
    const request = new Request(url);
    for (const sessions of [first, second, first]) {
      await openSession(sessions, request);
    }
    expect(loads).toEqual([1, 1]);
  });
});

describe("Refusals in the log", () => {
  it("writes one line with the code and no token", async () => {
    const lines: unknown[] = [];
    const channel = diagnostics()?.channel("zitadel:auth");
    const listen = (line: unknown) => lines.push(line);
    channel?.subscribe(listen);
    try {
      await serve(fixed(refuse(403, "permission_missing")), {
        authorization: "Bearer secret-token",
      });
    } finally {
      channel?.unsubscribe(listen);
    }
    expect(lines).toEqual([{ level: "info", code: "permission_missing" }]);
  });
});

/**
 * A custom decider that answers roles with one outcome, or fails.
 */
class Decides implements ZitadelDecider {
  readonly answers: readonly ZitadelSubject["kind"][] = ["role"];
  readonly #outcome: boolean | Error;

  constructor(outcome: boolean | Error) {
    this.#outcome = outcome;
  }

  async decide(questions: readonly ZitadelQuestion[]): Promise<readonly ZitadelAnswer[]> {
    if (this.#outcome instanceof Error) {
      throw this.#outcome;
    }
    return questions.map(() => ({ allowed: this.#outcome === true }));
  }
}

describe("AllowsAsksTheDecidersOfTheGuards", () => {
  const principal = new ZitadelV5Dialect().principal({ sub: "u", sid: "s" });
  const admin = [ZitadelRole.from("admin")];
  const permissions = (outcome: boolean | Error) =>
    new ZitadelPermissions([
      new Decides(outcome),
      new ZitadelRoleDecider(),
      new ZitadelScopeDecider(),
    ]);

  it("allows when the decider allows every subject", async () => {
    await expect(allows(permissions(true), principal, admin)).resolves.toBe(true);
  });

  it("allows nothing to ask", async () => {
    await expect(allows(permissions(false), principal, [])).resolves.toBe(true);
  });

  it("refuses when the decider refuses a subject", async () => {
    await expect(allows(permissions(false), principal, admin)).resolves.toBe(false);
  });

  it("denies when the decider fails in a way that is not temporary", async () => {
    await expect(allows(permissions(new Error("boom")), principal, admin)).resolves.toBe(false);
  });

  it("throws a temporary failure of the decider to be answered as a refusal", async () => {
    const failure = new ZitadelAuthError("server_unavailable", {});
    await expect(allows(permissions(failure), principal, admin)).rejects.toMatchObject({
      temporary: true,
    });
  });
});

import { ZitadelAuth } from "../../src/auth.ts";
import { refusal, type ZitadelRefuse } from "../../src/guard/guard.ts";
import { ZitadelAssuranceGuard } from "../../src/guard/guards.ts";
import { ZitadelAudience, ZitadelScope } from "../../src/identifier/identifier.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";
import {
  ZitadelAuthError,
  ZitadelChallenge,
  ZitadelErrorCode,
  ZitadelProblem,
} from "../../src/failure/failure.ts";

type CodeCase = {
  code: ZitadelErrorCode;
  temporary: boolean;
  httpStatus: number;
  guard: { status: number; retryAfterSeconds?: number; challenge?: string };
};
const { codes } = {
  codes: [
    {
      code: "assurance_required",
      temporary: false,
      httpStatus: 401,
      meaning:
        "The login is too weak or too old for the rule (RFC 9470). The rule needs mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, the acr of the login must be one of mfaAcrValues, or the amr claim must contain mfa (RFC 8176)",
      guard: {
        status: 401,
        challenge: "insufficient_user_authentication",
      },
    },
    {
      code: "callback_invalid",
      temporary: false,
      httpStatus: 400,
      meaning:
        "The login answer does not match a login attempt: unknown or used state, an attempt older than 10 minutes, or no code",
      guard: {
        status: 400,
      },
    },
    {
      code: "config_invalid",
      temporary: false,
      httpStatus: 500,
      meaning:
        "A setting or a part is wrong or missing, or a question about an object has no decider. field names the value",
      guard: {
        status: 500,
      },
    },
    {
      code: "credential_failed",
      temporary: true,
      httpStatus: 503,
      meaning:
        "A signer or a key service of the application failed, so the library cannot prove the identity of the application",
      guard: {
        status: 503,
        retryAfterSeconds: 5,
      },
    },
    {
      code: "issuer_mismatch",
      temporary: false,
      httpStatus: 400,
      meaning: "The metadata or the login answer names another issuer (RFC 9207)",
      guard: {
        status: 400,
      },
    },
    {
      code: "issuer_not_allowed",
      temporary: false,
      httpStatus: 500,
      meaning: "An MCP server names a login server that the application does not accept",
      guard: {
        status: 500,
      },
    },
    {
      code: "login_refused",
      temporary: false,
      httpStatus: 403,
      meaning:
        "ZITADEL refused the login, such as with access_denied or invalid_scope, or the login hook refused it",
      guard: {
        status: 403,
      },
    },
    {
      code: "login_required",
      temporary: false,
      httpStatus: 401,
      meaning: "There is no session, or it ended. loginUrl starts a new login",
      guard: {
        status: 401,
      },
    },
    {
      code: "permission_missing",
      temporary: false,
      httpStatus: 403,
      meaning:
        "The caller lacks a scope, a role or a team, the caller is of the wrong kind, or the decider said no",
      guard: {
        status: 403,
        challenge: "insufficient_scope",
      },
    },
    {
      code: "proof_invalid",
      temporary: false,
      httpStatus: 401,
      meaning: "A DPoP proof or an HTTP signature does not match the token or the request",
      guard: {
        status: 401,
      },
    },
    {
      code: "proof_limit_reached",
      temporary: true,
      httpStatus: 429,
      meaning: "One user and client hold too many unexpired proofs",
      guard: {
        status: 429,
        retryAfterSeconds: 5,
      },
    },
    {
      code: "proof_repeated",
      temporary: false,
      httpStatus: 401,
      meaning: "A proof or a message was already used",
      guard: {
        status: 401,
      },
    },
    {
      code: "renewal_refused",
      temporary: false,
      httpStatus: 500,
      meaning:
        "ZITADEL refused the renewal of a session. ZITADEL v4 sends invalid_request for this, and the library treats it like invalid_grant",
      guard: {
        status: 500,
      },
    },
    {
      code: "server_refused",
      temporary: false,
      httpStatus: 502,
      meaning:
        "The server refused a standard that the application uses, such as PAR or a client credential, or its metadata lacks a required address. The library never retries with less security",
      guard: {
        status: 502,
      },
    },
    {
      code: "server_unavailable",
      temporary: true,
      httpStatus: 503,
      meaning:
        "The server did not answer in time, the network failed, or the server answered 429 or 5xx",
      guard: {
        status: 503,
        retryAfterSeconds: 5,
      },
    },
    {
      code: "session_too_large",
      temporary: false,
      httpStatus: 500,
      meaning:
        "The sealed session is larger than a browser accepts in a cookie. The application must keep the session in a store with ZitadelStoredSession",
      guard: {
        status: 500,
      },
    },
    {
      code: "store_unavailable",
      temporary: true,
      httpStatus: 503,
      meaning: "The session store, the cache or the locker failed",
      guard: {
        status: 503,
        retryAfterSeconds: 5,
      },
    },
    {
      code: "token_expired",
      temporary: false,
      httpStatus: 401,
      meaning: "The token is no longer valid in time, also after leeway",
      guard: {
        status: 401,
        challenge: "invalid_token",
      },
    },
    {
      code: "token_invalid",
      temporary: false,
      httpStatus: 401,
      meaning:
        "The signature, the issuer, the audience, the kind or the algorithm of the token is wrong, or the token cannot be opened",
      guard: {
        status: 401,
        challenge: "invalid_token",
      },
    },
    {
      code: "try_again",
      temporary: true,
      httpStatus: 503,
      meaning:
        "Another worker renews the same session at this moment, or the rule of FR-028 applies after a refused renewal. The same request can work a moment later",
      guard: {
        status: 503,
        retryAfterSeconds: 5,
      },
    },
    {
      code: "webhook_invalid",
      temporary: false,
      httpStatus: 401,
      meaning: "The signature or the time of a webhook from ZITADEL is wrong",
      guard: {
        status: 401,
      },
    },
  ],
} as unknown as { codes: CodeCase[] };
type Parts = Record<string, unknown>;
const file = {
  build: [
    {
      challenge: {},
      header: "Bearer",
    },
    {
      challenge: {
        error: "insufficient_scope",
        scope: ["a", "b"],
        resourceMetadata: "https://api.example.com/.well-known/oauth-protected-resource",
      },
      header:
        'Bearer error="insufficient_scope", scope="a b", resource_metadata="https://api.example.com/.well-known/oauth-protected-resource"',
    },
    {
      challenge: {
        error: "insufficient_user_authentication",
        acrValues: ["mfa"],
        maxAgeSeconds: 300,
      },
      header: 'Bearer error="insufficient_user_authentication", acr_values="mfa", max_age=300',
    },
  ],
  read: [
    {
      headers: ["Bearer"],
      found: true,
      challenge: {},
    },
    {
      headers: ['Basic realm="x"'],
      found: false,
    },
    {
      headers: ['bearer error="invalid_token", error_description="a \\"quoted\\", text"'],
      found: true,
      challenge: {
        error: "invalid_token",
        errorDescription: 'a "quoted", text',
      },
    },
    {
      headers: [
        "Basic x",
        'Bearer scope="a b", resource_metadata="https://m.example.com/x", max_age="0"',
      ],
      found: true,
      challenge: {
        scope: ["a", "b"],
        resourceMetadata: "https://m.example.com/x",
        maxAgeSeconds: 0,
      },
    },
    {
      headers: ['DPoP error="use_dpop_nonce"'],
      found: true,
      challenge: {
        error: "use_dpop_nonce",
      },
    },
  ],
} as {
  build: { challenge: Record<string, string>; header: string | null }[];
  read: { headers: string[]; found: boolean; challenge?: Parts }[];
};

describe("ErrorMatchesCodeAndCause", () => {
  it("carries the code, the details and the cause", () => {
    const cause = new Error("x");
    const error = new ZitadelAuthError("config_invalid", { field: "issuer" }, { cause });
    expect(error.details.field).toBe("issuer");
    expect(error.cause).toBe(cause);
    expect(error.message).toBe("config_invalid (issuer)");
    expect(error.temporary).toBe(false);
  });

  it("is recognized by code", () => {
    const error: unknown = new ZitadelAuthError("token_invalid", {});
    expect(ZitadelAuthError.is(error)).toBe(true);
    expect(ZitadelAuthError.is(error, "token_invalid")).toBe(true);
    expect(ZitadelAuthError.is(error, "token_expired")).toBe(false);
    expect(ZitadelAuthError.is(new Error("x"))).toBe(false);
    expect(error instanceof ZitadelAuthError).toBe(true);
  });
});

describe("ErrorMessageHidesServerDescription", () => {
  it("never puts the server description into the message", () => {
    const error = new ZitadelAuthError("server_refused", {}, { serverDescription: "s3cret" });
    expect(error.message).not.toContain("s3cret");
  });
});

describe("Codes", () => {
  it("lists the twenty codes of the contract", () => {
    expect(new Set(Object.values(ZitadelErrorCode)).size).toBe(21);
    expect(Object.isFrozen(ZitadelErrorCode)).toBe(true);
  });

  it.each(["credential_failed", "server_unavailable", "store_unavailable", "try_again"] as const)(
    "marks %s as temporary",
    (code) => {
      expect(new ZitadelAuthError(code, {}).temporary).toBe(true);
    },
  );

  it.each([
    ["callback_invalid", 400, false],
    ["token_expired", 401, false],
    ["permission_missing", 403, false],
    ["config_invalid", 500, false],
    ["server_refused", 502, false],
    ["try_again", 503, true],
    ["proof_limit_reached", 429, true],
    ["store_unavailable", 503, true],
  ] as const)("gives %s the status %i", (code, status, temporary) => {
    const error = new ZitadelAuthError(code, {} as never);
    expect([error.httpStatus, error.temporary]).toEqual([status, temporary]);
  });
});

describe("CodeOf", () => {
  it("reads the code of an error of this library only", () => {
    const error: unknown = new ZitadelAuthError("login_refused", {});
    expect(ZitadelAuthError.is(error) ? error.code : undefined).toBe("login_refused");
    expect(ZitadelAuthError.is(new Error("x"))).toBe(false);
  });
});

describe("ProblemWrite", () => {
  it("writes a problem response", async () => {
    const response = new ZitadelProblem({ title: "Closed", status: 409 }).toResponse();
    expect(response.status).toBe(409);
    expect(response.headers.get("content-type")).toBe("application/problem+json");
    expect(await response.json()).toEqual({ title: "Closed", status: 409 });
  });

  it.each([200, 600, 400.5])("refuses the status %s", (status) => {
    expect(() => new ZitadelProblem({ title: "x", status })).toThrow("config_invalid (status)");
  });

  it("writes the extensions, which cannot replace a member", async () => {
    const response = new ZitadelProblem({
      title: "Closed",
      status: 409,
      extensions: { status: 200, order: "1" },
    }).toResponse();
    expect(await response.json()).toEqual({
      title: "Closed",
      status: 409,
      order: "1",
    });
  });
});

describe("ChallengeRoundTrip", () => {
  it("reads what it writes", () => {
    const made = new ZitadelChallenge({
      error: "insufficient_scope",
      scope: ["a"],
      realm: 'x "y"',
    });
    expect(ZitadelChallenge.parse(made.toString())).toEqual(made);
  });

  it("reads every member that it writes", () => {
    const made = new ZitadelChallenge({
      error: "insufficient_user_authentication",
      errorDescription: 'say "hi"',
      scope: ["a", "b"],
      acrValues: ["mfa"],
      maxAgeSeconds: 300,
      resourceMetadata: "https://x/.well-known/oauth-protected-resource",
    });
    expect(ZitadelChallenge.parse(["Basic x", made.toString()])).toEqual(made);
  });
});

describe("ChallengeCannotInjectHeaderLines", () => {
  it("cannot add a header line", () => {
    expect(new ZitadelChallenge({ error: "a\r\nb" }).toString()).toBe('Bearer error="ab"');
  });

  it("cannot add a header line through the realm", () => {
    expect(new ZitadelChallenge({ realm: "a\r\nX: y" }).toString()).not.toMatch(/[\r\n]/);
  });
});

describe("ParseChallengeWithoutBearer", () => {
  it("reads only a Bearer or DPoP challenge", () => {
    expect(ZitadelChallenge.parse("DPoP max_age=60")?.maxAgeSeconds).toBe(60);
    expect(ZitadelChallenge.parse(["Basic x", "Bearer"])?.toString()).toBe("Bearer");
    expect(ZitadelChallenge.parse("Basic x")).toBeUndefined();
  });

  it.each([
    ["a run of dashes", `Bearer ${"-".repeat(200_000)}`],
    ["quoted values that never end", `Bearer ${'a="\\'.repeat(50_000)}`],
  ])("reads %s quickly", (_name, header) => {
    const start = performance.now();
    expect(ZitadelChallenge.parse(header)?.error).toBeUndefined();
    expect(performance.now() - start).toBeLessThan(1000);
  });
});

// The answer of a real guard that refuses with the code.
async function challenged(code: ZitadelErrorCode): Promise<ZitadelRefuse> {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const guard = auth
    .resource("https://orders.example.com" as never, {
      audiences: [ZitadelAudience.from(issuer.clientId)],
      scopes: [ZitadelScope.from("orders:read")],
    })
    .guard();
  const claims: Record<string, unknown> = { scope: "orders:read" };
  if (code === "token_expired") {
    claims.exp = 1;
  }
  if (code === "permission_missing") {
    claims.scope = "other";
  }
  const token = code === "token_invalid" ? "junk" : await issuer.token(claims);
  const request = new Request("https://orders.example.com/", {
    headers: { authorization: `Bearer ${token}` },
  });
  const stepUp = new ZitadelAssuranceGuard(
    guard,
    { clock: issuer.clock, leewaySeconds: 60, mfaAcrValues: ["mfa"] } as never,
    { mfa: true },
  );
  const result = await (code === "assurance_required" ? stepUp : guard).decide(request);
  return result as ZitadelRefuse;
}

describe("ErrorVectors", () => {
  it("has the same codes", () => {
    expect(Object.values(ZitadelErrorCode).sort()).toEqual(codes.map((one) => one.code).sort());
  });

  it.each(codes)("$code", async ({ code, temporary, httpStatus, guard }) => {
    const error = new ZitadelAuthError(code, {} as never);
    const answer = refusal(error);
    expect({
      temporary: error.temporary,
      httpStatus: error.httpStatus,
      status: answer.status,
      retryAfter: answer.headers.get("retry-after"),
    }).toEqual({
      temporary,
      httpStatus,
      status: guard.status,
      retryAfter: guard.retryAfterSeconds?.toString() ?? null,
    });
    if (guard.challenge !== undefined) {
      const refused = await challenged(code);
      expect([refused.status, refused.code]).toEqual([guard.status, code]);
      expect(refused.headers.get("www-authenticate")).toContain(`error="${guard.challenge}"`);
    }
  });
});

describe("ChallengeVectors", () => {
  it.each(file.build)("builds $header", ({ challenge, header }) => {
    const built = new ZitadelChallenge(challenge).toString();
    expect(built).toBe(header ?? built);
    expect(ZitadelChallenge.parse(built)).toMatchObject(challenge);
  });

  it.each(file.read)("reads $headers", ({ headers, found, challenge }) => {
    const read = ZitadelChallenge.parse(headers);
    expect(read !== undefined).toBe(found);
    if (found) {
      expect(read).toMatchObject(challenge as Parts);
    }
  });
});

describe("ADPoPChallengeNamesTheAlgorithms", () => {
  it("writes them after the address of the metadata and reads them back", () => {
    const challenge = new ZitadelChallenge({
      scheme: "DPoP",
      resourceMetadata: "https://a.example/m",
      algs: ["ES256", "EdDSA"],
    });
    const header = String(challenge);
    expect(header).toBe('DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA"');
    expect(ZitadelChallenge.parse([header])?.algs).toEqual(["ES256", "EdDSA"]);
  });
});

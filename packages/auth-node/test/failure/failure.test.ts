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
import { vectorFile as vectors, ran } from "../__fixtures__/vectors.ts";

type CodeCase = {
  code: ZitadelErrorCode;
  temporary: boolean;
  httpStatus: number;
  guard: { status: number; retryAfterSeconds?: number; challenge?: string };
};
const { codes } = vectors<{ codes: CodeCase[] }>("errors");
type Parts = Record<string, unknown>;
const file = vectors<{
  build: { challenge: Record<string, string>; header: string | null }[];
  read: { headers: string[]; found: boolean; challenge?: Parts }[];
}>("challenge");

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
    expect(new Set(Object.values(ZitadelErrorCode)).size).toBe(20);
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

  it.each(codes)(
    "$code",
    ran(codes, async ({ code, temporary, httpStatus, guard }) => {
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
    }),
  );
});

describe("ChallengeVectors", () => {
  it.each(file.build)(
    "builds $header",
    ran(file.build, ({ challenge, header }) => {
      const built = new ZitadelChallenge(challenge).toString();
      expect(built).toBe(header ?? built);
      expect(ZitadelChallenge.parse(built)).toMatchObject(challenge);
    }),
  );

  it.each(file.read)(
    "reads $headers",
    ran(file.read, ({ headers, found, challenge }) => {
      const read = ZitadelChallenge.parse(headers);
      expect(read !== undefined).toBe(found);
      if (found) {
        expect(read).toMatchObject(challenge as Parts);
      }
    }),
  );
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

import { refusal } from "../../src/guard/guard.ts";
import { readFileSync } from "node:fs";
import {
  ZitadelAuthError,
  ZitadelChallenge,
  ZitadelErrorCode,
  ZitadelProblem,
} from "../../src/failure/failure.ts";

describe("ZitadelErrorCode", () => {
  it("lists the twenty codes of the contract", () => {
    expect(new Set(Object.values(ZitadelErrorCode)).size).toBe(20);
    expect(Object.isFrozen(ZitadelErrorCode)).toBe(true);
  });
});

describe("ZitadelAuthError", () => {
  it("carries the code, the details and the cause", () => {
    const cause = new Error("x");
    const error = new ZitadelAuthError("config_invalid", { field: "issuer" }, { cause });
    expect(error.details.field).toBe("issuer");
    expect(error.cause).toBe(cause);
    expect(error.message).toBe("config_invalid (issuer)");
    expect(error.temporary).toBe(false);
  });

  it.each(["credential_failed", "server_unavailable", "store_unavailable", "try_again"] as const)(
    "marks %s as temporary",
    (code) => {
      expect(new ZitadelAuthError(code, {}).temporary).toBe(true);
    },
  );

  it("never puts the server description into the message", () => {
    const error = new ZitadelAuthError("server_refused", {}, { serverDescription: "s3cret" });
    expect(error.message).not.toContain("s3cret");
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

describe("ZitadelChallenge", () => {
  it("reads what it writes", () => {
    const made = new ZitadelChallenge({
      error: "insufficient_scope",
      scope: ["a"],
      realm: 'x "y"',
    });
    expect(ZitadelChallenge.parse(made.toString())).toEqual(made);
  });

  it("reads only a Bearer or DPoP challenge", () => {
    expect(ZitadelChallenge.parse("DPoP max_age=60")?.maxAgeSeconds).toBe(60);
    expect(ZitadelChallenge.parse(["Basic x", "Bearer"])?.toString()).toBe("Bearer");
    expect(ZitadelChallenge.parse("Basic x")).toBeUndefined();
  });

  it("cannot add a header line", () => {
    expect(new ZitadelChallenge({ error: "a\r\nb" }).toString()).toBe('Bearer error="ab"');
  });
});

describe("ZitadelProblem", () => {
  it("writes a problem response", async () => {
    const response = new ZitadelProblem({ title: "Closed", status: 409 }).toResponse();
    expect(response.status).toBe(409);
    expect(response.headers.get("content-type")).toBe("application/problem+json");
    expect(await response.json()).toEqual({ type: "about:blank", title: "Closed", status: 409 });
  });

  it.each([200, 600, 400.5])("refuses the status %s", (status) => {
    expect(() => new ZitadelProblem({ title: "x", status })).toThrow("config_invalid (status)");
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared error vectors", () => {
  type CodeCase = { code: ZitadelErrorCode; temporary: boolean; httpStatus: number };
  const { codes } = vectors<{ codes: CodeCase[] }>("errors");

  it("has the same codes", () => {
    expect(Object.values(ZitadelErrorCode).sort()).toEqual(codes.map((one) => one.code).sort());
  });

  it.each(codes)("$code", ({ code, temporary, httpStatus }) => {
    const error = new ZitadelAuthError(code, {} as never);
    expect({ temporary: error.temporary, httpStatus: refusal(error).status }).toEqual({
      temporary,
      httpStatus,
    });
  });
});

describe("the shared challenge vectors", () => {
  type Parts = Record<string, unknown>;
  const file = vectors<{
    build: { challenge: Record<string, string>; header: string | null }[];
    read: { headers: string[]; found: boolean; challenge?: Parts }[];
  }>("challenge");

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

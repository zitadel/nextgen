/**
 * Unit tests for getAuth().
 *
 * getAuth() reads the `x-zitadel-auth-token` request header and must treat it as
 * **untrusted input**: on routes outside the middleware `matcher` the header
 * arrives straight from the client, so every value is re-verified — JWTs
 * cryptographically (signature via a real RSA key pair and a mocked JWKS
 * endpoint), opaque tokens against a mocked `GET /api/v1/projects/{project_id}/sessions/me`.
 *
 * The forged-header cases in this file are the regression tests for the
 * header-spoofing vulnerability: a JWT-shaped value with a bogus signature
 * and a random opaque string must both resolve to signed out.
 */

import { configureZitadel } from "@zitadel/api/config";
import { applySession, clearSession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { generateKeyPairSync, createSign } from "node:crypto";
import { describe, expect, vi, beforeEach, afterEach } from "vitest";

const ISSUER = "http://issuer.test";

/** The project the app signs its users in to. */
const PROJECT = "proj-1";

/** Another project on the same server. */
const OTHER_PROJECT = "proj-other";

const OPTIONS = { url: ISSUER, projectId: PROJECT };

const { privateKey, publicKey } = generateKeyPairSync("rsa", {
  modulusLength: 2048,
});
const PRIVATE_KEY_PEM = privateKey.export({ type: "pkcs8", format: "pem" }).toString();
const PUBLIC_KEY_JWK = publicKey.export({
  format: "jwk",
}) as JsonWebKey;

/** Monotonically increasing kid counter — each test gets a fresh JWKS cache slot. */
let kidCounter = 0;
function nextKid(): string {
  return `auth-test-key-${++kidCounter}`;
}

function b64url(buf: Buffer): string {
  return buf.toString("base64").replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

/** A compact RS256 JWT signed with the test private key. */
function makeSignedJwt(payload: Record<string, unknown>, kid: string): string {
  const header = b64url(Buffer.from(JSON.stringify({ alg: "RS256", typ: "JWT", kid })));
  const body = b64url(Buffer.from(JSON.stringify(payload)));
  const signing = `${header}.${body}`;
  const sig = createSign("SHA256").update(signing).sign(PRIVATE_KEY_PEM);
  return `${signing}.${b64url(sig)}`;
}

/** A JWT-shaped token whose signature is garbage — what a spoofer would send. */
function makeForgedJwt(payload: Record<string, unknown>, kid: string): string {
  const header = b64url(Buffer.from(JSON.stringify({ alg: "RS256", typ: "JWT", kid })));
  const body = b64url(Buffer.from(JSON.stringify(payload)));
  return `${header}.${body}.${b64url(Buffer.from("forged-signature"))}`;
}

/** A JWE-shaped token (5 segments, header carries `enc`) — the backend's real format. */
function makeJweShapedToken(): string {
  const header = b64url(Buffer.from(JSON.stringify({ alg: "A256GCMKW", enc: "A256GCM" })));
  return `${header}.enckey.iv.ciphertext.tag`;
}

/** Unix timestamp `offsetSeconds` seconds from now. */
function ts(offsetSeconds: number): number {
  return Math.floor(Date.now() / 1000) + offsetSeconds;
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

const mockHeadersMap = new Map<string, string>();

vi.mock("next/headers", () => ({
  headers: vi.fn(() =>
    Promise.resolve({
      get: (name: string) => mockHeadersMap.get(name) ?? null,
    }),
  ),
}));

const fetchMock = vi.fn<typeof fetch>();

/**
 * Routes JWKS requests to a key set containing the test public key under
 * `kid`; everything else falls through to `sessionsMe`.
 */
function routeFetch(kid: string, sessionsMe: (url: string) => Response | Promise<Response>) {
  vi.stubGlobal("fetch", fetchMock);
  fetchMock.mockImplementation((input) => {
    const url = String(input);
    if (url === `${ISSUER}/auth/keys`) {
      return Promise.resolve(
        jsonResponse({ keys: [{ ...PUBLIC_KEY_JWK, kid, alg: "RS256", use: "sig" }] }),
      );
    }
    return Promise.resolve(sessionsMe(url));
  });
}

async function importAuth() {
  const { getAuth } = await import("../auth.js");
  return getAuth;
}

async function importAuthModule() {
  return import("../auth.js");
}

async function thrown(run: () => Promise<unknown>): Promise<unknown> {
  try {
    await run();
  } catch (error) {
    return error;
  }
  return undefined;
}

beforeEach(() => {
  mockHeadersMap.clear();
  fetchMock.mockReset();
  vi.spyOn(console, "warn").mockImplementation(() => {});
  vi.resetModules();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});

// Each test re-imports the module after resetModules, and the first import of a
// cold run can outlast the default 5 s on a loaded CI runner.
describe("getAuth()", { timeout: 30_000 }, () => {
  it("returns unauthenticated when the x-zitadel-auth-token header is absent", async () => {
    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
  });

  it("returns unauthenticated for the middleware's empty-string tunnel value", async () => {
    mockHeadersMap.set("x-zitadel-auth-token", "");
    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
  });

  // ── JWT path: verification, not decoding ─────────────────────────────

  it("rejects a forged JWT-shaped header (bogus signature)", async () => {
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    mockHeadersMap.set(
      "x-zitadel-auth-token",
      makeForgedJwt({ sub: "attacker", iss: ISSUER, exp: ts(3600) }, kid),
    );

    const auth = await importAuth();
    const result = await auth(OPTIONS);

    expect(result).toEqual({ isAuthenticated: false, session: null });
    expect(console.warn).toHaveBeenCalledWith(expect.stringContaining("failed JWT verification"));
  });

  it("accepts a correctly signed JWT and maps its claims", async () => {
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    const token = makeSignedJwt(
      {
        sub: "user-abc",
        email: "alice@example.com",
        name: "Alice",
        iss: ISSUER,
        aud: PROJECT,
        exp: ts(3600),
      },
      kid,
    );
    mockHeadersMap.set("x-zitadel-auth-token", token);

    const auth = await importAuth();
    const result = await auth(OPTIONS);

    expect(result).toEqual({
      isAuthenticated: true,
      session: {
        userId: "user-abc",
        identifier: "alice@example.com",
        identifierProperty: null,
        display: "Alice",
        token,
      },
    });
  });

  it("nulls identifier and display when the signed JWT omits the claims", async () => {
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    mockHeadersMap.set(
      "x-zitadel-auth-token",
      makeSignedJwt({ sub: "user-xyz", iss: ISSUER, aud: PROJECT, exp: ts(3600) }, kid),
    );

    const auth = await importAuth();
    const result = await auth(OPTIONS);

    expect(result.isAuthenticated).toBe(true);
    if (result.isAuthenticated) {
      expect(result.session.identifier).toBeNull();
      expect(result.session.display).toBeNull();
    }
  });

  it("rejects a correctly signed JWT without a sub claim", async () => {
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    mockHeadersMap.set(
      "x-zitadel-auth-token",
      makeSignedJwt({ email: "nosub@example.com", iss: ISSUER, aud: PROJECT, exp: ts(3600) }, kid),
    );

    const auth = await importAuth();
    // Must NOT fall through to the opaque path and come back authenticated.
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
  });

  it("rejects an expired signed JWT", async () => {
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    mockHeadersMap.set(
      "x-zitadel-auth-token",
      makeSignedJwt({ sub: "user-late", iss: ISSUER, aud: PROJECT, exp: ts(-3600) }, kid),
    );

    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
  });

  // ── Opaque path: backend validation, not blind trust ─────────────────

  it("rejects a random opaque header value the backend does not know", async () => {
    clearSession();
    mockHeadersMap.set("x-zitadel-auth-token", "attacker-supplied-junk");

    const auth = await importAuth();

    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
  });

  it("authenticates a backend-confirmed opaque token with the real identity", async () => {
    applySession({
      project_id: PROJECT,
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });
    const token = makeJweShapedToken();
    mockHeadersMap.set("x-zitadel-auth-token", token);

    const auth = await importAuth();

    expect(await auth(OPTIONS)).toEqual({
      isAuthenticated: true,
      session: {
        userId: "user-1",
        identifier: "bob@example.com",
        identifierProperty: "email",
        display: "Bob",
        token,
      },
    });
  });

  it("treats an anonymous session (no user_id) as signed out", async () => {
    applySession({ project_id: PROJECT });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();

    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
  });

  it("fails closed and warns on unexpected backend statuses", async ({ mock }) => {
    mock.refuseNextSessionRead(500, { error: "boom" });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
    expect(console.warn).toHaveBeenCalledWith(expect.stringContaining("HTTP 500"));
  });

  it("fails closed and warns when the backend is unreachable", async ({ mock }) => {
    mock.failNextSessionReadWithNetworkError();
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
    expect(console.warn).toHaveBeenCalledWith(
      expect.stringContaining("Could not check the session cookie"),
    );
  });

  it("aborts opaque validation after opaqueTokenTimeoutMs and fails closed", async ({ mock }) => {
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    const result = await auth({ ...OPTIONS, opaqueTokenTimeoutMs: 5 });

    expect(result).toEqual({ isAuthenticated: false, session: null });
    expect(console.warn).toHaveBeenCalledWith(
      expect.stringContaining("Could not check the session cookie"),
    );
  });

  it("falls back to the ZITADEL_URL environment variable for the backend URL", async () => {
    vi.stubEnv("ZITADEL_URL", ISSUER);
    vi.stubEnv("ZITADEL_PROJECT_ID", PROJECT);
    applySession({ project_id: PROJECT, user_id: "user-3" });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    const result = await auth();

    expect(result.isAuthenticated).toBe(true);
  });

  it("verifies a JWT against a backend url given with a trailing slash", async () => {
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    const token = makeSignedJwt({ sub: "user-abc", iss: ISSUER, aud: PROJECT, exp: ts(3600) }, kid);
    mockHeadersMap.set("x-zitadel-auth-token", token);

    const auth = await importAuth();
    const result = await auth({ ...OPTIONS, url: `${ISSUER}/` });

    expect(result.isAuthenticated).toBe(true);
  });

  it("asks the session probe at a backend url given with a trailing slash", async () => {
    applySession({ project_id: PROJECT, user_id: "u3" });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    const result = await auth({ ...OPTIONS, url: `${ISSUER}/` });

    expect(result.isAuthenticated).toBe(true);
  });

  // ── Project binding: a session counts only in the app's own project ──

  it("rejects a correctly signed JWT issued for another project", async () => {
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    mockHeadersMap.set(
      "x-zitadel-auth-token",
      makeSignedJwt({ sub: "user-abc", iss: ISSUER, aud: OTHER_PROJECT, exp: ts(3600) }, kid),
    );

    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
    // Not a forgery: the token verified, it only belongs elsewhere.
    expect(console.warn).not.toHaveBeenCalled();
  });

  it("treats a live session of another project as signed out", async () => {
    applySession({ project_id: OTHER_PROJECT, user_id: "user-4" });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
  });

  it("treats the backend's refusal of another project's session as signed out, quietly", async ({
    mock,
  }) => {
    mock.refuseNextSessionRead(403, {
      code: "sess.project_mismatch",
      message: "different project",
    });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
    expect(console.warn).not.toHaveBeenCalled();
  });

  // Only the server's project-mismatch answer is a quiet "not signed in here";
  // any other 403 (a proxy, a firewall) is a failure worth a log line.
  it("warns on a 403 that is not a project mismatch", async ({ mock }) => {
    mock.refuseNextSessionRead(403, { code: "auth.csrf_invalid" });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    expect(await auth(OPTIONS)).toEqual({ isAuthenticated: false, session: null });
    expect(console.warn).toHaveBeenCalledWith(expect.stringContaining("HTTP 403"));
  });

  it("signs no one in, and says why, when no project is configured", async () => {
    vi.stubEnv("ZITADEL_PROJECT_ID", "");
    vi.stubEnv("NEXT_PUBLIC_ZITADEL_PROJECT_ID", "");
    const kid = nextKid();
    routeFetch(kid, () => jsonResponse({}, 500));
    mockHeadersMap.set(
      "x-zitadel-auth-token",
      makeSignedJwt({ sub: "user-abc", iss: ISSUER, aud: PROJECT, exp: ts(3600) }, kid),
    );

    const auth = await importAuth();
    expect(await auth({ url: ISSUER })).toEqual({ isAuthenticated: false, session: null });
    expect(console.warn).toHaveBeenCalledWith(expect.stringContaining("no project id"));
  });

  it.each(["ZITADEL_PROJECT_ID", "NEXT_PUBLIC_ZITADEL_PROJECT_ID"])(
    "falls back to the %s environment variable for the project",
    async (variable) => {
      vi.stubEnv("ZITADEL_PROJECT_ID", "");
      vi.stubEnv(variable, PROJECT);
      applySession({ project_id: PROJECT, user_id: "u5" });
      mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

      const auth = await importAuth();
      expect((await auth({ url: ISSUER })).isAuthenticated).toBe(true);
    },
  );

  // configureZitadel() is write-once for the whole file, so this test runs last.
  // A middleware built with createProxy(config) holds sessions to the handle's
  // project; getAuth() reads it from the same handle when no variable names one.
  it("falls back to the project of configureZitadel()", async () => {
    vi.stubEnv("ZITADEL_PROJECT_ID", "");
    vi.stubEnv("NEXT_PUBLIC_ZITADEL_PROJECT_ID", "");
    configureZitadel({ projectId: PROJECT });
    applySession({ project_id: PROJECT, user_id: "u6" });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());

    const auth = await importAuth();
    expect((await auth({ url: ISSUER })).isAuthenticated).toBe(true);
  });
});

describe("ensureAuthenticated", { timeout: 30_000 }, () => {
  it("returns the state of a signed-in visitor", async () => {
    applySession({
      project_id: PROJECT,
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/reports");
    const { ensureAuthenticated } = await importAuthModule();
    expect(await ensureAuthenticated(OPTIONS)).toMatchObject({
      isAuthenticated: true,
      session: { userId: "user-1" },
    });
  });

  it("redirects a signed-out visitor to the login page with next", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/reports?tab=open");
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      digest: expect.stringContaining("/login?next=%2Freports%3Ftab%3Dopen"),
    });
  });

  it("puts the sign-in options on the redirect, the same URL signIn() builds", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/reports");
    const { ensureAuthenticated } = await importAuthModule();
    expect(
      await thrown(() =>
        ensureAuthenticated({
          ...OPTIONS,
          accountName: "ada@example.com",
          flowPurpose: "register",
          teamId: "team-1",
        }),
      ),
    ).toMatchObject({
      digest: expect.stringContaining(
        "/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1&next=%2Freports",
      ),
    });
  });

  it("defaults to the loginPath of the middleware", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/reports");
    mockHeadersMap.set("x-zitadel-ensure-login-path", "/sign-in");
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      digest: expect.stringContaining("/sign-in?next=%2Freports"),
    });
  });

  it("reads a percent-encoded loginPath of the middleware", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/reports");
    mockHeadersMap.set("x-zitadel-ensure-login-path", encodeURI("/登录"));
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      digest: expect.stringContaining(encodeURI("/登录")),
    });
  });

  it("puts the pageUrl option in next instead of the request URL", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuthModule();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, pageUrl: "/reports?tab=open" })),
    ).toMatchObject({
      digest: expect.stringContaining("/login?next=%2Freports%3Ftab%3Dopen"),
    });
  });

  it("ignores the basePath option when it looks for the sign-in page", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/app/login");
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated({ ...OPTIONS, basePath: "/app" }))).toMatchObject(
      {
        code: "E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD",
      },
    );
  });

  it("does not take a longer path for the basePath", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/application/login");
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated({ ...OPTIONS, basePath: "/app" }))).toMatchObject(
      {
        digest: expect.stringContaining("/login?next=%2Fapplication%2Flogin"),
      },
    );
  });

  it("reads the basePath of the middleware", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/app/login");
    mockHeadersMap.set("x-zitadel-ensure-base-path", "/app");
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      code: "E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD",
    });
  });

  it("refuses a pageUrl that is not an http or https URL for a signed-in visitor", async () => {
    applySession({
      project_id: PROJECT,
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuthModule();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, pageUrl: "javascript:alert(1)" })),
    ).toMatchObject({
      message: expect.stringContaining("pageUrl must be"),
    });
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/reports");
    const { ensureAuthenticated } = await importAuthModule();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, loginPath: "/登录" })),
    ).toMatchObject({
      digest: expect.stringContaining("/%E7%99%BB%E5%BD%95?next=%2Freports"),
    });
  });

  it("puts a pageUrl with non-Latin characters in next", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuthModule();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, pageUrl: "/报告?标签=打开" })),
    ).toMatchObject({
      digest: expect.stringContaining(
        "/login?next=%2F%25E6%258A%25A5%25E5%2591%258A%3F%25E6%25A0%2587%25E7%25AD%25BE%3D%25E6%2589%2593%25E5%25BC%2580",
      ),
    });
  });

  it("refuses a pageUrl that is not an http or https URL", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuthModule();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, pageUrl: "javascript:alert(1)" })),
    ).toMatchObject({
      message: expect.stringContaining("pageUrl must be"),
    });
  });

  it("throws when the middleware did not run on the route", async () => {
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      code: "E_ZITADEL_ENSURE_REQUEST_URL_MISSING",
    });
  });

  it("uses only the path and query of the pageUrl option", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuthModule();
    expect(
      await thrown(() =>
        ensureAuthenticated({ ...OPTIONS, pageUrl: "https://other.example/reports?tab=open" }),
      ),
    ).toMatchObject({
      digest: expect.stringContaining("/login?next=%2Freports%3Ftab%3Dopen"),
    });
  });

  it("does not redirect when the session could not be judged", async ({ mock }) => {
    mock.refuseNextSessionRead(500, { error: "boom" });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/reports");
    const { ensureAuthenticated } = await importAuthModule();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      code: "E_ZITADEL_ENSURE_SESSION_UNKNOWN",
    });
  });
});

describe("ensureUnauthenticated", { timeout: 30_000 }, () => {
  it("sends a signed-in visitor to redirectTo", async () => {
    applySession({
      project_id: PROJECT,
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/login");
    const { ensureUnauthenticated } = await importAuthModule();
    expect(
      await thrown(() => ensureUnauthenticated({ ...OPTIONS, redirectTo: "/home" })),
    ).toMatchObject({
      digest: expect.stringContaining("/home"),
    });
  });

  it("reads the basePath of the middleware", async () => {
    applySession({
      project_id: PROJECT,
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/app");
    mockHeadersMap.set("x-zitadel-ensure-base-path", "/app");
    const { ensureUnauthenticated } = await importAuthModule();
    expect(await thrown(() => ensureUnauthenticated(OPTIONS))).toMatchObject({
      code: "E_ZITADEL_ENSURE_REDIRECT_LOOP",
    });
  });

  it("leaves a signed-out visitor on the page", async () => {
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/login");
    const { ensureUnauthenticated } = await importAuthModule();
    expect(await thrown(() => ensureUnauthenticated(OPTIONS))).toBeUndefined();
  });

  it("stays when the pageUrl option carries a pending sign-in", async () => {
    applySession({
      project_id: PROJECT,
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });
    mockHeadersMap.set("x-zitadel-auth-token", makeJweShapedToken());
    mockHeadersMap.set("x-zitadel-request-url", "https://app.example.com/login");
    const { ensureUnauthenticated } = await importAuthModule();
    expect(
      await thrown(() => ensureUnauthenticated({ ...OPTIONS, pageUrl: "/login?flow=abc" })),
    ).toBeUndefined();
  });
});

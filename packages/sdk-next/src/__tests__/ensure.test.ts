import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";

const ISSUER = "http://issuer.test";
const PROJECT = "proj-1";
const OPTIONS = { url: ISSUER, projectId: PROJECT };

const requestHeaders = new Map<string, string>();

vi.mock("next/headers", () => ({
  headers: vi.fn(() =>
    Promise.resolve({
      get: (name: string) => requestHeaders.get(name) ?? null,
    }),
  ),
}));

function sessionToken(): string {
  const header = Buffer.from(JSON.stringify({ alg: "A256GCMKW", enc: "A256GCM" })).toString(
    "base64url",
  );
  return `${header}.enckey.iv.ciphertext.tag`;
}

async function importAuth() {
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
  requestHeaders.clear();
  vi.resetModules();
});

afterEach(() => {
  vi.unstubAllEnvs();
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
    requestHeaders.set("x-zitadel-auth-token", sessionToken());
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/reports");
    const { ensureAuthenticated } = await importAuth();
    expect(await ensureAuthenticated(OPTIONS)).toMatchObject({
      isAuthenticated: true,
      session: { userId: "user-1" },
    });
  });

  it("redirects a signed-out visitor to the login page with next", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/reports?tab=open");
    const { ensureAuthenticated } = await importAuth();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      digest: expect.stringContaining("/login?next=%2Freports%3Ftab%3Dopen"),
    });
  });

  it("defaults to the loginPath of the middleware", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/reports");
    requestHeaders.set("x-zitadel-ensure-login-path", "/sign-in");
    const { ensureAuthenticated } = await importAuth();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      digest: expect.stringContaining("/sign-in?next=%2Freports"),
    });
  });

  it("reads a percent-encoded loginPath of the middleware", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/reports");
    requestHeaders.set("x-zitadel-ensure-login-path", encodeURI("/登录"));
    const { ensureAuthenticated } = await importAuth();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      digest: expect.stringContaining(encodeURI("/登录")),
    });
  });

  it("puts the pageUrl option in next instead of the request URL", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuth();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, pageUrl: "/reports?tab=open" })),
    ).toMatchObject({
      digest: expect.stringContaining("/login?next=%2Freports%3Ftab%3Dopen"),
    });
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/reports");
    const { ensureAuthenticated } = await importAuth();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, loginPath: "/登录" })),
    ).toMatchObject({
      digest: expect.stringContaining("/%E7%99%BB%E5%BD%95?next=%2Freports"),
    });
  });

  it("puts a pageUrl with non-Latin characters in next", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuth();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, pageUrl: "/报告?标签=打开" })),
    ).toMatchObject({
      digest: expect.stringContaining(
        "/login?next=%2F%25E6%258A%25A5%25E5%2591%258A%3F%25E6%25A0%2587%25E7%25AD%25BE%3D%25E6%2589%2593%25E5%25BC%2580",
      ),
    });
  });

  it("refuses a pageUrl that is not an http or https URL", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuth();
    expect(
      await thrown(() => ensureAuthenticated({ ...OPTIONS, pageUrl: "javascript:alert(1)" })),
    ).toMatchObject({
      message: expect.stringContaining("pageUrl must be"),
    });
  });

  it("throws when the middleware did not run on the route", async () => {
    const { ensureAuthenticated } = await importAuth();
    expect(await thrown(() => ensureAuthenticated(OPTIONS))).toMatchObject({
      code: "E_ZITADEL_ENSURE_REQUEST_URL_MISSING",
    });
  });

  it("uses only the path and query of the pageUrl option", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/_serverFn/abc");
    const { ensureAuthenticated } = await importAuth();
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
    requestHeaders.set("x-zitadel-auth-token", sessionToken());
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/reports");
    const { ensureAuthenticated } = await importAuth();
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
    requestHeaders.set("x-zitadel-auth-token", sessionToken());
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/login");
    const { ensureUnauthenticated } = await importAuth();
    expect(
      await thrown(() => ensureUnauthenticated({ ...OPTIONS, redirectTo: "/home" })),
    ).toMatchObject({
      digest: expect.stringContaining("/home"),
    });
  });

  it("leaves a signed-out visitor on the page", async () => {
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/login");
    const { ensureUnauthenticated } = await importAuth();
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
    requestHeaders.set("x-zitadel-auth-token", sessionToken());
    requestHeaders.set("x-zitadel-request-url", "https://app.example.com/login");
    const { ensureUnauthenticated } = await importAuth();
    expect(
      await thrown(() => ensureUnauthenticated({ ...OPTIONS, pageUrl: "/login?flow=abc" })),
    ).toBeUndefined();
  });
});

import type { APIContext } from "astro";
import { describe, expect, it } from "vitest";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";

import { ensureAuthenticated, ensureUnauthenticated } from "../middleware";

const SIGNED_IN: ZitadelAuthResult = {
  isAuthenticated: true,
  session: {
    userId: "user-1",
    identifier: "ada@example.com",
    identifierProperty: "email",
    display: "Ada",
    token: "token",
  },
};
const SIGNED_OUT: ZitadelAuthResult = { isAuthenticated: false, session: null };

function requestEvent(
  path: string,
  auth: ZitadelAuthResult,
  undecided = false,
  isPrerendered = false,
  zitadelLoginPath?: string,
): Pick<APIContext, "locals" | "url" | "isPrerendered"> {
  return {
    url: new URL(`https://app.example.com${path}`),
    isPrerendered,
    locals: { zitadelAuth: auth, zitadelUndecided: undecided, zitadelLoginPath },
  } as unknown as Pick<APIContext, "locals" | "url" | "isPrerendered">;
}

function redirectOf(result: unknown): Response {
  return (result as { redirect: Response }).redirect;
}

describe("ensureAuthenticated", () => {
  it("refuses a prerendered page", () => {
    expect(() => {
      return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, false, true));
    }).toThrow("prerendered");
  });

  it("returns the state of a signed-in visitor", () => {
    expect(ensureAuthenticated(requestEvent("/reports", SIGNED_IN))).toEqual(SIGNED_IN);
  });

  it("redirects a signed-out visitor to the login page with next", () => {
    const response = redirectOf(ensureAuthenticated(requestEvent("/reports?tab=open", SIGNED_OUT)));
    expect(response.status).toBe(303);
    expect(response.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("defaults to the loginPath of the middleware", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, false, false, "/sign-in")),
    );
    expect(response.headers.get("location")).toBe("/sign-in?next=%2Freports");
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/reports?tab=open",
      }),
    );
    expect(response.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/reports", SIGNED_OUT), { loginPath: "/登录" }),
    );
    expect(response.headers.get("location")).toBe("/%E7%99%BB%E5%BD%95?next=%2Freports");
  });

  it("puts a pageUrl with non-Latin characters in next", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/报告?标签=打开",
      }),
    );
    expect(response.headers.get("location")).toBe(
      "/login?next=%2F%25E6%258A%25A5%25E5%2591%258A%3F%25E6%25A0%2587%25E7%25AD%25BE%3D%25E6%2589%2593%25E5%25BC%2580",
    );
  });

  it("refuses a pageUrl that is not an http or https URL", () => {
    expect(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "javascript:alert(1)",
      });
    }).toThrow("pageUrl must be");
  });

  it("throws on a prerendered page", () => {
    expect(() => {
      return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, false, true));
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_PRERENDERED" }));
  });

  it("uses only the path and query of the pageUrl option", () => {
    const response = redirectOf(
      ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "https://other.example/reports?tab=open",
      }),
    );
    expect(response.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("does not redirect when the session could not be judged", () => {
    const response = redirectOf(ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, true)));
    expect(response.status).toBe(503);
  });
});

describe("ensureUnauthenticated", () => {
  it("sends a signed-in visitor to redirectTo", () => {
    const response = redirectOf(
      ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { redirectTo: "/home" }),
    );
    expect(response.status).toBe(303);
    expect(response.headers.get("location")).toBe("/home");
  });

  it("leaves a signed-out visitor on the page", () => {
    expect(ensureUnauthenticated(requestEvent("/login", SIGNED_OUT))).toBeUndefined();
  });

  it("stays when the pageUrl option carries a pending sign-in", () => {
    expect(
      ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { pageUrl: "/login?flow=abc" }),
    ).toBeUndefined();
  });
});

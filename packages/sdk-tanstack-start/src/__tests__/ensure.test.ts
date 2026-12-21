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

function requestContext(
  path: string,
  auth: ZitadelAuthResult,
  undecided = false,
  loginPath?: string,
) {
  return {
    zitadelAuth: auth,
    zitadelUndecided: undecided,
    zitadelLoginPath: loginPath,
    zitadelRequestUrl: `https://app.example.com${path}`,
  };
}

function thrown(run: () => unknown): unknown {
  try {
    run();
  } catch (error) {
    return error;
  }
  return undefined;
}

describe("ensureAuthenticated", () => {
  it("returns the state of a signed-in visitor", () => {
    expect(ensureAuthenticated(requestContext("/reports", SIGNED_IN))).toEqual(SIGNED_IN);
  });

  it("redirects a signed-out visitor to the login page with next", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestContext("/reports?tab=open", SIGNED_OUT));
    }) as Response;
    expect({ status: response.status, location: response.headers.get("location") }).toEqual({
      status: 303,
      location: "/login?next=%2Freports%3Ftab%3Dopen",
    });
  });

  it("defaults to the loginPath of the middleware", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestContext("/reports", SIGNED_OUT, false, "/sign-in"));
    }) as Response;
    expect({ status: response.status, location: response.headers.get("location") }).toEqual({
      status: 303,
      location: "/sign-in?next=%2Freports",
    });
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestContext("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/reports?tab=open",
      });
    }) as Response;
    expect({ status: response.status, location: response.headers.get("location") }).toEqual({
      status: 303,
      location: "/login?next=%2Freports%3Ftab%3Dopen",
    });
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestContext("/reports", SIGNED_OUT), { loginPath: "/登录" });
    }) as Response;
    expect({ status: response.status, location: response.headers.get("location") }).toEqual({
      status: 303,
      location: "/%E7%99%BB%E5%BD%95?next=%2Freports",
    });
  });

  it("puts a pageUrl with non-Latin characters in next", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestContext("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/报告?标签=打开",
      });
    }) as Response;
    expect({ status: response.status, location: response.headers.get("location") }).toEqual({
      status: 303,
      location:
        "/login?next=%2F%25E6%258A%25A5%25E5%2591%258A%3F%25E6%25A0%2587%25E7%25AD%25BE%3D%25E6%2589%2593%25E5%25BC%2580",
    });
  });

  it("refuses a pageUrl that is not an http or https URL", () => {
    expect(() => {
      return ensureAuthenticated(requestContext("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "javascript:alert(1)",
      });
    }).toThrow("pageUrl must be");
  });

  it("throws when the request middleware did not run", () => {
    expect(() => {
      return ensureAuthenticated({
        ...requestContext("/reports", SIGNED_OUT),
        zitadelRequestUrl: undefined,
      });
    }).toThrow(expect.objectContaining({ code: "E_ZITADEL_ENSURE_REQUEST_URL_MISSING" }));
  });

  it("uses only the path and query of the pageUrl option", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestContext("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "https://other.example/reports?tab=open",
      });
    }) as Response;
    expect({ status: response.status, location: response.headers.get("location") }).toEqual({
      status: 303,
      location: "/login?next=%2Freports%3Ftab%3Dopen",
    });
  });

  it("does not redirect when the session could not be judged", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestContext("/reports", SIGNED_OUT, true));
    }) as Response;
    expect(response.status).toBe(503);
  });
});

describe("ensureUnauthenticated", () => {
  it("sends a signed-in visitor to redirectTo", () => {
    const response = thrown(() => {
      ensureUnauthenticated(requestContext("/login", SIGNED_IN), { redirectTo: "/home" });
    }) as Response;
    expect({ status: response.status, location: response.headers.get("location") }).toEqual({
      status: 303,
      location: "/home",
    });
  });

  it("leaves a signed-out visitor on the page", () => {
    expect(
      thrown(() => {
        ensureUnauthenticated(requestContext("/login", SIGNED_OUT));
      }),
    ).toBeUndefined();
  });

  it("stays when the pageUrl option carries a pending sign-in", () => {
    expect(
      thrown(() => {
        ensureUnauthenticated(requestContext("/login", SIGNED_IN), { pageUrl: "/login?flow=abc" });
      }),
    ).toBeUndefined();
  });
});

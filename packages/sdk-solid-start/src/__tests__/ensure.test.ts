import { describe, expect, it } from "vitest";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";

import type { ZitadelSolidFetchEvent } from "../middleware";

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
  loginPath?: string,
): ZitadelSolidFetchEvent {
  return {
    request: new Request(`https://app.example.com${path}`),
    locals: { zitadelAuth: auth, zitadelUndecided: undecided, zitadelLoginPath: loginPath },
  };
}

function thrownResponse(run: () => unknown): Response | undefined {
  try {
    run();
  } catch (error) {
    return error instanceof Response ? error : undefined;
  }
  return undefined;
}

describe("ensureAuthenticated", () => {
  it("returns the state of a signed-in visitor", () => {
    expect(ensureAuthenticated(requestEvent("/reports", SIGNED_IN))).toEqual(SIGNED_IN);
  });

  it("redirects a signed-out visitor to the login page with next", () => {
    const response = thrownResponse(() => {
      return ensureAuthenticated(requestEvent("/reports?tab=open", SIGNED_OUT));
    });
    expect(response?.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("defaults to the loginPath of the middleware", () => {
    const response = thrownResponse(() => {
      return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, false, "/sign-in"));
    });
    expect(response?.headers.get("location")).toBe("/sign-in?next=%2Freports");
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    const response = thrownResponse(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/reports?tab=open",
      });
    });
    expect(response?.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("uses only the path and query of the pageUrl option", () => {
    const response = thrownResponse(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "https://other.example/reports?tab=open",
      });
    });
    expect(response?.headers.get("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("does not redirect when the session could not be judged", () => {
    const response = thrownResponse(() => {
      return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, true));
    });
    expect(response?.status).toBe(503);
  });
});

describe("ensureUnauthenticated", () => {
  it("sends a signed-in visitor to redirectTo", () => {
    const response = thrownResponse(() => {
      ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { redirectTo: "/home" });
    });
    expect(response?.headers.get("location")).toBe("/home");
  });

  it("leaves a signed-out visitor on the page", () => {
    expect(
      thrownResponse(() => {
        ensureUnauthenticated(requestEvent("/login", SIGNED_OUT));
      }),
    ).toBeUndefined();
  });

  it("stays when the pageUrl option carries a pending sign-in", () => {
    expect(
      thrownResponse(() => {
        ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { pageUrl: "/login?flow=abc" });
      }),
    ).toBeUndefined();
  });
});

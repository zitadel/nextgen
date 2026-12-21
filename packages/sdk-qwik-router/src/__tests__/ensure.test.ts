import { describe, expect, it } from "vitest";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";

import { ensureAuthenticated, ensureUnauthenticated } from "../request-handler";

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
) {
  return {
    url: new URL(`https://app.example.com${path}`),
    sharedMap: new Map<string, unknown>([
      ["zitadelAuth", auth],
      ["zitadelUndecided", undecided],
      ["zitadelLoginPath", loginPath],
    ]),
    redirect: (status: number, location: string) => ({ status, location }),
    error: (status: number, message: string) => ({ status, message }),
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
    expect(ensureAuthenticated(requestEvent("/reports", SIGNED_IN))).toEqual(SIGNED_IN);
  });

  it("redirects a signed-out visitor to the login page with next", () => {
    expect(
      thrown(() => {
        return ensureAuthenticated(requestEvent("/reports?tab=open", SIGNED_OUT));
      }),
    ).toMatchObject({ status: 303, location: "/login?next=%2Freports%3Ftab%3Dopen" });
  });

  it("defaults to the loginPath of the middleware", () => {
    expect(
      thrown(() => {
        return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, false, "/sign-in"));
      }),
    ).toMatchObject({ status: 303, location: "/sign-in?next=%2Freports" });
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    expect(
      thrown(() => {
        return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
          pageUrl: "/reports?tab=open",
        });
      }),
    ).toMatchObject({ status: 303, location: "/login?next=%2Freports%3Ftab%3Dopen" });
  });

  it("uses only the path and query of the pageUrl option", () => {
    expect(
      thrown(() => {
        return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
          pageUrl: "https://other.example/reports?tab=open",
        });
      }),
    ).toMatchObject({ status: 303, location: "/login?next=%2Freports%3Ftab%3Dopen" });
  });

  it("does not redirect when the session could not be judged", () => {
    expect(
      thrown(() => {
        return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, true));
      }),
    ).toMatchObject({ status: 503 });
  });
});

describe("ensureUnauthenticated", () => {
  it("sends a signed-in visitor to redirectTo", () => {
    expect(
      thrown(() => {
        ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { redirectTo: "/home" });
      }),
    ).toMatchObject({ status: 303, location: "/home" });
  });

  it("leaves a signed-out visitor on the page", () => {
    expect(
      thrown(() => {
        ensureUnauthenticated(requestEvent("/login", SIGNED_OUT));
      }),
    ).toBeUndefined();
  });

  it("stays when the pageUrl option carries a pending sign-in", () => {
    expect(
      thrown(() => {
        ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { pageUrl: "/login?flow=abc" });
      }),
    ).toBeUndefined();
  });
});

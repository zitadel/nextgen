import { describe, expect, it } from "vitest";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";
import { RequestContext } from "remix/router";

import {
  AUTH_KEY,
  ensureAuthenticated,
  ensureUnauthenticated,
  LOGIN_PATH_KEY,
  UNDECIDED_KEY,
} from "../middleware";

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

function requestEvent(path: string, auth: ZitadelAuthResult, undecided = false): RequestContext {
  const event = new RequestContext(new Request(`https://app.example.com${path}`));
  event.set(AUTH_KEY, auth);
  event.set(UNDECIDED_KEY, undecided);
  return event;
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
    const response = thrown(() => {
      return ensureAuthenticated(requestEvent("/reports?tab=open", SIGNED_OUT));
    });

    expect(response).toBeInstanceOf(Response);
    expect((response as Response).status).toBe(303);
    expect((response as Response).headers.get("location")).toBe(
      "/login?next=%2Freports%3Ftab%3Dopen",
    );
  });

  it("defaults to the loginPath of the middleware", () => {
    const event = requestEvent("/reports", SIGNED_OUT);
    event.set(LOGIN_PATH_KEY, "/sign-in");
    const response = thrown(() => {
      return ensureAuthenticated(event);
    });

    expect((response as Response).headers.get("location")).toBe("/sign-in?next=%2Freports");
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/reports?tab=open",
      });
    });

    expect(response).toBeInstanceOf(Response);
    expect((response as Response).headers.get("location")).toBe(
      "/login?next=%2Freports%3Ftab%3Dopen",
    );
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT), { loginPath: "/登录" });
    });

    expect(response).toBeInstanceOf(Response);
    expect((response as Response).headers.get("location")).toBe(
      "/%E7%99%BB%E5%BD%95?next=%2Freports",
    );
  });

  it("puts a pageUrl with non-Latin characters in next", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "/报告?标签=打开",
      });
    });

    expect(response).toBeInstanceOf(Response);
    expect((response as Response).headers.get("location")).toBe(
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

  it("uses only the path and query of the pageUrl option", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestEvent("/_serverFn/abc", SIGNED_OUT), {
        pageUrl: "https://other.example/reports?tab=open",
      });
    });

    expect(response).toBeInstanceOf(Response);
    expect((response as Response).headers.get("location")).toBe(
      "/login?next=%2Freports%3Ftab%3Dopen",
    );
  });

  it("does not redirect when the session could not be judged", () => {
    const response = thrown(() => {
      return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, true));
    });

    expect(response).toBeInstanceOf(Response);
    expect((response as Response).status).toBe(503);
  });
});

describe("ensureUnauthenticated", () => {
  it("sends a signed-in visitor to redirectTo", () => {
    const response = thrown(() => {
      ensureUnauthenticated(requestEvent("/login", SIGNED_IN), { redirectTo: "/home" });
    });

    expect(response).toBeInstanceOf(Response);
    expect((response as Response).status).toBe(303);
    expect((response as Response).headers.get("location")).toBe("/home");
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

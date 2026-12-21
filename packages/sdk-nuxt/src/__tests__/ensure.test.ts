import { IncomingMessage, ServerResponse } from "node:http";
import { Socket } from "node:net";
import { createEvent, type H3Event } from "h3";
import { describe, expect, it } from "vitest";

import type { ZitadelAuthResult } from "@zitadel/sdk-core/middleware";

import { ensureAuthenticated, ensureUnauthenticated } from "../runtime/server/middleware";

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

function requestEvent(path: string, auth: ZitadelAuthResult, undecided = false): H3Event {
  const req = new IncomingMessage(new Socket());
  req.url = path;
  req.headers = { host: "app.example.com" };
  const event = createEvent(req, new ServerResponse(req));
  event.context.zitadelAuth = auth;
  event.context.zitadelUndecided = undecided;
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
    const event = requestEvent("/reports?tab=open", SIGNED_OUT);
    thrown(() => {
      return ensureAuthenticated(event);
    });
    expect(event.node.res.getHeader("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("defaults to the loginPath of the middleware", () => {
    const event = requestEvent("/reports", SIGNED_OUT);
    event.context.zitadelLoginPath = "/sign-in";
    thrown(() => {
      return ensureAuthenticated(event);
    });
    expect(event.node.res.getHeader("location")).toBe("/sign-in?next=%2Freports");
  });

  it("puts the pageUrl option in next instead of the request URL", () => {
    const event = requestEvent("/_serverFn/abc", SIGNED_OUT);
    thrown(() => {
      return ensureAuthenticated(event, { pageUrl: "/reports?tab=open" });
    });
    expect(event.node.res.getHeader("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("sends a signed-out visitor to a loginPath with non-Latin characters", () => {
    const event = requestEvent("/reports", SIGNED_OUT);
    thrown(() => {
      return ensureAuthenticated(event, { loginPath: "/登录" });
    });
    expect(event.node.res.getHeader("location")).toBe("/%E7%99%BB%E5%BD%95?next=%2Freports");
  });

  it("puts a pageUrl with non-Latin characters in next", () => {
    const event = requestEvent("/_serverFn/abc", SIGNED_OUT);
    thrown(() => {
      return ensureAuthenticated(event, { pageUrl: "/报告?标签=打开" });
    });
    expect(event.node.res.getHeader("location")).toBe(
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
    const event = requestEvent("/_serverFn/abc", SIGNED_OUT);
    thrown(() => {
      return ensureAuthenticated(event, { pageUrl: "https://other.example/reports?tab=open" });
    });
    expect(event.node.res.getHeader("location")).toBe("/login?next=%2Freports%3Ftab%3Dopen");
  });

  it("does not redirect when the session could not be judged", () => {
    expect(
      thrown(() => {
        return ensureAuthenticated(requestEvent("/reports", SIGNED_OUT, true));
      }),
    ).toMatchObject({ statusCode: 503 });
  });
});

describe("ensureUnauthenticated", () => {
  it("sends a signed-in visitor to redirectTo", () => {
    const event = requestEvent("/login", SIGNED_IN);
    thrown(() => {
      ensureUnauthenticated(event, { redirectTo: "/home" });
    });
    expect(event.node.res.getHeader("location")).toBe("/home");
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

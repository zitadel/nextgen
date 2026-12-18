import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/api/config";
import { HttpResponse, http } from "msw";
import { describe, expect, vi } from "vitest";

import {
  guardRoute,
  hasPendingSignIn,
  rereadsHeldAnswer,
  signedInVerdict,
  sessionStore,
  signedOutVerdict,
} from "../../session.js";

const PROJECT_ID = "core-guards";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

/**
 * Makes the page's session store hold the answer for `session`.
 *
 * @param session - The session the mock answers, or `null` for a signed-out visitor.
 */
async function answeredWith(session: typeof SIGNED_IN | null): Promise<void> {
  applySession(session);
  await sessionStore().refresh();
}

describe("hasPendingSignIn()", () => {
  it.each([
    ["auth_request in a query", ["auth_request=1"], true],
    ["flow in a later query", ["a=1", "flow=abc"], true],
    ["no pending parameter", ["a=1", "b=2"], false],
    ["no query", [], false],
  ])("answers %s", (_name, queries, expected) => {
    expect(hasPendingSignIn(...queries.map((query) => new URLSearchParams(query)))).toBe(expected);
  });
});

describe("signedInVerdict()", () => {
  it.each([
    ["a signed-in user", { status: "authenticated", error: null }, "open"],
    ["a signed-in user whose refresh failed", { status: "authenticated", error: {} }, "open"],
    ["a signed-out visitor", { status: "unauthenticated", error: null }, "sign_in"],
    ["a signed-out visitor whose read failed", { status: "unauthenticated", error: {} }, "unknown"],
    ["no answer yet", { status: "loading", error: null }, "unknown"],
    ["a failed first read", { status: "error", error: {} }, "unknown"],
  ])("decides %s", (_name, snapshot, expected) => {
    expect(signedInVerdict(snapshot as Parameters<typeof signedInVerdict>[0])).toBe(expected);
  });
});

describe("signedOutVerdict()", () => {
  it.each([
    ["a signed-in user", { status: "authenticated", error: null }, "leave"],
    ["a signed-in user whose refresh failed", { status: "authenticated", error: {} }, "open"],
    ["a signed-out visitor", { status: "unauthenticated", error: null }, "open"],
    ["a failed first read", { status: "error", error: {} }, "open"],
  ])("decides %s", (_name, snapshot, expected) => {
    expect(signedOutVerdict(snapshot as Parameters<typeof signedOutVerdict>[0])).toBe(expected);
  });
});

describe("rereadsHeldAnswer()", () => {
  it.each([
    ["signedIn", "unauthenticated", false, true],
    ["signedIn", "unauthenticated", true, false],
    ["signedIn", "authenticated", false, false],
    ["signedOut", "authenticated", true, true],
    ["signedOut", "unauthenticated", false, true],
    ["signedOut", "unauthenticated", true, false],
  ] as const)(
    "%s guard with a held %s answer, signed out before %s: %s",
    (guard, status, before, expected) => {
      expect(rereadsHeldAnswer(guard, status, before)).toBe(expected);
    },
  );
});

/*
 * The page's store keeps its first answer for the whole file, so the cases of a session that was
 * never answered come first, and the case that recovers from them follows.
 */
describe("guardRoute() while no read has succeeded", () => {
  it("signedIn does not redirect and throws", async ({ worker }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_SESSION_UNKNOWN",
      message: expect.stringMatching(/could not tell whether a user is signed in/),
    });
  });

  it("signedOut opens the page", async ({ worker }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
      action: "open",
    });
  });

  it("signedIn reads once more, so a cached failure does not lock the user out", async ({
    worker,
  }) => {
    worker.use(
      http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 }), { once: true }),
    );
    await sessionStore().refresh();
    expect(sessionStore().getSnapshot().error).not.toBeNull();
    applySession(SIGNED_IN);

    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).resolves.toEqual({
      action: "open",
    });
  });
});

describe("guardRoute() with a kept answer and reads that fail", () => {
  it("signedIn does not redirect while the reads keep failing", async ({ worker }) => {
    await answeredWith(null);
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_SESSION_UNKNOWN",
    });
  });

  it("signedIn keeps the route open for a visitor who was signed in", async ({ worker }) => {
    await answeredWith(SIGNED_IN);
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).resolves.toEqual({
      action: "open",
    });
  });

  it("signedOut keeps the page reachable", async ({ worker }) => {
    await answeredWith(null);
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
      action: "open",
    });
  });
});

describe("guardRoute() for signedIn", () => {
  it("opens for a signed-in visitor", async () => {
    await answeredWith(SIGNED_IN);

    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).resolves.toEqual({
      action: "open",
    });
  });

  it("redirects a signed-out visitor to /login with the page in next", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/profile?tab=keys" }),
    ).resolves.toEqual({ action: "redirect", to: "/login?next=%2Fprofile%3Ftab%3Dkeys" });
  });

  it("keeps the fragment of the page in next", async () => {
    await answeredWith(null);

    await expect(guardRoute("signedIn", { options: {}, url: "/profile#keys" })).resolves.toEqual({
      action: "redirect",
      to: "/login?next=%2Fprofile%23keys",
    });
  });

  it("puts the base path in next", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/app/profile?tab=keys" }),
    ).resolves.toEqual({
      action: "redirect",
      to: "/login?next=%2Fapp%2Fprofile%3Ftab%3Dkeys",
    });
  });

  it("uses loginPath and merges next into its query", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: { loginPath: "/sign-in?theme=dark" }, url: "/profile" }),
    ).resolves.toEqual({ action: "redirect", to: "/sign-in?theme=dark&next=%2Fprofile" });
  });

  it.each(["//evil.example/profile", "https://evil.example/profile"])(
    "drops a next that is not a path on the app's origin: %s",
    async (url) => {
      await answeredWith(null);

      await expect(guardRoute("signedIn", { options: {}, url })).resolves.toEqual({
        action: "redirect",
        to: "/login",
      });
    },
  );

  it("reads again instead of trusting a kept signed-out answer", async () => {
    await answeredWith(null);
    applySession(SIGNED_IN);

    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).resolves.toEqual({
      action: "open",
    });
  });

  it.each(["/login", "/login?next=%2Fprofile", "/login#top"])(
    "throws when the sign-in route is behind the guard: %s",
    async (url) => {
      await answeredWith(null);

      await expect(guardRoute("signedIn", { options: {}, url })).rejects.toMatchObject({
        code: "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD",
        message: expect.stringMatching(/so the sign-in route is behind this guard/),
      });
    },
  );

  it("throws when its own redirect comes back behind a base path", async () => {
    await answeredWith(null);
    await guardRoute("signedIn", { options: {}, url: "/app/profile" });

    await expect(
      guardRoute("signedIn", { options: {}, url: "/app/login?next=%2Fapp%2Fprofile" }),
    ).rejects.toMatchObject({ code: "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD" });
  });

  it("throws for hash routing", async () => {
    await answeredWith(null);

    await expect(guardRoute("signedIn", { options: {}, url: "#/profile" })).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_HASH_ROUTING",
      message: expect.stringMatching(/does not support hash routing/),
    });
  });
});

describe("guardRoute() for signedOut", () => {
  it("opens for a signed-out visitor", async () => {
    await answeredWith(null);

    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
      action: "open",
    });
  });

  it("redirects a signed-in visitor to / by default", async () => {
    await answeredWith(SIGNED_IN);

    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
      action: "redirect",
      to: "/",
    });
  });

  it("redirects a signed-in visitor to redirectTo", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "/profile" }, url: "/login?next=%2Fa" }),
    ).resolves.toEqual({ action: "redirect", to: "/profile" });
  });

  it.each(["auth_request=abc", "flow=abc"])(
    "opens for a signed-in visitor whose URL carries %s",
    async (query) => {
      await answeredWith(SIGNED_IN);

      await expect(
        guardRoute("signedOut", { options: {}, url: `/login?${query}` }),
      ).resolves.toEqual({ action: "open" });
    },
  );

  it("opens when the session ended since the kept answer", async () => {
    await answeredWith(SIGNED_IN);
    applySession(null);

    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
      action: "open",
    });
  });

  it("opens the page it would redirect to", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "/profile" }, url: "/profile" }),
    ).resolves.toEqual({ action: "open" });
  });

  it("opens when its redirect comes back to it behind a base path", async () => {
    await answeredWith(SIGNED_IN);
    await guardRoute("signedOut", { options: { redirectTo: "/home" }, url: "/app/login" });

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "/home" }, url: "/app/home" }),
    ).resolves.toEqual({ action: "open" });
  });
});

describe("guardRoute() for a redirect that leads to another guard", () => {
  it("signedOut lets the guard of the page it led to decide with its own options", async () => {
    await answeredWith(SIGNED_IN);
    await guardRoute("signedOut", { options: { redirectTo: "/home" }, url: "/login" });

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "/dashboard" }, url: "/home" }),
    ).resolves.toEqual({ action: "redirect", to: "/dashboard" });
  });
});

describe("guardRoute() for a redirect nobody followed", () => {
  it("signedOut reads again for a later visit instead of trusting the old redirect", async () => {
    await answeredWith(SIGNED_IN);
    await guardRoute("signedOut", { options: {}, url: "/login" });
    vi.useFakeTimers({ toFake: ["Date"], now: Date.now() + 5000 });

    try {
      await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
        action: "redirect",
        to: "/",
      });
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("guardRoute() with a loginPath or redirectTo that is not a router path", () => {
  it.each(["https://auth.example/login", "//auth.example/login", "login"])(
    "signedIn refuses loginPath %s",
    async (loginPath) => {
      await answeredWith(null);

      await expect(
        guardRoute("signedIn", { options: { loginPath }, url: "/profile" }),
      ).rejects.toMatchObject({ code: "E_ZITADEL_NAVIGATION_REFUSED" });
    },
  );

  it("signedOut refuses a redirectTo that is a full URL", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "https://evil.example/" }, url: "/login" }),
    ).rejects.toMatchObject({ code: "E_ZITADEL_NAVIGATION_REFUSED" });
  });

  it("signedOut remembers a redirect behind a hash URL", async () => {
    await answeredWith(SIGNED_IN);
    await guardRoute("signedOut", { options: { redirectTo: "/home" }, url: "#/login" });

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "/home" }, url: "#/home" }),
    ).resolves.toEqual({ action: "open" });
  });
});

describe("guardRoute() for the root path under a base path", () => {
  it("signedOut opens the bare base path its redirect to / led to", async () => {
    await answeredWith(SIGNED_IN);
    await expect(guardRoute("signedOut", { options: {}, url: "/app/login" })).resolves.toEqual({
      action: "redirect",
      to: "/",
    });

    await expect(guardRoute("signedOut", { options: {}, url: "/app" })).resolves.toEqual({
      action: "open",
    });
  });

  it("signedOut reads auth_request from the fragment of a hash URL", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: {}, url: "#/login?auth_request=abc" }),
    ).resolves.toEqual({ action: "open" });
  });
});

describe("guardRoute() after a redirect that read a signed-out answer", () => {
  it("signedOut does not read again on the page the redirect led to", async () => {
    await answeredWith(null);
    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).resolves.toMatchObject({
      action: "redirect",
    });
    applySession(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: {}, url: "/login?next=%2Fprofile" }),
    ).resolves.toEqual({
      action: "open",
    });
  });

  it("signedOut reads again when no redirect led to the page", async () => {
    await answeredWith(null);
    applySession(SIGNED_IN);

    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
      action: "redirect",
      to: "/",
    });
  });
});

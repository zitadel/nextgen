import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/api/config";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import {
  guardRoute,
  hasPendingSignIn,
  rereadsHeldAnswer,
  signedInVerdict,
  sessionStore,
  signedOutVerdict,
  type ZitadelSignedInOptions,
} from "../../session.js";

const DOT_SEGMENT_PATHS: [string, string, string][] = [
  ["a parent segment that stays a path", "/a/../dashboard", "/dashboard"],
];

const HOSTILE_PATHS: [string, string][] = [
  ["a protocol-relative URL", "//evil.example"],
  ["a backslash after the slash", "/\\evil.example"],
  ["a tab between the slashes", "/\t/evil.example"],
  ["a dot segment that collapses to two slashes", "/.//evil.example"],
  ["an absolute URL on another origin", "https://evil.example/dashboard"],
];

/**
 * Sign-in options that are refused, as `[name, options]`. A value that starts with `secret-` must
 * not reach the error message.
 */
const REFUSED_OPTIONS: [string, ZitadelSignedInOptions][] = [
  ["an account name of 255 characters", { accountName: `secret-${"a".repeat(248)}` }],
  ["an account name with a control character", { accountName: "secret-ada\n" }],
  ["a team id of 129 characters", { teamId: `secret-${"t".repeat(122)}` }],
];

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
    ["a signed-in purpose in a query", ["flow_purpose=reauth"], true],
    ["a signed-in purpose in a later query", ["a=1", "flow_purpose=reauth"], true],
    ["an unknown purpose in a query", ["flow_purpose=foo"], false],
    ["the login purpose in a query", ["flow_purpose=login"], false],
    ["no pending parameter", ["a=1", "b=2"], false],
    ["no query", [], false],
  ])("answers %s", (_name, queries, expected) => {
    expect(hasPendingSignIn(...queries.map((query) => new URLSearchParams(query)))).toBe(expected);
  });

  it("skips a missing query", () => {
    expect(hasPendingSignIn(undefined, new URLSearchParams("flow=abc"))).toBe(true);
    expect(hasPendingSignIn(undefined)).toBe(false);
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

  it("puts the sign-in options on the redirect, the same URL signIn() builds", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", {
        options: { accountName: "ada@example.com", flowPurpose: "register", teamId: "team-1" },
        url: "/profile",
      }),
    ).resolves.toMatchObject({
      action: "redirect",
      to: "/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1&next=%2Fprofile",
    });
  });

  it.each(REFUSED_OPTIONS)("refuses %s without echoing it", async (_name, options) => {
    await answeredWith(null);

    await expect(guardRoute("signedIn", { options, url: "/profile" })).rejects.toMatchObject({
      code: "E_ZITADEL_NAVIGATION_REFUSED",
      message: expect.not.stringMatching(/secret-/),
    });
  });

  it("opens the page for a signed-in visitor even when an option is not acceptable", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedIn", {
        options: { accountName: "ada\n", teamId: "t".repeat(129) },
        url: "/profile",
      }),
    ).resolves.toMatchObject({ action: "open" });
  });

  it("redirects a signed-out visitor to /login with the page in next", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/profile?tab=keys" }),
    ).resolves.toMatchObject({ action: "redirect", to: "/login?next=%2Fprofile%3Ftab%3Dkeys" });
  });

  it("keeps the fragment of the page in next", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/profile#keys" }),
    ).resolves.toMatchObject({
      action: "redirect",
      to: "/login?next=%2Fprofile%23keys",
    });
  });

  it("puts the base path in next", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/app/profile?tab=keys" }),
    ).resolves.toMatchObject({
      action: "redirect",
      to: "/login?next=%2Fapp%2Fprofile%3Ftab%3Dkeys",
    });
  });

  it("uses loginPath and merges next into its query", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: { loginPath: "/sign-in?theme=dark" }, url: "/profile" }),
    ).resolves.toMatchObject({ action: "redirect", to: "/sign-in?theme=dark&next=%2Fprofile" });
  });

  it.each(["//evil.example/profile", "https://evil.example/profile"])(
    "drops a next that is not a path on the app's origin: %s",
    async (url) => {
      await answeredWith(null);

      await expect(guardRoute("signedIn", { options: {}, url })).resolves.toMatchObject({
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

  it("names the page by its path in the behind-guard message, never by its query", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/login?account_name=ada%40example.com#top" }),
    ).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD",
      message: expect.not.stringMatching(/ada|account_name/),
    });
  });

  it("throws for hash routing", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/profile", hashRouting: true }),
    ).rejects.toMatchObject({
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

    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toMatchObject({
      action: "redirect",
      to: "/",
    });
  });

  it("redirects a signed-in visitor to redirectTo", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "/profile" }, url: "/login?next=%2Fa" }),
    ).resolves.toMatchObject({ action: "redirect", to: "/profile" });
  });

  it.each(["auth_request=abc", "flow=abc", "flow_purpose=reauth"])(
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
});

describe("guardRoute() after a redirect of the same chain", () => {
  const chain = { guards: new Set(["signedIn:/login", "signedOut:/"]), signedOut: false };

  it("signedIn throws instead of redirecting a second time", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/dashboard", chain }),
    ).rejects.toMatchObject({ code: "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD" });
  });

  it("signedOut opens instead of redirecting a second time", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: {}, url: "/register", chain }),
    ).resolves.toEqual({ action: "open" });
  });

  it("adds the guard to the chain it redirects with", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", { options: { redirectTo: "/a" }, url: "/login", chain }),
    ).resolves.toMatchObject({
      chain: { guards: new Set([...chain.guards, "signedOut:/a"]), signedOut: false },
    });
  });
});

describe("guardRoute() with a loginPath or redirectTo that is not a router path", () => {
  it.each(HOSTILE_PATHS)(
    "signedIn refuses the shared hostile loginPath for %s",
    async (_name, loginPath) => {
      await answeredWith(null);

      await expect(
        guardRoute("signedIn", { options: { loginPath }, url: "/profile" }),
      ).rejects.toMatchObject({ code: "E_ZITADEL_NAVIGATION_REFUSED" });
    },
  );

  it.each(DOT_SEGMENT_PATHS)("signedIn refuses a loginPath with %s", async (_name, loginPath) => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: { loginPath }, url: "/profile" }),
    ).rejects.toMatchObject({ code: "E_ZITADEL_NAVIGATION_REFUSED" });
  });

  it.each(HOSTILE_PATHS)(
    "signedOut refuses the shared hostile redirectTo for %s",
    async (_name, redirectTo) => {
      await answeredWith(SIGNED_IN);

      await expect(
        guardRoute("signedOut", { options: { redirectTo }, url: "/login" }),
      ).rejects.toMatchObject({ code: "E_ZITADEL_NAVIGATION_REFUSED" });
    },
  );
});

describe("guardRoute() under hash routing", () => {
  it("signedOut reads auth_request from the page's query", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      guardRoute("signedOut", {
        options: {},
        url: "/login",
        hashRouting: true,
        pageQuery: new URLSearchParams("auth_request=abc"),
      }),
    ).resolves.toEqual({ action: "open" });
  });
});

describe("guardRoute() and the page to return to", () => {
  it("leaves an earlier next out of the new one", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/profile?next=%2Fx&tab=1" }),
    ).resolves.toMatchObject({ to: "/login?next=%2Fprofile%3Ftab%3D1" });
  });

  it("takes next from href, which has the base path", async () => {
    await answeredWith(null);

    await expect(
      guardRoute("signedIn", { options: {}, url: "/profile", href: "/app/profile" }),
    ).resolves.toMatchObject({ to: "/login?next=%2Fapp%2Fprofile" });
  });
});

describe("guardRoute() after a redirect that read a signed-out answer", () => {
  it("signedOut does not read again", async () => {
    await answeredWith(null);
    applySession(SIGNED_IN);

    await expect(
      guardRoute("signedOut", {
        options: {},
        url: "/login",
        chain: { guards: new Set(["signedIn:/login"]), signedOut: true },
      }),
    ).resolves.toEqual({ action: "open" });
  });
});

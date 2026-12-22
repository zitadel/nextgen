import {
  sessionStore,
  type ZitadelSignedInOptions,
  type ZitadelSignedOutOptions,
} from "@zitadel/sdk-core/session";
import { describe, expect, type TestAPI } from "vitest";

/**
 * A route of the app a case visits, which each SDK builds with its own router.
 */
export interface GuardedRoute {
  /**
   * The path, or `*` for a route that matches every other path.
   */
  readonly path: string;

  /**
   * Guards the route with `signedIn()`.
   */
  readonly signedIn?: ZitadelSignedInOptions;

  /**
   * Guards the route with `signedOut()`.
   */
  readonly signedOut?: ZitadelSignedOutOptions;

  /**
   * Redirects the route by the router's own means, without a guard.
   */
  readonly redirectTo?: string;
}

/**
 * Where a visit ended.
 */
export interface GuardedVisit {
  /**
   * The path the router shows, without its base path.
   */
  readonly path: string;

  /**
   * The `next` parameter of the URL, or `null`.
   */
  readonly next: string | null;

  /**
   * The `tab` parameter of the URL, or `null`.
   */
  readonly tab: string | null;

  /**
   * The query of the URL, without the `?`.
   */
  readonly query: string;

  /**
   * The code of the error the guard failed or reported the navigation with, or `null`.
   */
  readonly error: string | null;
}

export interface RouteGuardsGlue<Fixtures extends object> {
  /** The `it` of `@zitadel/api-mock/vitest-browser`. */
  readonly it: TestAPI<Fixtures>;
  /**
   * The project the SDK's spec configured. The mock refuses the session of any other project, which
   * a guard reads as signed out.
   */
  readonly projectId: string;
  /** `applySession` of `@zitadel/api-mock`. */
  applySession(session: { project_id: string; user_id: string } | null): void;
  /**
   * Builds an app with these routes and an unguarded `/start`, open at `/start`.
   *
   * @returns A function that navigates the app to a path.
   */
  open(routes: readonly GuardedRoute[]): Promise<(url: string) => Promise<GuardedVisit>>;
}

/**
 * Options that `signedIn()` refuses, as `[name, options]`.
 */
const REFUSED_OPTIONS: [string, ZitadelSignedInOptions][] = [
  ["an accountName with a control character", { accountName: "ada\n@example.com" }],
  [
    "an accountName with a bidirectional control character",
    { accountName: "ada\u202E@example.com" },
  ],
  ["a teamId of 129 characters", { teamId: "t".repeat(129) }],
];

/**
 * Checks that `signedIn()` and `signedOut()` decide the same way on every router.
 */
export function describeRouteGuards<Fixtures extends object>(
  glue: RouteGuardsGlue<Fixtures>,
): void {
  const test = glue.it;
  const answeredWith = async (signedIn: boolean): Promise<void> => {
    glue.applySession(signedIn ? { project_id: glue.projectId, user_id: "user-1" } : null);
    await sessionStore().refresh();
  };
  const login = { path: "/login", signedOut: {} };
  const profile = { path: "/profile", signedIn: {} };
  const behind = "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD";

  describe("signedIn() and signedOut() on this router", () => {
    test("open a signed-in visitor's page", async () => {
      await answeredWith(true);
      const visit = await glue.open([profile]);

      expect(await visit("/profile")).toEqual({
        path: "/profile",
        next: null,
        tab: null,
        query: "",
        error: null,
      });
    });

    test("send a signed-out visitor to /login each time, with the page in next", async () => {
      await answeredWith(false);
      const visit = await glue.open([{ path: "/login" }, profile]);
      const redirected = { path: "/login", next: "/profile", error: null };

      expect(await visit("/profile")).toMatchObject({ ...redirected, next: expect.any(String) });
      expect(await visit("/profile")).toMatchObject({ ...redirected, next: expect.any(String) });
    });

    test("send a signed-in visitor of the sign-in page to redirectTo", async () => {
      await answeredWith(true);
      const visit = await glue.open([
        { path: "/login", signedOut: { redirectTo: "/profile" } },
        profile,
      ]);

      expect(await visit("/login")).toMatchObject({ path: "/profile", error: null });
    });

    test("open the sign-in page that has a request to answer", async () => {
      await answeredWith(true);
      const visit = await glue.open([login]);

      expect(await visit("/login?auth_request=abc")).toMatchObject({ path: "/login" });
    });

    test.each(["auth_request=abc", "flow=abc", "flow_purpose=reauth"])(
      "open the sign-in page for a signed-in visitor when the URL carries %s",
      async (query) => {
        await answeredWith(true);
        const visit = await glue.open([login]);

        expect(await visit(`/login?${query}`)).toMatchObject({ path: "/login", query });
      },
    );

    test("put the sign-in options on the login URL with the page in next", async () => {
      await answeredWith(false);
      const visit = await glue.open([
        { path: "/login" },
        {
          path: "/profile",
          signedIn: { accountName: "ada@example.com", flowPurpose: "register", teamId: "team-1" },
        },
      ]);

      const visited = await visit("/profile");

      expect(visited.path).toBe("/login");
      expect(Object.fromEntries(new URLSearchParams(visited.query))).toEqual({
        account_name: "ada@example.com",
        flow_purpose: "register",
        team_id: "team-1",
        next: expect.stringMatching(/\/profile$/),
      });
    });

    test.each(REFUSED_OPTIONS)("refuse %s and navigate nowhere", async (_name, options) => {
      await answeredWith(false);
      const visit = await glue.open([{ path: "/login" }, { path: "/profile", signedIn: options }]);

      expect(await visit("/profile")).toMatchObject({
        next: null,
        error: "E_ZITADEL_NAVIGATION_REFUSED",
      });
    });

    test("open the sign-in page when the router redirects redirectTo back to it", async () => {
      await answeredWith(true);
      const visit = await glue.open([{ path: "/", redirectTo: "/login" }, login]);

      expect(await visit("/login")).toMatchObject({ path: "/login", error: null });
    });

    test("stop two signedOut() guards that point at each other", async () => {
      await answeredWith(true);
      const visit = await glue.open([
        { path: "/one", signedOut: { redirectTo: "/two" } },
        { path: "/two", signedOut: { redirectTo: "/one" } },
      ]);

      expect(await visit("/one")).toMatchObject({ path: "/one", error: null });
    });

    test("leave the query of a sign-in page that is its own redirectTo", async () => {
      await answeredWith(true);
      const visit = await glue.open([{ path: "/home", signedOut: { redirectTo: "/home" } }]);

      expect(await visit("/home?tab=1")).toMatchObject({ path: "/home", tab: "1", error: null });
    });

    test("refuse a guarded sign-in route without redirecting to it first", async () => {
      await answeredWith(false);
      const visit = await glue.open([{ path: "/login", signedIn: {} }]);

      expect(await visit("/login")).toMatchObject({ next: null, error: behind });
    });

    test.each([
      ["on the sign-in route", [{ path: "/login", signedIn: {} }], "/login"],
      [
        "behind a catch-all of the router",
        [
          { path: "/dashboard", signedIn: {} },
          { path: "*", redirectTo: "/dashboard" },
        ],
        "/dashboard",
      ],
      [
        "that points at another signedIn() route",
        [
          { path: "/one", signedIn: { loginPath: "/two" } },
          { path: "/two", signedIn: { loginPath: "/one" } },
        ],
        "/one",
      ],
    ])("report a sign-in route behind the guard: %s", async (_name, routes, url) => {
      await answeredWith(false);
      const visit = await glue.open(routes);

      expect((await visit(url)).error).toBe(behind);
    });
  });
}

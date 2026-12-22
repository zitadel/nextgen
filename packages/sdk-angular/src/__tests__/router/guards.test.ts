import { APP_BASE_HREF } from "@angular/common";
import { Component, ErrorHandler, inject, type Provider } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import {
  type CanActivateFn,
  NavigationEnd,
  provideRouter,
  RedirectCommand,
  Router,
  type Routes,
  UrlHandlingStrategy,
  type UrlTree,
  withHashLocation,
  withNavigationErrorHandler,
} from "@angular/router";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { describeRouteGuards, type GuardedRoute } from "@zitadel/client-sdk-contract/route-guards";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { createSessionStore, sessionStore } from "@zitadel/sdk-core/session";
import { HttpResponse, http } from "msw";
import { commands } from "vitest/browser";
import { describe, expect, vi } from "vitest";

import { ZITADEL_SESSION_STORE } from "../../public-api";
import { signedIn, signedOut } from "../../router/public-api";

const PROJECT_ID = "angular-guards";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

@Component({ template: "" })
class Page {}

const ROUTES: Routes = [
  { path: "", component: Page },
  { path: "login", component: Page, canActivate: [signedOut()] },
  { path: "sign-in", component: Page },
  { path: "start", component: Page, canActivate: [signedOut({ redirectTo: "/profile" })] },
  { path: "profile", component: Page, canActivate: [signedIn()] },
  {
    path: "settings",
    component: Page,
    canActivate: [signedIn({ loginPath: "/sign-in?theme=dark" })],
  },
  {
    path: "admin",
    canActivateChild: [signedIn()],
    children: [{ path: "users", component: Page }],
  },
];

/**
 * Navigates a real router to `url`.
 *
 * @returns Where the router ended up, and whether that navigation replaced the history entry.
 */
async function visit(url: string, providers: Provider[] = []) {
  TestBed.configureTestingModule({ providers: [provideRouter(ROUTES), ...providers] });
  const router = TestBed.inject(Router);
  const ended: (boolean | undefined)[] = [];
  const events = router.events.subscribe((event) => {
    if (event instanceof NavigationEnd) {
      ended.push(router.getCurrentNavigation()?.extras.replaceUrl);
    }
  });
  try {
    await router.navigateByUrl(url);
  } finally {
    events.unsubscribe();
  }
  return { url: router.url, replaceUrl: ended.at(-1) };
}

/**
 * A promise and the function that settles it, for a test that decides when something answers.
 *
 * @returns The promise, and its `resolve`.
 */
function deferred<T>(): { promise: Promise<T>; resolve: (value: T) => void } {
  let settle: (value: T) => void = () => undefined;
  const promise = new Promise<T>((resolve) => {
    settle = resolve;
  });
  return {
    promise,
    resolve: (value: T) => {
      settle(value);
    },
  };
}

async function answeredWith(session: typeof SIGNED_IN | null): Promise<void> {
  applySession(session);
  await sessionStore().refresh();
}

/*
 * The page's store keeps its first answer for the whole file, so the cases of a session that was
 * never answered come first, and the case that recovers from them follows.
 */
describe("while no read has succeeded", () => {
  it("signedIn() fails the navigation and does not redirect", async ({ worker }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    await expect(visit("/profile")).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_SESSION_UNKNOWN",
      message: expect.stringMatching(/could not tell whether a user is signed in/),
    });
    expect(TestBed.inject(Router).url).toBe("/");
  });

  it("signedIn() leaves the requested URL to a navigation error handler that redirects", async ({
    worker,
  }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [...ROUTES, { path: "unavailable", component: Page }],
          withNavigationErrorHandler((error) => {
            return new RedirectCommand(
              inject(Router).createUrlTree(["/unavailable"], { queryParams: { from: error.url } }),
            );
          }),
        ),
      ],
    });
    const router = TestBed.inject(Router);

    await router.navigateByUrl("/profile?tab=keys").catch(() => false);

    await vi.waitFor(() => {
      expect(router.url).toBe("/unavailable?from=%2Fprofile%3Ftab%3Dkeys");
    });
  });

  it("signedOut() lets the visitor through", async ({ worker }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    await expect(visit("/login")).resolves.toMatchObject({ url: "/login" });
  });

  it("signedIn() reads once more, so a cached failure does not lock the user out", async ({
    worker,
  }) => {
    worker.use(
      http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 }), { once: true }),
    );
    await sessionStore().refresh();
    expect(sessionStore().getSnapshot().error).not.toBeNull();
    applySession(SIGNED_IN);

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/profile" });
  });
});

describe("signedIn()", () => {
  it("lets a signed-in visitor through", async () => {
    await answeredWith(SIGNED_IN);

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/profile" });
  });

  it("sends a signed-out visitor to /login with the page in next", async () => {
    await answeredWith(null);

    await expect(visit("/profile?tab=keys")).resolves.toMatchObject({
      url: "/login?next=%2Fprofile%3Ftab%3Dkeys",
    });
  });

  it("keeps the history entry of the page a link was clicked on", async () => {
    await answeredWith(null);

    const outcome = await visit("/profile");

    expect(outcome.url).toBe("/login?next=%2Fprofile");
    expect(outcome.replaceUrl).toBeFalsy();
  });

  it("does not read again on the sign-in page it just redirected to", async ({ worker }) => {
    await answeredWith(SIGNED_IN);
    applySession(null);
    await sessionStore().refresh();
    applySession(SIGNED_IN);
    worker.use(
      http.get(
        "*/sessions/me",
        () => {
          return HttpResponse.json(
            { code: "auth.unauthorized", message: "no session cookie" },
            { status: 401 },
          );
        },
        { once: true },
      ),
    );

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/login?next=%2Fprofile" });
  });

  it("uses loginPath and keeps its query", async () => {
    await answeredWith(null);

    await expect(visit("/settings")).resolves.toMatchObject({
      url: "/sign-in?theme=dark&next=%2Fsettings",
    });
  });

  it("puts the base href in next", async () => {
    await answeredWith(null);

    await expect(
      visit("/profile", [{ provide: APP_BASE_HREF, useValue: "/base/" }]),
    ).resolves.toMatchObject({ url: "/login?next=%2Fbase%2Fprofile" });
  });

  it("puts a path in next when the base href is an absolute URL", async () => {
    await answeredWith(null);

    await expect(
      visit("/profile", [{ provide: APP_BASE_HREF, useValue: window.location.origin }]),
    ).resolves.toMatchObject({ url: "/login?next=%2Fprofile" });
  });

  it.each([
    { target: "a protocol-relative path", base: `${window.location.origin}//evil.example` },
    { target: "another origin", base: "https://evil.example" },
  ])("leaves next out when the URL to return to is $target", async ({ base }) => {
    await answeredWith(null);

    await expect(
      visit("/profile", [{ provide: APP_BASE_HREF, useValue: base }]),
    ).resolves.toMatchObject({ url: "/login" });
  });

  it("refuses hash routing, where the page to return to cannot reach the sign-in widget", async () => {
    await answeredWith(SIGNED_IN);
    TestBed.configureTestingModule({
      providers: [provideRouter(ROUTES, withHashLocation())],
    });

    await expect(TestBed.inject(Router).navigateByUrl("/profile")).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_HASH_ROUTING",
      message: expect.stringMatching(/does not support hash routing/),
    });
  });

  it("leaves the navigation's info to the application", async () => {
    await answeredWith(null);
    TestBed.configureTestingModule({ providers: [provideRouter(ROUTES)] });
    const router = TestBed.inject(Router);
    const infos: unknown[] = [];
    const events = router.events.subscribe((event) => {
      if (event instanceof NavigationEnd) {
        infos.push(router.getCurrentNavigation()?.extras.info);
      }
    });

    try {
      await router.navigateByUrl("/profile", { info: { transition: "slide" } });
    } finally {
      events.unsubscribe();
    }

    expect(infos).toEqual([{ transition: "slide" }]);
  });

  it.each([{ skipLocationChange: true }, { browserUrl: "/elsewhere" }])(
    "puts next in the address bar of a navigation with %o",
    async (extras) => {
      await answeredWith(null);
      TestBed.configureTestingModule({ providers: [provideRouter(ROUTES)] });
      const router = TestBed.inject(Router);
      const shown: unknown[] = [];
      const events = router.events.subscribe((event) => {
        if (event instanceof NavigationEnd) {
          const navigation = router.getCurrentNavigation();
          shown.push({
            skipLocationChange: Boolean(navigation?.extras.skipLocationChange),
            browserUrl: navigation?.extras.browserUrl,
          });
        }
      });

      try {
        await router.navigateByUrl("/profile", extras);
      } finally {
        events.unsubscribe();
      }

      expect(router.url).toBe("/login?next=%2Fprofile");
      expect(shown).toEqual([{ skipLocationChange: false, browserUrl: undefined }]);
    },
  );

  it("guards the children of a route as canActivateChild", async () => {
    await answeredWith(null);

    await expect(visit("/admin/users")).resolves.toMatchObject({
      url: "/login?next=%2Fadmin%2Fusers",
    });
  });

  it("fails a server render with an error that names RenderMode.Client", async () => {
    const outcome = await commands.renderGuardedServer("signedIn");

    expect(outcome).toContain("RenderMode.Client");
  });
});

describe("with an answer kept from before a failed read", () => {
  it("signedIn() reads again instead of trusting a kept signed-out answer", async ({ worker }) => {
    await answeredWith(null);
    worker.use(
      http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 }), { once: true }),
    );
    await sessionStore().refresh();
    applySession(SIGNED_IN);

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/profile" });
  });

  it("signedIn() does not redirect to sign-in while the reads keep failing", async ({ worker }) => {
    await answeredWith(null);
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));
    await sessionStore().refresh();

    await expect(visit("/profile")).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_SESSION_UNKNOWN",
      message: expect.stringMatching(/could not tell whether a user is signed in/),
    });
  });

  it("signedIn() keeps the route open for a visitor who was signed in while the reads keep failing", async ({
    worker,
  }) => {
    await answeredWith(SIGNED_IN);
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));
    await sessionStore().refresh();

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/profile" });
  });

  it("signedOut() keeps the page reachable while the reads keep failing", async ({ worker }) => {
    await answeredWith(SIGNED_IN);
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));
    await sessionStore().refresh();

    await expect(visit("/login")).resolves.toMatchObject({ url: "/login" });
  });
});

describe("after a sign-in or sign-out that did not reload the page", () => {
  it("signedIn() opens the route although the held answer is signed out", async () => {
    await answeredWith(null);
    applySession(SIGNED_IN);

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/profile" });
  });

  it("signedOut() redirects although the held answer is signed out", async () => {
    await answeredWith(null);
    applySession(SIGNED_IN);

    await expect(visit("/login")).resolves.toMatchObject({ url: "/" });
  });
});

describe("a guard whose redirect comes back to it", () => {
  async function open(routes: Routes, url: string): Promise<string> {
    TestBed.configureTestingModule({ providers: [provideRouter(routes)] });
    const router = TestBed.inject(Router);
    await router.navigateByUrl(url);
    return router.url;
  }

  /**
   * Navigates to `url` in an app with these routes.
   *
   * @returns Whether the router opened a page, and what the app's error handler was given.
   */
  async function refused(routes: Routes, url: string) {
    const reported: unknown[] = [];
    const handler: ErrorHandler = {
      handleError: (error: unknown) => {
        reported.push(error);
      },
    };
    TestBed.configureTestingModule({
      providers: [provideRouter(routes), { provide: ErrorHandler, useValue: handler }],
    });
    const opened = await TestBed.inject(Router).navigateByUrl(url);
    return { opened, reported };
  }

  const behindTheGuard = {
    opened: false,
    reported: [
      expect.objectContaining({
        code: "E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD",
        message: expect.stringMatching(/the sign-in route is behind this guard/),
      }),
    ],
  };

  it.each(["/login", "/login?next=%2Fprofile"])(
    "signedIn() fails on a sign-in route behind it, at %s",
    async (url) => {
      await answeredWith(null);

      await expect(
        refused([{ path: "login", component: Page, canActivate: [signedIn()] }], url),
      ).resolves.toEqual(behindTheGuard);
    },
  );

  it("signedIn() does not open a parameter route that also matches loginPath", async () => {
    await answeredWith(null);

    await expect(
      refused([{ path: ":workspace", component: Page, canActivate: [signedIn()] }], "/acme"),
    ).resolves.toEqual(behindTheGuard);
  });

  it("signedIn() does not open the guarded page when loginPath differs only in its query", async () => {
    await answeredWith(null);

    await expect(
      refused(
        [{ path: "", component: Page, canActivate: [signedIn({ loginPath: "/?login=1" })] }],
        "/",
      ),
    ).resolves.toEqual(behindTheGuard);
  });

  it("signedIn() stops when a catch-all route sends loginPath back to a guarded page", async () => {
    await answeredWith(null);

    await expect(
      refused(
        [
          { path: "dashboard", component: Page, canActivate: [signedIn()] },
          { path: "**", redirectTo: "dashboard" },
        ],
        "/dashboard",
      ),
    ).resolves.toEqual(behindTheGuard);
  });

  it("signedIn() stops when the application builds the guard again on every run", async () => {
    await answeredWith(null);

    await expect(
      refused(
        [
          {
            path: "login",
            component: Page,
            canActivate: [
              (...args: Parameters<CanActivateFn>) => {
                return signedIn()(...args);
              },
            ],
          },
        ],
        "/login",
      ),
    ).resolves.toEqual(behindTheGuard);
  });

  it("signedIn() stops under a UrlHandlingStrategy that merges into a new tree", async () => {
    await answeredWith(null);

    class CopyingStrategy extends UrlHandlingStrategy {
      shouldProcessUrl(): boolean {
        return true;
      }

      extract(url: UrlTree): UrlTree {
        return url;
      }

      merge(newUrlPart: UrlTree): UrlTree {
        return TestBed.inject(Router).parseUrl(TestBed.inject(Router).serializeUrl(newUrlPart));
      }
    }

    const reported: unknown[] = [];
    const handler: ErrorHandler = {
      handleError: (error: unknown) => {
        reported.push(error);
      },
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: "login", component: Page, canActivate: [signedIn()] }]),
        { provide: UrlHandlingStrategy, useClass: CopyingStrategy },
        { provide: ErrorHandler, useValue: handler },
      ],
    });

    const opened = await TestBed.inject(Router).navigateByUrl("/login");

    expect({ opened, reported }).toEqual(behindTheGuard);
  });

  it("signedIn() does not report a loop when another guard of the route refused the earlier visit", async () => {
    await answeredWith(null);
    const reported: unknown[] = [];
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: "login", component: Page },
          { path: "admin", component: Page, canActivate: [() => false, signedIn()] },
        ]),
        {
          provide: ErrorHandler,
          useValue: {
            handleError: (error: unknown) => {
              reported.push(error);
            },
          },
        },
      ],
    });
    const router = TestBed.inject(Router);

    await expect(router.navigateByUrl("/admin")).resolves.toBe(false);
    await router.navigateByUrl("/admin");

    expect({ url: router.url, reported }).toEqual({
      url: "/",
      reported: [],
    });
  });

  it("signedIn() records nothing for a navigation that another one replaced", async ({
    worker,
  }) => {
    applySession(null);
    const session = deferred<undefined>();
    const slow = deferred<boolean>();
    const asked = deferred<undefined>();
    const entered = deferred<undefined>();
    worker.use(
      http.get(
        "*/sessions/me",
        async () => {
          asked.resolve(undefined);
          await session.promise;
          return HttpResponse.json(
            { code: "auth.unauthorized", message: "no session cookie" },
            { status: 401 },
          );
        },
        { once: true },
      ),
    );
    const store = createSessionStore({
      config: () => {
        return { projectId: PROJECT_ID, proxyPath: "/__nextgen" };
      },
      events: new EventTarget(),
    });
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          ...ROUTES,
          {
            path: "slow",
            component: Page,
            canActivate: [
              () => {
                entered.resolve(undefined);
                return slow.promise;
              },
            ],
          },
        ]),
        { provide: ZITADEL_SESSION_STORE, useValue: store },
      ],
    });
    const router = TestBed.inject(Router);

    const replaced = router.navigateByUrl("/profile");
    await asked.promise;
    const other = router.navigateByUrl("/slow");
    await entered.promise;
    session.resolve(undefined);
    await store.settled();
    await new Promise((resolve) => {
      setTimeout(resolve);
    });
    slow.resolve(true);
    await Promise.all([replaced, other]);
    await router.navigateByUrl("/profile");

    expect(router.url).toBe("/login?next=%2Fprofile");
  });

  it("signedOut() opens its page when a route redirects redirectTo back to it", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      open(
        [
          { path: "", pathMatch: "full", redirectTo: "login" },
          { path: "login", component: Page, canActivate: [signedOut()] },
        ],
        "/login",
      ),
    ).resolves.toBe("/login");
  });

  it("signedOut() opens the page it would redirect to", async () => {
    await answeredWith(SIGNED_IN);

    await expect(
      open(
        [{ path: "home", component: Page, canActivate: [signedOut({ redirectTo: "/home" })] }],
        "/home?tab=1",
      ),
    ).resolves.toBe("/home?tab=1");
  });
});

describe("signedOut()", () => {
  it.each(["auth_request=abc", "flow=abc", "flow_purpose=reauth"])(
    "opens the page for a signed-in visitor when the URL carries %s",
    async (query) => {
      await answeredWith(SIGNED_IN);

      await expect(visit(`/login?${query}`)).resolves.toMatchObject({ url: `/login?${query}` });
    },
  );

  it("lets a signed-out visitor through", async () => {
    await answeredWith(null);

    await expect(visit("/login")).resolves.toMatchObject({ url: "/login" });
  });

  it("sends a signed-in visitor to / by default", async () => {
    await answeredWith(SIGNED_IN);

    await expect(visit("/login")).resolves.toMatchObject({ url: "/" });
  });

  it("keeps the history entry of the page a link was clicked on", async () => {
    await answeredWith(SIGNED_IN);

    const outcome = await visit("/login");

    expect(outcome.url).toBe("/");
    expect(outcome.replaceUrl).toBeFalsy();
  });

  it("opens the page when the session ended since the held answer", async () => {
    await answeredWith(SIGNED_IN);
    applySession(null);

    await expect(visit("/login")).resolves.toMatchObject({ url: "/login" });
  });

  it.each(["/sign-in", "/no-such-page", "https://evil.example/"])(
    "sends a signed-in visitor to redirectTo although next is %s",
    async (next) => {
      await answeredWith(SIGNED_IN);

      await expect(visit(`/login?next=${encodeURIComponent(next)}`)).resolves.toMatchObject({
        url: "/",
      });
    },
  );

  it.each(["auth_request=abc", "flow=abc", "flow_purpose=reauth"])(
    "opens the page under hash routing when the page URL carries %s",
    async (query) => {
      await answeredWith(SIGNED_IN);
      const original = window.location.href;
      history.replaceState(history.state, "", `?${query}`);
      try {
        TestBed.configureTestingModule({ providers: [provideRouter(ROUTES, withHashLocation())] });
        const router = TestBed.inject(Router);

        await router.navigateByUrl("/login");

        expect(router.url).toBe("/login");
      } finally {
        history.replaceState(history.state, "", original);
      }
    },
  );

  it("stops honoring auth_request in the page URL after the first hash navigation", async () => {
    await answeredWith(SIGNED_IN);
    const original = window.location.href;
    history.replaceState(history.state, "", "?auth_request=abc");
    try {
      TestBed.configureTestingModule({ providers: [provideRouter(ROUTES, withHashLocation())] });
      const router = TestBed.inject(Router);
      await router.navigateByUrl("/sign-in");

      await router.navigateByUrl("/login");

      expect(router.url).toBe("/");
    } finally {
      history.replaceState(history.state, "", original);
    }
  });

  it("sends a signed-in visitor to redirectTo", async () => {
    await answeredWith(SIGNED_IN);

    await expect(visit("/start")).resolves.toMatchObject({ url: "/profile" });
  });

  it("lets a server render the page", async () => {
    const outcome = await commands.renderGuardedServer("signedOut");

    expect(outcome).toBe("rendered");
  });
});

describe("with a session store provided by the application", () => {
  const otherProject: Provider = {
    provide: ZITADEL_SESSION_STORE,
    useFactory: () => {
      return createSessionStore({
        config: () => {
          return { projectId: "angular-guards-other", proxyPath: "/__nextgen" };
        },
        events: new EventTarget(),
      });
    },
  };

  it("signedIn() decides from that store", async () => {
    await answeredWith(SIGNED_IN);

    await expect(visit("/profile", [otherProject])).resolves.toMatchObject({
      url: "/login?next=%2Fprofile",
    });
  });

  it("signedOut() decides from that store", async () => {
    await answeredWith(SIGNED_IN);

    await expect(visit("/login", [otherProject])).resolves.toMatchObject({ url: "/login" });
  });
});

describeRouteGuards({
  it,
  projectId: PROJECT_ID,
  applySession,
  open: async (routes: readonly GuardedRoute[]) => {
    let reported: string | null = null;
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: "start", component: Page },
          ...routes.map((route) => {
            const path = route.path === "*" ? "**" : route.path.slice(1);
            if (route.redirectTo !== undefined) {
              return { path, pathMatch: "full" as const, redirectTo: route.redirectTo };
            }
            const canActivate = route.signedIn
              ? [signedIn(route.signedIn)]
              : route.signedOut
                ? [signedOut(route.signedOut)]
                : [];
            return { path, component: Page, canActivate };
          }),
        ]),
        {
          provide: ErrorHandler,
          useValue: {
            handleError: (error: { code: string }) => {
              reported = error.code;
            },
          },
        },
      ],
    });
    const router = TestBed.inject(Router);
    await router.navigateByUrl("/start");
    return async (url) => {
      reported = null;
      await router.navigateByUrl(url);
      const { queryParams } = router.parseUrl(router.url);
      return {
        path: router.url.split("?")[0] ?? "",
        next: (queryParams.next as string | undefined) ?? null,
        tab: (queryParams.tab as string | undefined) ?? null,
        query: router.url.split("?")[1] ?? "",
        error: reported,
      };
    };
  },
});

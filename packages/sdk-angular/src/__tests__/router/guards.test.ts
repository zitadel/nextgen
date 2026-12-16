import { APP_BASE_HREF } from "@angular/common";
import { Component, inject, type Provider } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import {
  NavigationEnd,
  provideRouter,
  RedirectCommand,
  Router,
  type Routes,
  withHashLocation,
  withNavigationErrorHandler,
} from "@angular/router";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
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

    await expect(visit("/profile")).rejects.toThrow(/could not tell whether a user is signed in/);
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

  it("signedIn() reads once more, so a cached failure does not lock the user out", async () => {
    expect(sessionStore().getSnapshot().status).toBe("error");
    applySession(SIGNED_IN);

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/profile" });
  });
});

describe("signedIn()", () => {
  it("lets a signed-in visitor through", async () => {
    await answeredWith(SIGNED_IN);

    await expect(visit("/profile")).resolves.toMatchObject({ url: "/profile" });
  });

  it("sends a signed-out visitor to /login with the page in next, replacing the entry", async () => {
    await answeredWith(null);

    await expect(visit("/profile?tab=keys")).resolves.toEqual({
      url: "/login?next=%2Fprofile%3Ftab%3Dkeys",
      replaceUrl: true,
    });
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

    await expect(TestBed.inject(Router).navigateByUrl("/profile")).rejects.toThrow(
      /does not support hash routing/,
    );
  });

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

    await expect(visit("/profile")).rejects.toThrow(/could not tell whether a user is signed in/);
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

describe("a guard whose redirect target is the requested page", () => {
  it.each(["/login", "/login?next=%2Fprofile"])(
    "signedIn() opens its own sign-in page at %s",
    async (url) => {
      await answeredWith(null);
      TestBed.configureTestingModule({
        providers: [provideRouter([{ path: "login", component: Page, canActivate: [signedIn()] }])],
      });
      const router = TestBed.inject(Router);

      await router.navigateByUrl(url);

      expect(router.url).toBe(url);
    },
  );

  it("signedOut() opens the page it would redirect to", async () => {
    await answeredWith(SIGNED_IN);
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: "home", component: Page, canActivate: [signedOut({ redirectTo: "/home" })] },
        ]),
      ],
    });
    const router = TestBed.inject(Router);

    await router.navigateByUrl("/home?tab=1");

    expect(router.url).toBe("/home?tab=1");
  });
});

describe("signedOut()", () => {
  it.each(["auth_request=abc", "flow=abc"])(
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

  it("sends a signed-in visitor to / by default, replacing the entry", async () => {
    await answeredWith(SIGNED_IN);

    await expect(visit("/login")).resolves.toEqual({ url: "/", replaceUrl: true });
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

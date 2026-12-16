import { APP_BASE_HREF } from "@angular/common";
import { Component } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import {
  type ActivatedRouteSnapshot,
  provideRouter,
  RedirectCommand,
  Router,
  type RouterStateSnapshot,
} from "@angular/router";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { HttpResponse, http } from "msw";
import { commands } from "vitest/browser";
import { describe, expect } from "vitest";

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

function run(guard: ReturnType<typeof signedIn>, url: string) {
  return TestBed.runInInjectionContext(() => {
    return guard({} as ActivatedRouteSnapshot, { url } as RouterStateSnapshot);
  }) as Promise<true | RedirectCommand>;
}

async function redirectOf(guard: ReturnType<typeof signedIn>, url: string) {
  const result = await run(guard, url);
  if (!(result instanceof RedirectCommand)) {
    throw new Error(`expected a redirect, got ${String(result)}`);
  }
  const { next } = result.redirectTo.queryParams as { next?: string };
  return {
    to: TestBed.inject(Router).serializeUrl(result.redirectTo),
    next,
    replaceUrl: result.navigationBehaviorOptions?.replaceUrl,
  };
}

/*
 * The page's store keeps its first answer for the whole file, so the cases of a session that was
 * never answered come first, and the case that recovers from them follows.
 */
describe("while no read has succeeded", () => {
  it("signedIn() fails the navigation and does not redirect", async ({ worker }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(run(signedIn(), "/profile")).rejects.toThrow(
      /could not tell whether a user is signed in/,
    );
  });

  it("signedOut() lets the visitor through", async ({ worker }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(run(signedOut(), "/login")).resolves.toBe(true);
  });

  it("signedIn() reads once more, so a cached failure does not lock the user out", async () => {
    expect(sessionStore().getSnapshot().status).toBe("error");
    applySession(SIGNED_IN);
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(run(signedIn(), "/profile")).resolves.toBe(true);
  });
});

describe("signedIn()", () => {
  it("lets a signed-in visitor through", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(run(signedIn(), "/profile")).resolves.toBe(true);
  });

  it("sends a signed-out visitor to /login with the page in next, replacing the entry", async () => {
    applySession(null);
    await sessionStore().refresh();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(redirectOf(signedIn(), "/profile?tab=keys#top")).resolves.toMatchObject({
      next: "/profile?tab=keys#top",
      replaceUrl: true,
    });
    await expect(redirectOf(signedIn(), "/profile")).resolves.toMatchObject({
      to: "/login?next=%2Fprofile",
    });
  });

  it("uses loginPath and keeps its query", async () => {
    applySession(null);
    await sessionStore().refresh();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(
      redirectOf(signedIn({ loginPath: "/sign-in?theme=dark" }), "/profile"),
    ).resolves.toMatchObject({ to: "/sign-in?theme=dark&next=%2Fprofile" });
  });

  it("puts the base href in next", async () => {
    applySession(null);
    await sessionStore().refresh();
    TestBed.configureTestingModule({
      providers: [provideRouter([]), { provide: APP_BASE_HREF, useValue: "/base/" }],
    });

    await expect(redirectOf(signedIn(), "/profile")).resolves.toMatchObject({
      next: "/base/profile",
    });
  });

  it("guards the children of a route as canActivateChild", async () => {
    applySession(null);
    await sessionStore().refresh();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: "login", component: Page },
          {
            path: "admin",
            canActivateChild: [signedIn()],
            children: [{ path: "users", component: Page }],
          },
        ]),
      ],
    });
    const router = TestBed.inject(Router);

    await router.navigateByUrl("/admin/users");

    expect(router.url).toBe("/login?next=%2Fadmin%2Fusers");
  });

  it("opens the route once the visitor has signed in", async () => {
    applySession(null);
    await sessionStore().refresh();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: "login", component: Page },
          { path: "profile", component: Page, canActivate: [signedIn()] },
        ]),
      ],
    });
    const router = TestBed.inject(Router);
    await router.navigateByUrl("/profile");
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await router.navigateByUrl("/profile");

    expect(router.url).toBe("/profile");
  });

  it("fails on a server with an error that names RenderMode.Client", async () => {
    const message = await commands.renderGuardedServer("signedIn");

    expect(message).toContain("RenderMode.Client");
  });
});

describe("signedOut()", () => {
  it("lets a signed-out visitor through", async () => {
    applySession(null);
    await sessionStore().refresh();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(run(signedOut(), "/login")).resolves.toBe(true);
  });

  it("sends a signed-in visitor to / by default, replacing the entry", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(redirectOf(signedOut(), "/login")).resolves.toMatchObject({
      to: "/",
      replaceUrl: true,
    });
  });

  it("sends a signed-in visitor to redirectTo", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });

    await expect(
      redirectOf(signedOut({ redirectTo: "/profile" }), "/login"),
    ).resolves.toMatchObject({ to: "/profile" });
  });

  it("lets a server render the page", async () => {
    const message = await commands.renderGuardedServer("signedOut");

    expect(message).toBe("rendered");
  });
});

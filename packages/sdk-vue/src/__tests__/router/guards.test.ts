import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { describeRouteGuards, type GuardedRoute } from "@zitadel/client-sdk-contract/route-guards";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";
import { defineComponent } from "vue";
import { createMemoryHistory, createRouter, type RouteRecordRaw } from "vue-router";
import {
  createMemoryHistory as createMemoryHistory4,
  createRouter as createRouter4,
  type RouteRecordRaw as RouteRecordRaw4,
} from "vue-router-4";

import { signedIn, signedOut } from "../../index";

const PROJECT_ID = "vue-guards";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

const Page = defineComponent({ render: () => null });

/**
 * A router of vue-router 5 or 4 over a memory history, with the routes the specs visit.
 */
interface Visitor {
  readonly version: string;
  readonly push: (url: string) => Promise<unknown>;
  readonly where: () => { path: string; next: unknown };
}

/**
 * The routes of the specs, typed by each vue-router version, which is also the check that the
 * guards fit its `beforeEnter` without a `vue-router` dependency of this package.
 */
const ROUTES: RouteRecordRaw[] = [
  { path: "/", component: Page },
  { path: "/login", component: Page, beforeEnter: signedOut({ redirectTo: "/profile" }) },
  { path: "/profile", component: Page, beforeEnter: signedIn() },
];
const ROUTES_4: RouteRecordRaw4[] = [
  { path: "/", component: Page },
  { path: "/login", component: Page, beforeEnter: signedOut({ redirectTo: "/profile" }) },
  { path: "/profile", component: Page, beforeEnter: signedIn() },
];

/**
 * Starts both routers at `/` under `base`.
 *
 * @param base - The base path of the history.
 * @returns A visitor for each vue-router version.
 */
async function visitors(base: string): Promise<Visitor[]> {
  const current = createRouter({ history: createMemoryHistory(base), routes: ROUTES });
  const previous = createRouter4({ history: createMemoryHistory4(base), routes: ROUTES_4 });
  await current.push("/");
  await previous.push("/");
  return [
    {
      version: "5",
      push: (url) => current.push(url),
      where: () => ({
        path: current.currentRoute.value.path,
        next: current.currentRoute.value.query.next,
      }),
    },
    {
      version: "4",
      push: (url) => previous.push(url),
      where: () => ({
        path: previous.currentRoute.value.path,
        next: previous.currentRoute.value.query.next,
      }),
    },
  ];
}

async function answeredWith(session: typeof SIGNED_IN | null): Promise<void> {
  applySession(session);
  await sessionStore().refresh();
}

/*
 * The page's session store keeps its first answer for the whole file, so the case of a session
 * that was never answered comes first. Do not move it below a case that answers the session.
 */
describe("signedIn() and signedOut()", () => {
  it("signedIn() fails the navigation and does not redirect when the session cannot be read", async ({
    worker,
  }) => {
    worker.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 502 })));

    for (const visitor of await visitors("")) {
      await expect(visitor.push("/profile")).rejects.toMatchObject({
        code: "E_ZITADEL_GUARD_SESSION_UNKNOWN",
      });
      expect(visitor.where().path, `vue-router ${visitor.version}`).toBe("/");
    }
  });

  it("signedIn() opens the route for a signed-in visitor", async () => {
    await answeredWith(SIGNED_IN);

    for (const visitor of await visitors("")) {
      await visitor.push("/profile");
      expect(visitor.where().path, `vue-router ${visitor.version}`).toBe("/profile");
    }
  });

  it("signedIn() sends a signed-out visitor to /login with the page and its base path in next", async () => {
    await answeredWith(null);

    for (const visitor of await visitors("/app")) {
      await visitor.push("/profile?tab=keys");
      expect(visitor.where(), `vue-router ${visitor.version}`).toEqual({
        path: "/login",
        next: "/app/profile?tab=keys",
      });
    }
  });

  it("signedIn() drops a next that is not a path on the app's origin", async () => {
    await answeredWith(null);

    const url = "//evil.example/profile";

    await expect(
      signedIn()({ path: url, fullPath: url, href: url }, { matched: [] }),
    ).resolves.toBe("/login");
  });

  it("signedOut() sends a signed-in visitor to redirectTo", async () => {
    await answeredWith(SIGNED_IN);

    for (const visitor of await visitors("")) {
      await visitor.push("/login");
      expect(visitor.where().path, `vue-router ${visitor.version}`).toBe("/profile");
    }
  });
});

describeRouteGuards({
  it,
  projectId: PROJECT_ID,
  applySession,
  open: async (routes: readonly GuardedRoute[]) => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/start", component: Page },
        ...routes.map((route): RouteRecordRaw => {
          const path = route.path === "*" ? "/:rest(.*)" : route.path;
          if (route.redirectTo !== undefined) {
            return { path, redirect: route.redirectTo };
          }
          const beforeEnter = route.signedIn
            ? signedIn(route.signedIn)
            : route.signedOut
              ? signedOut(route.signedOut)
              : [];
          return { path, component: Page, beforeEnter };
        }),
      ],
    });
    await router.push("/start");
    return async (url) => {
      let error: string | null = null;
      try {
        await router.push(url);
      } catch (thrown) {
        error = (thrown as { code: string }).code;
      }
      const { path, query, fullPath } = router.currentRoute.value;
      return {
        path,
        next: typeof query.next === "string" ? query.next : null,
        tab: typeof query.tab === "string" ? query.tab : null,
        query: fullPath.split("?")[1] ?? "",
        error,
      };
    };
  },
});

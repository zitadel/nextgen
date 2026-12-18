import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/api/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { HttpResponse, http } from "msw";
import { createMemoryRouter } from "react-router";
import { describe, expect } from "vitest";

import { signedIn, signedOut } from "../../index";

const PROJECT_ID = "react-guards";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

function Page() {
  return null;
}

/**
 * A React Router over a memory history under `basename`, with the routes the specs visit.
 *
 * @param basename - The base path of the router.
 * @returns The router, started at `/`.
 */
function visitor(basename: string) {
  return createMemoryRouter(
    [
      { path: "/", Component: Page },
      {
        id: "login",
        path: "/login",
        Component: Page,
        loader: signedOut({ redirectTo: "/profile" }),
      },
      { id: "profile", path: "/profile", Component: Page, loader: signedIn() },
    ],
    { basename, initialEntries: [`${basename}/`] },
  );
}

/**
 * Where a router ended up, and the `next` of its query.
 *
 * @param router - The router to read.
 * @returns The path without the base path, and the `next` parameter.
 */
function where(router: ReturnType<typeof visitor>, basename: string) {
  const { pathname, search } = router.state.location;
  return {
    path: pathname.slice(basename.length) || "/",
    next: new URLSearchParams(search).get("next"),
  };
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
    const router = visitor("");

    await router.navigate("/profile");

    expect(router.state.errors?.profile).toMatchObject({ code: "E_ZITADEL_GUARD_SESSION_UNKNOWN" });
    expect(where(router, "").path).toBe("/profile");
  });

  it("signedIn() opens the route for a signed-in visitor", async () => {
    await answeredWith(SIGNED_IN);
    const router = visitor("");

    await router.navigate("/profile");

    expect(where(router, "").path).toBe("/profile");
    expect(router.state.errors).toBeNull();
  });

  it("signedIn() sends a signed-out visitor to /login with the page and its base path in next", async () => {
    await answeredWith(null);
    const router = visitor("/app");

    await router.navigate("/profile?tab=keys");

    expect(where(router, "/app")).toEqual({ path: "/login", next: "/app/profile?tab=keys" });
  });

  it("signedIn() drops a next that is not a path on the app's origin", async () => {
    await answeredWith(null);

    const response = await signedIn()({ request: new Request("http://localhost//evil.example/x") });

    expect(response?.status).toBe(302);
    expect(response?.headers.get("Location")).toBe("/login");
  });

  it("signedOut() sends a signed-in visitor to redirectTo", async () => {
    await answeredWith(SIGNED_IN);
    const router = visitor("");

    await router.navigate("/login");

    expect(where(router, "").path).toBe("/profile");
  });
});

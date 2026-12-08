import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

import { getPlatformProjectId } from "@/runtime/runtime";

import { TEST_PROJECT_ID } from "./project-scope.fixture";

/**
 * Test fixture: the one MSW server every console spec answers requests from.
 * `test-setup.ts` starts it, resets it after each test and closes it after each
 * file, so a spec only imports it and adds the handlers it asserts on with
 * `server.use(...)`.
 *
 * An unhandled request is an error, never a pass-through. A request a test did
 * not mock used to go to the real network, where the refused connection came
 * back at no particular time: after the test on a fast machine, inside it on a
 * loaded CI runner, where whatever the screen did with the failure failed the
 * test. Refusing it in MSW fails the test that made it, every time.
 *
 * Paths match any origin (`*`): some specs bind the API base to
 * `http://localhost`, others import the router before they can and request the
 * relative `/api/v1` of the empty default.
 */

/**
 * The reads every `_authed` screen makes for its chrome rather than for the
 * screen under test: the context switcher and the `_authed` guard both list the
 * person's projects, and the default lists the fixture's project so the
 * selection most specs open under is a listed one. The profile's own reads
 * (schema, passkeys, identity links, consents, personal access tokens) are defaulted too, since specs reach it
 * through the account menu. A spec about the switcher or
 * the guard overrides it with `server.use(...)`.
 *
 * `GET /projects/{id}` is deliberately not defaulted: the switcher reads it only
 * for a selection the list does not carry, which is a spec opening under another
 * project, and a catch-all there would answer a forgotten mock with made-up data
 * instead of erroring. The two specs that do this (`app-shell`, `branding`) add
 * the handler themselves.
 */
const shellHandlers = [
  http.get("*/api/v1/platform/me/projects", () =>
    HttpResponse.json({ projects: [{ id: TEST_PROJECT_ID, name: "Test project" }] }),
  ),
  // The signed-in person's own schema (account settings' profile): the shipped
  // default, email only, nothing designated for display.
  http.get("*/api/v1/projects/:project_id/users/me/schema", () =>
    HttpResponse.json({
      id: "https://example.test/default-human-user.json",
      schema: {
        "x-identifier": "email",
        required: ["email"],
        properties: { email: { type: "string", format: "email" } },
      },
    }),
  ),
  // The person's own sign-in methods, on account settings' profile: none, and
  // no password.
  http.get("*/api/v1/projects/:project_id/users/me/password", () => HttpResponse.json({})),
  http.get("*/api/v1/projects/:project_id/users/me/passkeys", () =>
    HttpResponse.json({ passkeys: [] }),
  ),
  http.get("*/api/v1/projects/:project_id/users/me/identity_links", () =>
    HttpResponse.json({ identity_links: [] }),
  ),
  // The apps the person allowed to act for them, on the profile: none.
  http.get("*/api/v1/projects/:project_id/users/me/consents", () =>
    HttpResponse.json({ consents: [] }),
  ),
  // Where a new project's data can be kept: none, as on a self-hosted server,
  // so the setup command names no residency. The new-project spec overrides it.
  http.get("*/api/v1/platform/residencies", () =>
    HttpResponse.json({ residencies: [], required: false }),
  ),
  // The personal access tokens an app created, beside it on the profile: none.
  http.get("*/api/v1/platform/me/personal_access_tokens", () =>
    HttpResponse.json({ personal_access_tokens: [] }),
  ),
  // The Users list, where the console lands, reads the project's schema
  // lineages for its filter (#1669). None by default: the filter stays off
  // the title row, and a spec about it serves its own list.
  http.get("*/api/v1/projects/:project_id/schemas", () => HttpResponse.json({ schemas: [] })),
];

/**
 * The platform's own account paths (`/platform/users`, `/platform/me/...`),
 * which the console calls for the platform project, answered by the platform
 * project's handlers, as the server answers them: a spec mocks a project's
 * users once, whichever project it opens under.
 */
const platformAccounts = http.all(
  /\/api\/v1\/platform\/(users|teams|sessions|me)(\/[^?]*)?(\?.*)?$/,
  async ({ request }) => {
    const url = new URL(request.url);
    const platform = getPlatformProjectId();
    const [, , , , collection = "", ...rest] = url.pathname.split("/");
    if (
      !platform ||
      (collection === "me" && ["projects", "personal_access_tokens"].includes(rest[0] ?? ""))
    ) {
      return undefined;
    }
    const tail = collection === "me" ? ["users", "me", ...rest] : [collection, ...rest];
    url.pathname = ["", "api", "v1", "projects", platform, ...tail].join("/");
    const body = ["GET", "HEAD"].includes(request.method) ? undefined : await request.arrayBuffer();
    return fetch(url, { method: request.method, headers: request.headers, body });
  },
);

export const server = setupServer(...shellHandlers, platformAccounts);

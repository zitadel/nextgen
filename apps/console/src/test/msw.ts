import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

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
 * The reads the signed-in screens make on every render: Home lists the
 * person's projects, and the account page reads their sign-in methods,
 * consents and personal access tokens. A spec about one of them overrides it
 * with `server.use(...)`.
 */
const shellHandlers = [
  http.get("*/api/v1/users/me/projects", () =>
    HttpResponse.json({ projects: [{ id: TEST_PROJECT_ID, name: "Test project" }] }),
  ),
  // The person's own sign-in methods, on the account page: none, and
  // no password.
  http.get("*/api/v1/users/me/password", () => HttpResponse.json({})),
  http.get("*/api/v1/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })),
  http.get("*/api/v1/users/me/identity_links", () => HttpResponse.json({ identity_links: [] })),
  // The apps the person allowed to act for them, on the account page: none.
  http.get("*/api/v1/users/me/consents", () => HttpResponse.json({ consents: [] })),
  // The personal access tokens an app created, beside it on the account page: none.
  http.get("*/api/v1/users/me/personal_access_tokens", () =>
    HttpResponse.json({ personal_access_tokens: [] }),
  ),
];

export const server = setupServer(...shellHandlers);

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
 * The reads every `_authed` screen makes for its chrome rather than for the
 * screen under test: the context switcher and the `_authed` guard both list the
 * person's projects, and the default lists the fixture's project so the
 * selection most specs open under is a listed one. The profile's own reads
 * (schema, passkeys, identity links, consents, personal access tokens) are defaulted too, since specs reach it
 * through the account menu. A spec about the switcher or
 * the guard overrides it with `server.use(...)`.
 *
 * `GET /projects/{id}` is defaulted because user detail's Authentication tab
 * always reads the project for activation-invite copy. The default has no
 * `invitation_login_url`, so specs about a set URL or a failed read still
 * override with `server.use(...)`. The switcher also hits this for a selection
 * the list does not carry (`app-shell`, `branding`).
 */
const shellHandlers = [
  http.get("*/api/v1/users/me/projects", () =>
    HttpResponse.json({ projects: [{ id: TEST_PROJECT_ID, name: "Test project" }] }),
  ),
  http.get("*/api/v1/projects/:projectId", ({ params }) =>
    HttpResponse.json({
      id: String(params.projectId),
      name: "Test project",
      origins: [],
      owning_team_id: null,
      created_at: "2026-07-01T00:00:00Z",
      updated_at: "2026-07-01T00:00:00Z",
    }),
  ),
  // The signed-in person's own schema (account settings' profile): the shipped
  // default, email only, nothing designated for display.
  http.get("*/api/v1/users/me/schema", () =>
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
  http.get("*/api/v1/users/me/password", () => HttpResponse.json({})),
  http.get("*/api/v1/users/me/passkeys", () => HttpResponse.json({ passkeys: [] })),
  http.get("*/api/v1/users/me/identity_links", () => HttpResponse.json({ identity_links: [] })),
  // The apps the person allowed to act for them, on the profile: none.
  http.get("*/api/v1/users/me/consents", () => HttpResponse.json({ consents: [] })),
  // The personal access tokens an app created, beside it on the profile: none.
  http.get("*/api/v1/users/me/personal_access_tokens", () =>
    HttpResponse.json({ personal_access_tokens: [] }),
  ),
  // The Users list, where the console lands, reads the project's schema
  // lineages for its filter (#1669). None by default: the filter stays off
  // the title row, and a spec about it serves its own list.
  http.get("*/api/v1/schemas", () => HttpResponse.json({ schemas: [] })),
  // User detail's Authentication tab looks up a pending user_activation invite
  // for the open user. Empty by default: a spec about invites serves its own.
  http.get("*/api/v1/invitations", () =>
    HttpResponse.json({ invitations: [], next_page_token: null }),
  ),
];

export const server = setupServer(...shellHandlers);

/**
 * Re-applies the default `GET /projects/{id}` answer after a spec's
 * `server.use(...)` overrides. Prefer overriding when the test cares about
 * name, origins or `invitation_login_url`.
 */
export function stubProjectRead() {
  server.use(
    http.get("*/api/v1/projects/:projectId", ({ params }) =>
      HttpResponse.json({
        id: String(params.projectId),
        name: "Test project",
        origins: [],
        owning_team_id: null,
        created_at: "2026-07-01T00:00:00Z",
        updated_at: "2026-07-01T00:00:00Z",
      }),
    ),
  );
}

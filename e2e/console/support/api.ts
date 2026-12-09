import type { Page } from "@playwright/test";
import { createZitadelApi, ZitadelClient } from "@zitadel/api/client";
import type { ConnectedZitadel } from "@zitadel/testing/playwright";

/** The header the session-bound CSRF token travels in (ADR 053 §5). */
const CSRF_HEADER = "X-Zitadel-CSRF";

/**
 * What the specs arrange through the API, from the test process, with the
 * connection's typed client (`zitadel.api`). That client holds the
 * boot-captured project secret, which the browser must not see (the
 * credential-leak spec in `src-real/console-real.spec.ts`).
 */

/**
 * Makes a seeded user an admin of the instance's project.
 *
 * A seeded user can sign in to the console but holds no grant, and the console
 * lists only the projects a person can act on (`GET /users/me/projects`,
 * #1237) — so without this the project pill and the Projects screen are
 * honestly empty. The grant is one a project's Members page lists.
 */
export async function grantProjectAdmin(zitadel: ConnectedZitadel, userId: string): Promise<void> {
  await withErrorBody(
    zitadel.api.createGrant(
      { user: { user_id: userId }, relation: "admin" },
      { project_id: zitadel.handle.projectId },
    ),
  );
}

/**
 * Claims the instance's project for the person signed in on `page`, through
 * the endpoints `zitadel claim` uses: `claim/init` with the project secret
 * from the test process, then `claim/complete` on the page's session cookie
 * and its CSRF token. The claimer is then admin through the owning team. A
 * project must be claimed before it grants a platform user (ADR 054 §4).
 *
 * The lane runs without retries, so a second attempt would find the project
 * already claimed.
 */
export async function claimProject(zitadel: ConnectedZitadel, page: Page): Promise<void> {
  const { baseUrl, projectId } = zitadel.handle;
  const origin = new URL(baseUrl).origin;
  const { challenge_id } = await withErrorBody(
    zitadel.api.createProjectClaim(projectId, { headers: { origin } }),
  );

  // `__Host-zitadel_session` on https, `zitadel_session` on loopback http (ADR 083).
  const session = (await page.context().cookies(baseUrl)).find((cookie) =>
    cookie.name.endsWith("zitadel_session"),
  );
  if (!session) {
    throw new Error("the page holds no session cookie to claim with");
  }
  // No bearer on this client: claim/complete authenticates by the cookie.
  const browser = createZitadelApi(new ZitadelClient({ baseUrl }));
  const headers = { origin, cookie: `${session.name}=${session.value}` };
  const { csrf_token } = await withErrorBody(browser.getMySessionCsrfToken(undefined, { headers }));
  await withErrorBody(
    browser.completeProjectClaim(
      projectId,
      { challenge_id },
      { headers: { ...headers, [CSRF_HEADER]: csrf_token } },
    ),
  );
}

/**
 * Awaits a call on `zitadel.api` and keeps the server's answer in a failure.
 * The client's `ApiError` message is only "POST … returned 409"; the body,
 * which says why, is a property the test report does not print.
 */
async function withErrorBody<T>(call: Promise<T>): Promise<T> {
  try {
    return await call;
  } catch (error) {
    if (error instanceof Error && "body" in error) {
      throw new Error(`${error.message}: ${JSON.stringify(error.body)}`, { cause: error });
    }
    throw error;
  }
}

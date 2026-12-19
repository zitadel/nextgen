import { randomUUID } from "node:crypto";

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
 * A seeded user can sign in to the console but holds no role, and the console
 * lists only the projects a person can act on (`GET /users/me/projects`,
 * #1237) — so without this the project pill and the Projects screen are
 * honestly empty. The role assignment is one a project's Members page lists.
 */
export async function assignProjectAdmin(zitadel: ConnectedZitadel, userId: string): Promise<void> {
  await withErrorBody(
    zitadel.api.createRoleAssignment(zitadel.handle.projectId, {
      user: { user_id: userId },
      role: "admin",
    }),
  );
}

/**
 * Claims the instance's project for the person signed in on `page`, through
 * the endpoints `zitadel claim` uses: `claim/init` with the project secret
 * from the test process, then `claim/complete` on the page's session cookie
 * and its CSRF token. The claimer is then admin through the owning team. A
 * project must be claimed before it assigns a role to a platform user (ADR 054 §4).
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
  // No bearer on this client: claim/complete authenticates by the cookie of
  // the console's session, which belongs to the platform project.
  const browser = createZitadelApi(new ZitadelClient({ baseUrl }));
  const headers = { origin, cookie: `${session.name}=${session.value}` };
  const { csrf_token } = await withErrorBody(browser.getMyPlatformSessionCsrfToken({ headers }));
  await withErrorBody(
    browser.completeProjectClaim(
      projectId,
      { challenge_id },
      { headers: { ...headers, [CSRF_HEADER]: csrf_token } },
    ),
  );
}

/**
 * Writes an identity provider connection to the instance's project. Writes
 * stay secret-only (#998), so a spec arranges one here rather than through the
 * read-only screen. The same slug again appends a revision, so a retried or
 * parallel test reuses the connection instead of failing on it. A save goes
 * live, and is refused while a variable it names has no value, so the
 * variables its client references are set first.
 */
export async function createIdpConnection(
  zitadel: ConnectedZitadel,
  idp: { slug: string; display_name: string; template?: string },
): Promise<{ id: string }> {
  await withErrorBody(
    zitadel.api.setVariables(zitadel.handle.projectId, {
      E2E_CLIENT_ID: "e2e-client",
      E2E_CLIENT_SECRET: { value: "e2e-secret", secret: true },
    }),
  );
  return withErrorBody(
    zitadel.api.publishConnection(zitadel.handle.projectId, {
      connection: {
        ...idp,
        protocol: "oidc",
        oidc: {
          issuer: "https://accounts.google.com",
          client_id: "${{ E2E_CLIENT_ID }}",
          client_secret: "${{ E2E_CLIENT_SECRET }}",
          scopes: ["openid", "profile", "email"],
        },
      },
    }),
  );
}

type SchemaDocument = Awaited<ReturnType<ConnectedZitadel["api"]["getSchema"]>>["schema"];

/**
 * Writes a schema cloned from the seeded one under its own `objectType`.
 * Sharing the seeded type would make the clone the newest revision of it, the
 * one other specs' Add user drawers pick from. `overrides` sit on top of the
 * seeded document, or are built from it; passing the same `objectType` twice
 * with other content mints a second revision of one schema, and the same
 * content again answers the same revision.
 */
export async function createSchemaFromSeed(
  zitadel: ConnectedZitadel,
  overrides: Record<string, unknown> | ((template: SchemaDocument) => Record<string, unknown>) = {},
): Promise<{ id: string }> {
  const { projectId, schemaId } = zitadel.handle;
  const { schema: template } = await zitadel.api.getSchema(projectId, schemaId);
  const extra = typeof overrides === "function" ? overrides(template) : overrides;
  return withErrorBody(
    zitadel.api.publishSchema(projectId, {
      ...template,
      objectType: `e2e-${randomUUID()}`,
      ...extra,
    }),
  );
}

/**
 * Awaits a call on `zitadel.api` and keeps the server's answer in a failure.
 * The client's `ApiError` message is only "POST … returned 409"; the body,
 * which says why, is a property the test report does not print.
 */
export async function withErrorBody<T>(call: Promise<T>): Promise<T> {
  try {
    return await call;
  } catch (error) {
    if (error instanceof Error && "body" in error) {
      throw new Error(`${error.message}: ${JSON.stringify(error.body)}`, { cause: error });
    }
    throw error;
  }
}

/**
 * Builds a release pinning the newest revision of every user schema and login
 * flow the instance seeds. Releases are assembled by the CLI from a
 * repository, so a spec arranges one here rather than through the read-only
 * screens. Returns the release id and the handles it pinned.
 */
export async function createRelease(
  zitadel: ConnectedZitadel,
  message: string,
): Promise<{ id: string; message: string; handles: string[] }> {
  const projectId = zitadel.handle.projectId;
  const [schemas, flows] = await Promise.all([
    withErrorBody(zitadel.api.listSchemas(projectId, { revisions: "latest" })),
    withErrorBody(zitadel.api.listFlowDefinitions(projectId, { revisions: "latest" })),
  ]);
  const release = await withErrorBody(
    zitadel.api.createRelease(projectId, {
      message,
      pointers: [
        ...schemas.schemas.map((schema) => ({ kind: "schema" as const, revision_id: schema.id })),
        ...flows.flow_definitions.map((flow) => ({
          kind: "flow_definition" as const,
          revision_id: flow.id,
        })),
      ],
    }),
  );
  return {
    id: release.id,
    message: release.metadata.message ?? "",
    handles: release.pointers.map((pointer) => pointer.handle),
  };
}

/**
 * Makes `origin` a primary origin of the instance's project and deploys the
 * release to every primary origin. The pattern stays: the project admits
 * loopback origins without one, so the console and the other specs, all on
 * localhost, are unaffected. Adding the same pattern again is idempotent.
 */
export async function deployToPrimary(
  zitadel: ConnectedZitadel,
  releaseId: string,
  origin: string,
): Promise<{ id: string }> {
  await addPrimaryOrigin(zitadel, origin);
  return withErrorBody(
    zitadel.api.createDeployment(zitadel.handle.projectId, {
      release_id: releaseId,
      targets: "primary",
    }),
  );
}

/**
 * Adds a primary origin to the instance's project. The console has no screen
 * for origins yet, and `primary` deploys need one to resolve to.
 */
export async function addPrimaryOrigin(zitadel: ConnectedZitadel, origin: string): Promise<void> {
  await withErrorBody(
    zitadel.api.addProjectOrigin(zitadel.handle.projectId, { pattern: origin, kind: "primary" }),
  );
}

/**
 * Builds a release unlike any other on the instance: it pins the seeded
 * schemas and flows plus a branding revision published here with a template
 * of its own. A release is one per pinned set, so two calls give two
 * releases, which is what a rollback or a revoke needs.
 */
export async function createDistinctRelease(
  zitadel: ConnectedZitadel,
  message: string,
): Promise<{ id: string; message: string }> {
  const projectId = zitadel.handle.projectId;
  const [schemas, flows, branding] = await Promise.all([
    withErrorBody(zitadel.api.listSchemas(projectId, { revisions: "latest" })),
    withErrorBody(zitadel.api.listFlowDefinitions(projectId, { revisions: "latest" })),
    withErrorBody(
      zitadel.api.publishBranding(projectId, {
        liquid_template: `<zl-page-shell>${message} {% mandatory_gates %}</zl-page-shell>`,
      }),
    ),
  ]);
  const release = await withErrorBody(
    zitadel.api.createRelease(projectId, {
      message,
      pointers: [
        ...schemas.schemas.map((schema) => ({ kind: "schema" as const, revision_id: schema.id })),
        ...flows.flow_definitions.map((flow) => ({
          kind: "flow_definition" as const,
          revision_id: flow.id,
        })),
        { kind: "branding" as const, revision_id: branding.id },
      ],
    }),
  );
  return { id: release.id, message: release.metadata.message ?? "" };
}

/**
 * Builds a release like {@link createRelease} that also pins OAuth settings
 * with the authorization server on. Those are published only by a release
 * build, so a build of the settings alone mints the revision first.
 */
export async function createOAuthRelease(
  zitadel: ConnectedZitadel,
  message: string,
): Promise<{ id: string }> {
  const projectId = zitadel.handle.projectId;
  const built = await withErrorBody(
    zitadel.api.buildRelease(projectId, { bundle: { oauth: { enabled: true } } }),
  );
  const oauth = built.pointers.find((pointer) => pointer.kind === "oauth");
  if (oauth === undefined) throw new Error("the OAuth build pinned no OAuth settings");
  const [schemas, flows] = await Promise.all([
    withErrorBody(zitadel.api.listSchemas(projectId, { revisions: "latest" })),
    withErrorBody(zitadel.api.listFlowDefinitions(projectId, { revisions: "latest" })),
  ]);
  const release = await withErrorBody(
    zitadel.api.createRelease(projectId, {
      message,
      pointers: [
        ...schemas.schemas.map((schema) => ({ kind: "schema" as const, revision_id: schema.id })),
        ...flows.flow_definitions.map((flow) => ({
          kind: "flow_definition" as const,
          revision_id: flow.id,
        })),
        { kind: "oauth" as const, revision_id: oauth.revision_id },
      ],
    }),
  );
  return { id: release.id };
}

/**
 * Registers an application through `POST /applications` with one confidential
 * client, as an integrator's backend would. Returns the application's id.
 */
export async function registerApplication(
  zitadel: ConnectedZitadel,
  slug: string,
): Promise<string> {
  const application = await withErrorBody(
    zitadel.api.publishApplication(zitadel.handle.projectId, {
      application: {
        slug,
        name: slug,
        clients: [
          {
            slug: "web",
            type: "confidential",
            grant_types: ["authorization_code"],
            redirect_uris: ["https://shop.e2e.acme.test/callback"],
          },
        ],
      },
    }),
  );
  return application.id;
}

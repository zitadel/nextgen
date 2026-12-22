import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { ownProject, resetPlatformStore, setupPlatformHandlers } from "@zitadel/api-mock/platform";
import { HttpResponse, http } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll } from "vitest";
import { z } from "zod";

import { ZitadelRuntime } from "@/lib/server";
import type { JsonObject } from "@/lib/zitadel";
import { toJsonObject } from "@/lib/zitadel/utils/json";
import { PREVIEW_PATTERN, PREVIEW_URL, PRIMARY_ORIGIN } from "@tests/helpers/records";
import { scratchDir } from "@tests/fixtures/scratch";

/** The platform the unit tests' msw server answers for. */
export const PLATFORM_URL = ZitadelRuntime.DEFAULT;

/**
 * POSTs to the mock platform as a project's secret, and returns the parsed
 * body.
 *
 * @param path - The API path, from the platform's root.
 * @param secret - The project secret to send as the bearer token, or `""`.
 * @param body - The request body, sent as JSON.
 * @returns The JSON object the platform answered with.
 */
async function callPlatform(path: string, secret: string, body: object): Promise<JsonObject> {
  const response = await fetch(`${PLATFORM_URL}${path}`, {
    method: "POST",
    headers: { "content-type": "application/json", authorization: `Bearer ${secret}` },
    body: JSON.stringify(body),
  });
  return toJsonObject(await response.json(), `The platform's answer to POST ${path}`);
}

/** What the platform answers a new project with, as far as these helpers read it. */
const CreatedProject = z.object({
  id: z.string(),
  project_secret: z.string(),
});

/** What the platform answers a new release or deployment with: its id. */
const Created = z.object({
  id: z.string(),
});

/** What the platform answers a published schema with: the revision a user or a release names. */
const PublishedRevision = z.object({
  revision_id: z.string(),
});

/**
 * A Next.js app directory bound to a project through `.zitadel/secret`. It is
 * removed when the test ends.
 */
export async function aProjectDirectory(
  prefix: string,
  project: { id: string; secret: string },
): Promise<string> {
  const cwd = await scratchDir(prefix);
  await mkdir(join(cwd, ".zitadel"), { recursive: true });
  await writeFile(join(cwd, "zitadel.json"), JSON.stringify({ framework: { id: "next" } }));
  await writeFile(
    join(cwd, ".zitadel/secret"),
    JSON.stringify({
      project_id: project.id,
      project_secret: project.secret,
      preview_secret: "pk",
      preview_origins: [],
      created_at: "2026-01-01T00:00:00.000Z",
    }),
  );
  return cwd;
}

/**
 * A new project on the mock with {@link PRIMARY_ORIGIN} as its primary origin.
 *
 * @param name - The project's name.
 * @returns The project's id and secret.
 */
async function aProjectWithPrimaryOrigin(name: string): Promise<{ id: string; secret: string }> {
  const { id, project_secret: secret } = CreatedProject.parse(
    await callPlatform("/projects", "", { name }),
  );
  await callPlatform(`/projects/${id}/origins`, secret, {
    pattern: PRIMARY_ORIGIN,
    kind: "primary",
  });

  return { id, secret };
}

/**
 * Publishes a user schema of the project on the mock.
 *
 * @param project - The project's id and secret.
 * @param objectType - The schema's object type.
 * @returns The id of the revision published.
 */
async function publishedRevision(
  project: { id: string; secret: string },
  objectType: string,
): Promise<string> {
  const published = PublishedRevision.parse(
    await callPlatform(`/projects/${project.id}/schemas`, project.secret, {
      kind: "user-schema",
      metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
      objectType,
      "x-auth-methods": { password: { enabled: true } },
    }),
  );

  return published.revision_id;
}

/**
 * Creates a release of the project on the mock that pins one schema revision.
 *
 * @param project - The project's id and secret.
 * @param revision - The schema revision the release pins.
 * @returns The release's id.
 */
async function createdRelease(
  project: { id: string; secret: string },
  revision: string,
): Promise<string> {
  const created = Created.parse(
    await callPlatform(`/projects/${project.id}/releases`, project.secret, {
      pointers: [{ kind: "schema", revision_id: revision }],
    }),
  );

  return created.id;
}

/**
 * Creates a deployment of a release on the mock.
 *
 * @param project - The project's id and secret.
 * @param releaseId - The release to make live.
 * @param body - Where to make it live, as the API takes it: its targets and a preview's ttl.
 * @returns The deployment's id.
 */
async function createdDeployment(
  project: { id: string; secret: string },
  releaseId: string,
  body: object,
): Promise<string> {
  const created = Created.parse(
    await callPlatform(`/projects/${project.id}/deployments`, project.secret, {
      release_id: releaseId,
      ...body,
    }),
  );

  return created.id;
}

/**
 * A project on the mock with two deploys to one primary origin, its
 * directory, the second deployment's id and the schema revision the first pins.
 * The caller removes the directory.
 *
 * @param prefix - The project's name, and the prefix of its directory.
 * @returns The directory, the id of the deployment a rollback would undo, and
 * the schema revision it would restore.
 */
export async function aProjectWithTwoDeploys(
  prefix: string,
): Promise<{ cwd: string; undone: string; restored: string }> {
  const project = await aProjectWithPrimaryOrigin(prefix);
  const restored = await publishedRevision(project, "customer");
  const replacing = await publishedRevision(project, "employee");
  await createdDeployment(project, await createdRelease(project, restored), { targets: "primary" });
  const undone = await createdDeployment(project, await createdRelease(project, replacing), {
    targets: "primary",
  });

  return { cwd: await aProjectDirectory(prefix, project), undone, restored };
}

/**
 * The kinds of origin a release can be served on.
 */
type OriginKind = "primary" | "preview";

/**
 * A project on the mock with one release live on a primary origin, on a
 * preview URL, or on both, its directory, and the deployments that serve it.
 * The directory is made last, so a failure while arranging leaves none behind.
 *
 * @param prefix - The project's name, and the prefix of its directory.
 * @param served - Where the release is live.
 * @param more - Further origins the release is live on: `primaries` are
 * patterns of primary origins that a primary deployment serves, `previews` are
 * URLs the preview deployment serves (each must match the preview pattern).
 * @returns The directory, the release, and `deploymentOn`, which names the
 * deployment serving the release on an origin kind and throws for a kind it
 * was not put live on. The caller removes the directory.
 */
export async function aReleaseServedOn(
  prefix: string,
  served: { primary: boolean; preview: boolean },
  more: { primaries?: readonly string[]; previews?: readonly string[] } = {},
): Promise<{ cwd: string; releaseId: string; deploymentOn(kind: OriginKind): string }> {
  const project = await aProjectWithPrimaryOrigin(prefix);
  await Promise.all([
    ...(more.primaries ?? []).map((pattern) => {
      return callPlatform(`/projects/${project.id}/origins`, project.secret, {
        pattern,
        kind: "primary",
      });
    }),
    callPlatform(`/projects/${project.id}/origins`, project.secret, {
      pattern: PREVIEW_PATTERN,
      kind: "preview",
    }),
  ]);
  const releaseId = await createdRelease(project, await publishedRevision(project, "customer"));
  const deployments: Partial<Record<OriginKind, string>> = {};
  if (served.primary) {
    deployments.primary = await createdDeployment(project, releaseId, { targets: "primary" });
  }
  if (served.preview) {
    deployments.preview = await createdDeployment(project, releaseId, {
      targets: [PREVIEW_URL, ...(more.previews ?? [])],
      ttl: "PT168H",
    });
  }
  const cwd = await aProjectDirectory(prefix, project);

  return {
    cwd,
    releaseId,
    /**
     * The deployment serving the release on an origin kind.
     *
     * @param kind - The origin kind.
     * @returns The deployment's ID.
     * @throws Error when the release was not put live on that kind.
     */
    deploymentOn(kind: OriginKind): string {
      const deployment = deployments[kind];
      if (deployment === undefined) {
        throw new Error(`The release is not served on a ${kind} origin`);
      }

      return deployment;
    },
  };
}

/** The identifier of the one member {@link aTeamWithOneMember} adds. */
export const MEMBER_IDENTIFIER = "ada@example.com";

/** The name of the team {@link aTeamWithOneMember} makes. */
export const TEAM_NAME = "Support";

/**
 * A project on the mock holding team {@link TEAM_NAME} with one member,
 * {@link MEMBER_IDENTIFIER}, and its directory.
 *
 * @param prefix - The project's name, and the prefix of its directory.
 * @param options - Whether the team owns its project, which makes its one
 * member the last owner the server refuses to remove, and whether that member
 * has an identifier; one made with `identified: false` has none.
 * @returns The directory, and the project's, the team's and the member's ids.
 * The caller removes the directory.
 */
export async function aTeamWithOneMember(
  prefix: string,
  options: { owning: boolean; identified?: boolean },
): Promise<{ cwd: string; projectId: string; teamId: string; userId: string }> {
  const { id, project_secret: secret } = CreatedProject.parse(
    await callPlatform("/projects", "", { name: prefix }),
  );
  const schema = await publishedRevision({ id, secret }, prefix);
  const [user, team] = await Promise.all([
    callPlatform(`/projects/${id}/users`, secret, {
      schema,
      attributes: options.identified === false ? {} : { email: MEMBER_IDENTIFIER },
    }),
    callPlatform(`/projects/${id}/teams`, secret, { name: TEAM_NAME }),
  ]);
  const userId = Created.parse(user).id;
  const teamId = Created.parse(team).id;
  await callPlatform(`/projects/${id}/teams/${teamId}/memberships`, secret, { user_id: userId });
  if (options.owning) {
    ownProject(teamId);
  }
  const cwd = await aProjectDirectory(prefix, { id, secret });

  return { cwd, projectId: id, teamId, userId };
}

/**
 * Answers the live deployment list in two pages: a live preview first, and
 * `primary` only behind the cursor, so a read of the first page alone misses it.
 */
export function liveAcrossTwoPages(primary: { id: string; release_id: string }) {
  return http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/deployments`, ({ request }) => {
    const query = new URL(request.url).searchParams;
    if (query.get("live") !== "true") {
      return undefined;
    }
    return HttpResponse.json(
      query.get("page_token") === "p2"
        ? {
            deployments: [
              {
                ...primary,
                kind: "primary",
                targets: [{ origin: PRIMARY_ORIGIN }],
                metadata: { reason: "deploy" },
                deployed_at: "2026-01-01T00:00:00.000Z",
              },
            ],
            next_page_token: null,
          }
        : {
            deployments: [
              {
                id: "dep_preview",
                release_id: "rel_preview",
                kind: "preview",
                targets: [{ origin: "https://pr-1.acme.com" }],
                metadata: { reason: "deploy" },
                deployed_at: "2026-01-02T00:00:00.000Z",
              },
            ],
            next_page_token: "p2",
          },
    );
  });
}

/**
 * An msw server answering as the mock platform for the calling suite. The
 * directories {@link aProjectDirectory} makes are removed when their test ends.
 *
 * @returns The server, to add per-test handlers to with `server.use`.
 */
export function usePlatformServer(): { server: ReturnType<typeof setupServer> } {
  const server = setupServer(...setupPlatformHandlers());
  beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
  afterAll(() => server.close());
  afterEach(() => {
    server.resetHandlers();
    resetPlatformStore();
  });
  return { server };
}

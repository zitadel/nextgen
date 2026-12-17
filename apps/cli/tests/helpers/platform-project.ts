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
import { aLiveConfiguration, PRIMARY_ORIGIN } from "@tests/helpers/records";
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

/** What the platform answers a new resource with: its id. */
const Created = z.object({
  id: z.string(),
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
 * A project on the mock with {@link PRIMARY_ORIGIN} as its primary origin,
 * so a deploy has somewhere to land, and its directory. The caller removes
 * the directory.
 *
 * @param prefix - The project's name, and the prefix of its directory.
 * @returns The directory.
 */
export async function aProjectReadyToDeploy(prefix: string): Promise<{ cwd: string }> {
  const project = await aProjectWithPrimaryOrigin(prefix);

  return { cwd: await aProjectDirectory(prefix, project) };
}

/**
 * Answers the read of what a project serves with a configuration holding
 * `resources`, in that order.
 *
 * @param resources - The resources the project serves.
 * @param revision - The revision that serves them.
 * @returns The handler.
 */
export function servingConfiguration(
  resources: readonly { kind: "schema"; handle: string; revision_id: string }[],
  revision = `sha256:${"0".repeat(64)}`,
) {
  return http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/configuration`, () => {
    return HttpResponse.json(aLiveConfiguration({ revision, resources: [...resources] }));
  });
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
  const schema = Created.parse(
    await callPlatform(`/projects/${id}/schemas`, secret, {
      kind: "user-schema",
      metaSchema: "https://zitadel.com/schemas/v1/user-schema.json",
      objectType: prefix,
      "x-auth-methods": { password: { enabled: true } },
    }),
  );
  const [user, team] = await Promise.all([
    callPlatform(`/projects/${id}/users`, secret, {
      schema: schema.id,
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

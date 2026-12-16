import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import {
  DEFAULT_SCHEMA_CONFIG_PATH,
  getDefaultHumanUserSchemaBody,
} from "@zitadel/config/defaults";
import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";

import {
  aProjectWithTwoDeploys,
  PLATFORM_URL,
  usePlatformServer,
} from "@tests/helpers/platform-project";
import { PRIMARY_ORIGIN } from "@tests/helpers/records";
import { parseJson, runCliForTest } from "@tests/helpers/run-cli";

/** The revision the project serves when the deploy reads it. */
const LIVE_REVISION = `sha256:${"a".repeat(64)}`;

/** The revision another deploy made live in the meantime. */
const RACED_REVISION = `sha256:${"b".repeat(64)}`;

/** Answers the read of what the project serves with {@link LIVE_REVISION}. */
function servingTheLiveRevision() {
  return http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/configuration`, () => {
    return HttpResponse.json({
      revision: LIVE_REVISION,
      applied_at: "2026-01-01T00:00:00.000Z",
      message: null,
      resources: [],
    });
  });
}

describe("deploy", () => {
  const { server } = usePlatformServer();

  it("guards the deploy with the revision the project served when it was checked", async () => {
    const project = await aProjectWithTwoDeploys("zitadel-deploy-");
    await mkdir(join(project.cwd, ".zitadel/schemas"), { recursive: true });
    await writeFile(
      join(project.cwd, DEFAULT_SCHEMA_CONFIG_PATH),
      JSON.stringify(getDefaultHumanUserSchemaBody()),
    );
    const guards: unknown[] = [];
    server.use(
      servingTheLiveRevision(),
      http.put<never, { expected_revision?: string | null }>(
        `${PLATFORM_URL}/api/v1/projects/:projectId/configuration`,
        async ({ request }) => {
          const body = await request.clone().json();
          guards.push(body.expected_revision);
          return HttpResponse.json({
            revision: RACED_REVISION,
            previous_revision: LIVE_REVISION,
            changed: true,
            dry_run: false,
            changes: [],
            origins: [PRIMARY_ORIGIN],
            release_id: "rel_1",
            deployment_id: "dep_1",
          });
        },
      ),
    );

    await runCliForTest([
      "deploy",
      "-m",
      "test",
      "--cwd",
      project.cwd,
      "--server",
      PLATFORM_URL,
      "--json",
    ]);

    expect(guards).toEqual([LIVE_REVISION]);
  });

  it("reports the revision that raced in on a conflict", async () => {
    const project = await aProjectWithTwoDeploys("zitadel-deploy-");
    await mkdir(join(project.cwd, ".zitadel/schemas"), { recursive: true });
    await writeFile(
      join(project.cwd, DEFAULT_SCHEMA_CONFIG_PATH),
      JSON.stringify(getDefaultHumanUserSchemaBody()),
    );
    server.use(
      servingTheLiveRevision(),
      http.put(`${PLATFORM_URL}/api/v1/projects/:projectId/configuration`, () =>
        HttpResponse.json(
          {
            code: "cfg.conflict",
            message: "the project serves another revision",
            details: { revision: RACED_REVISION },
          },
          { status: 409 },
        ),
      ),
    );

    const res = await runCliForTest([
      "deploy",
      "-m",
      "test",
      "--cwd",
      project.cwd,
      "--server",
      PLATFORM_URL,
      "--json",
    ]);

    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CONFLICT",
      details: { current_revision: RACED_REVISION },
    });
  });
});

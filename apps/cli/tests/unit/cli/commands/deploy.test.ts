import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import {
  DEFAULT_SCHEMA_CONFIG_PATH,
  getDefaultHumanUserSchemaBody,
} from "@zitadel/config/defaults";
import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";

import {
  aProjectReadyToDeploy,
  PLATFORM_URL,
  usePlatformServer,
} from "@tests/helpers/platform-project";
import { PRIMARY_ORIGIN } from "@tests/helpers/records";
import { parseJson, runCliForTest } from "@tests/helpers/run-cli";

/** The version the project serves when the deploy reads it. */
const LIVE_VERSION = "dep_live";

/** The version another save made live in the meantime. */
const RACED_VERSION = "dep_raced";

/** The version the deploy makes live. */
const APPLIED_VERSION = "dep_applied";

/** What a deploy sends, as far as these tests read it. */
type Sent = {
  expected_version?: string | null;
  force?: boolean;
  strict?: boolean;
};

/** Answers the read of what the project serves with {@link LIVE_VERSION}. */
function servingTheLiveVersion() {
  return http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/configuration`, () => {
    return HttpResponse.json({
      version: LIVE_VERSION,
      applied_at: "2026-01-01T00:00:00.000Z",
      message: null,
      resources: [],
    });
  });
}

/** The answer of an apply that went live. */
function applied(warnings: readonly Record<string, string>[] = []) {
  return HttpResponse.json({
    version: APPLIED_VERSION,
    live: true,
    changed: true,
    changes: [],
    resources: ["schema/human-user"],
    origins: [PRIMARY_ORIGIN],
    warnings,
  });
}

/**
 * Answers every apply with `answer`, keeping what each one sent.
 *
 * @param answer - The answer to the apply, given the bodies sent so far.
 * @returns The handler and the bodies it was sent.
 */
function applying(answer: (sent: readonly Sent[]) => Response) {
  const sent: Sent[] = [];
  const handler = http.post<never, Sent>(
    `${PLATFORM_URL}/api/v1/projects/:projectId/apply`,
    async ({ request }) => {
      sent.push(await request.clone().json());
      return answer(sent);
    },
  );
  return { handler, sent };
}

/** A project with one schema to deploy. */
async function aProjectWithASchema() {
  const project = await aProjectReadyToDeploy("zitadel-deploy-");
  await mkdir(join(project.cwd, ".zitadel/schemas"), { recursive: true });
  await writeFile(
    join(project.cwd, DEFAULT_SCHEMA_CONFIG_PATH),
    JSON.stringify(getDefaultHumanUserSchemaBody()),
  );
  return project;
}

/** Deploys the project as an agent does: no terminal, JSON out. */
function deploying(cwd: string, flags: readonly string[] = []) {
  return runCliForTest([
    "deploy",
    "-m",
    "test",
    "--cwd",
    cwd,
    "--server",
    PLATFORM_URL,
    "--json",
    ...flags,
  ]);
}

describe("deploy", () => {
  const { server } = usePlatformServer();

  it("guards the deploy with the version the project served when it was checked", async () => {
    const project = await aProjectWithASchema();
    const apply = applying(() => applied());
    server.use(servingTheLiveVersion(), apply.handler);

    await deploying(project.cwd);

    expect(apply.sent.map((body) => body.expected_version)).toEqual([LIVE_VERSION]);
  });

  it("reports the version it made live and where", async () => {
    const project = await aProjectWithASchema();
    server.use(servingTheLiveVersion(), applying(() => applied()).handler);

    const res = await deploying(project.cwd);

    expect(parseJson(res.stdout)).toMatchObject({
      status: "ok",
      data: { version: APPLIED_VERSION, changed: true, origins: [PRIMARY_ORIGIN] },
    });
  });

  it("reports the version that raced in on a conflict", async () => {
    const project = await aProjectWithASchema();
    server.use(
      servingTheLiveVersion(),
      http.post(`${PLATFORM_URL}/api/v1/projects/:projectId/apply`, () =>
        HttpResponse.json(
          {
            code: "integrity.version_conflict",
            message: "another save changed what is live",
            details: { details: { version: RACED_VERSION } },
          },
          { status: 409 },
        ),
      ),
    );

    const res = await deploying(project.cwd);

    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CONFLICT",
      details: { current_version: RACED_VERSION },
    });
  });

  describe("over what was changed through the API or the console", () => {
    const overwriting = () =>
      applying((sent) =>
        sent.at(-1)?.force === true
          ? applied()
          : HttpResponse.json(
              {
                code: "integrity.would_overwrite",
                message: "the save would overwrite changes made outside the files",
                details: {
                  details: {
                    failures: [
                      {
                        resource: "schema/human-user",
                        rule: "changed_outside_apply",
                        message: "changed through the API or the console since it was applied",
                      },
                    ],
                  },
                },
              },
              { status: 409 },
            ),
      );

    it("deploys nothing without --force when nobody can be asked", async () => {
      const project = await aProjectWithASchema();
      const apply = overwriting();
      server.use(servingTheLiveVersion(), apply.handler);

      const res = await deploying(project.cwd);

      expect(parseJson(res.stdout)).toMatchObject({ code: "E_CONFIRMATION_REQUIRED" });
      expect(apply.sent.map((body) => body.force)).toEqual([undefined]);
    });

    it("overwrites with --force, asking the server only once it has been told", async () => {
      const project = await aProjectWithASchema();
      const apply = overwriting();
      server.use(servingTheLiveVersion(), apply.handler);

      await deploying(project.cwd, ["--force"]);

      expect(
        apply.sent.map((body) => ({ force: body.force, expected: body.expected_version })),
      ).toEqual([
        { force: undefined, expected: LIVE_VERSION },
        { force: true, expected: LIVE_VERSION },
      ]);
    });
  });

  it("asks the server to refuse on a warning under --strict", async () => {
    const project = await aProjectWithASchema();
    const apply = applying(() => applied());
    server.use(servingTheLiveVersion(), apply.handler);

    await deploying(project.cwd, ["--strict"]);

    expect(apply.sent.map((body) => body.strict)).toEqual([true]);
  });

  it("names each resource the server refused, and why", async () => {
    const project = await aProjectWithASchema();
    const failures = [
      {
        resource: "flow_definition/default-login",
        rule: "required_field_not_collected",
        field: "phone_number",
        message: "no step collects the required field phone_number",
      },
    ];
    server.use(
      servingTheLiveVersion(),
      http.post(`${PLATFORM_URL}/api/v1/projects/:projectId/apply`, () =>
        HttpResponse.json(
          {
            code: "integrity.would_break",
            message: "the change was not saved",
            details: { details: { failures } },
          },
          { status: 422 },
        ),
      ),
    );

    const res = await deploying(project.cwd);

    expect(parseJson(res.stdout)).toMatchObject({
      status: "error",
      code: "E_VALIDATION",
      message:
        "Not deployed. It would break:\n  flow_definition/default-login phone_number: no step collects the required field phone_number (required_field_not_collected)",
      details: { failures },
    });
  });

  it("reports what the server warns about, and deploys anyway", async () => {
    const project = await aProjectWithASchema();
    const warning = {
      resource: "flow_definition/default-login",
      rule: "required_field_not_collected",
      field: "phone_number",
      message: "no step collects the required field phone_number",
    };
    server.use(servingTheLiveVersion(), applying(() => applied([warning])).handler);

    const res = await deploying(project.cwd);

    expect(parseJson(res.stdout)).toMatchObject({
      status: "ok",
      data: { version: APPLIED_VERSION, warnings: [warning] },
      warnings: [
        "flow_definition/default-login: no step collects the required field phone_number (required_field_not_collected)",
      ],
    });
  });
});

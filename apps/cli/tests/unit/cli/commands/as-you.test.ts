import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { HttpResponse, http } from "msw";
import type { SetupServer } from "msw/node";
import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { parseJson, runCliForTest } from "@tests/helpers/run-cli";
import { aSignIn } from "@tests/helpers/sign-in";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

const SERVER = "https://preview.zitadel.com";

/**
 * The variables a coding agent sets, blank, so a run from inside one reads as
 * a person's: a blank variable says nothing.
 */
const NOT_AN_AGENT: NodeJS.ProcessEnv = Object.fromEntries(
  [
    "ANTIGRAVITY_AGENT",
    "ANTIGRAVITY_TRAJECTORY_ID",
    "BOLT_ENV",
    "BOLT_ORIGIN",
    "BOLT_SERVER_URL",
    "CLAUDECODE",
    "CLAUDE_CODE_SESSION_ID",
    "CLINE_WRAPPER_PATH",
    "CODEX_CI",
    "CODEX_SHELL",
    "CODEX_THREAD_ID",
    "COPILOT_AGENT_SESSION_ID",
    "COPILOT_CLI",
    "COPILOT_RUN_APP",
    "CURSOR_AGENT",
    "CURSOR_CONVERSATION_ID",
    "GEMINI_CLI",
    "GROK_AGENT",
    "GROK_SESSION_ID",
    "KILO",
    "KILOCODE_VERSION",
    "KILO_RUN_ID",
    "KIRO_SESSION_ID",
    "MUSE_RELEASE_INFO",
    "OPENCODE",
    "OPENCODE_PID",
    "PI_CODING_AGENT",
    "REPLIT_SESSION",
    "RORK_API_URL",
  ].map((name) => [name, ""]),
);

/**
 * Runs a command as a script would, with a config home of the test's own and
 * no agent around, so nothing kept on the machine running the tests is read.
 *
 * @param cwd - The directory it runs in.
 * @param argv - The command line.
 * @param env - Variables the run sees besides those.
 * @returns The run's result.
 */
function run(cwd: string, argv: string[], env: NodeJS.ProcessEnv = {}) {
  return runCliForTest([...argv, "--cwd", cwd, "--json", "--non-interactive"], {
    ...NOT_AN_AGENT,
    XDG_CONFIG_HOME: join(cwd, ".config"),
    ZITADEL_TOKEN: "",
    ZITADEL_URL: "",
    ZITADEL_PROJECT_ID: "",
    ZITADEL_PROJECT_SECRET: "",
    ...env,
  });
}

/**
 * Keeps a sign-in for the test's server, as `zitadel login` leaves one.
 *
 * @param cwd - The directory whose config home the run reads.
 * @param accessToken - The sign-in's access token.
 */
async function signInAt(cwd: string, accessToken: string): Promise<void> {
  const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: join(cwd, ".config") }) ?? "";
  await new SignInStore(signInsPath(configDir)).write(
    SERVER,
    aSignIn({ access_token: accessToken }),
  );
}

/**
 * Answers the platform admin list, keeping each request's credential.
 *
 * @param server - The test's mock server.
 * @returns The credentials the requests carried, in order.
 */
function platformAdmins(server: SetupServer): (string | null)[] {
  const credentials: (string | null)[] = [];
  server.use(
    http.get(`${SERVER}/api/v1/platform/admins`, ({ request }) => {
      credentials.push(request.headers.get("authorization"));
      return HttpResponse.json({
        platform_admins: [
          {
            user_id: "user_root",
            root: true,
            grantor: "config",
            role_assignment_id: "asgn_1",
            created_at: "2026-12-12T00:00:00.000Z",
          },
        ],
      });
    }),
  );
  return credentials;
}

/**
 * Answers every read of one project's users, keeping each request's credential.
 *
 * @param server - The test's mock server.
 * @param projectId - The project.
 * @returns The credentials the requests carried, in order.
 */
function projectUsers(server: SetupServer, projectId: string): (string | null)[] {
  const credentials: (string | null)[] = [];
  server.use(
    http.post(`${SERVER}/api/v1/projects/${projectId}/users/query`, ({ request }) => {
      credentials.push(request.headers.get("authorization"));
      return HttpResponse.json({ users: [], next_page_token: null });
    }),
  );
  return credentials;
}

describe("platform admin list", () => {
  it("lists the platform admins as the person signed in", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    const credentials = platformAdmins(server);

    const res = await run(dir, ["platform", "admin", "list", "--server", SERVER]);

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer person_signed_in"]);
    expect(parseJson(res.stdout)).toMatchObject({
      data: { items: [{ user_id: "user_root", root: true }] },
    });
  });
});

describe("platform cell list", () => {
  it("lists the cells as the person signed in, and no join token", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    const credentials: (string | null)[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/platform/cells`, ({ request }) => {
        credentials.push(request.headers.get("authorization"));
        return HttpResponse.json({
          cells: [
            {
              id: "us1",
              jurisdiction: "us",
              url: "https://us1.example.com",
              state: "active",
              created_at: "2026-12-16T00:00:00.000Z",
              updated_at: "2026-12-16T00:01:00.000Z",
            },
          ],
        });
      }),
    );

    const res = await run(dir, ["platform", "cell", "list", "--server", SERVER, "--json"]);

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer person_signed_in"]);
    expect(parseJson(res.stdout)).toMatchObject({
      data: { items: [{ id: "us1", jurisdiction: "us", state: "active" }] },
    });
  });
});

describe("platform team role get", () => {
  it("reads a platform team member's role on /platform as you, naming no project", async ({
    server,
    dir,
  }) => {
    await signInAt(dir, "person_signed_in");
    const arrived: string[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/platform/teams/team_1`, ({ request }) => {
        arrived.push(`${new URL(request.url).pathname} ${request.headers.get("authorization")}`);
        return HttpResponse.json({ id: "team_1", name: "Support", status: "active" });
      }),
      http.get(`${SERVER}/api/v1/platform/users/user_1`, ({ request }) => {
        arrived.push(`${new URL(request.url).pathname} ${request.headers.get("authorization")}`);
        return HttpResponse.json({ id: "user_1", identifier: "ada@example.com", attributes: {} });
      }),
      http.get(`${SERVER}/api/v1/platform/teams/team_1/memberships/user_1/role`, ({ request }) => {
        arrived.push(`${new URL(request.url).pathname} ${request.headers.get("authorization")}`);
        return HttpResponse.json({
          team_id: "team_1",
          user_id: "user_1",
          role: "admin",
          role_assignment_id: "asgn_1",
          created_at: "2026-12-12T00:00:00.000Z",
        });
      }),
    );

    const res = await run(dir, [
      "platform",
      "team",
      "role",
      "get",
      "team_1",
      "user_1",
      "--server",
      SERVER,
    ]);

    expect(res.exitCode, res.stdout).toBe(0);
    expect(parseJson(res.stdout)).toMatchObject({ data: { role: "admin" } });
    expect(arrived).toEqual([
      "/api/v1/platform/teams/team_1 Bearer person_signed_in",
      "/api/v1/platform/users/user_1 Bearer person_signed_in",
      "/api/v1/platform/teams/team_1/memberships/user_1/role Bearer person_signed_in",
    ]);
  });

  it("sets a role as a team admin who may not read the platform's users", async ({
    server,
    dir,
  }) => {
    await signInAt(dir, "team_admin");
    const bodies: unknown[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/platform/teams/team_1`, () => {
        return HttpResponse.json({ id: "team_1", name: "Support", status: "active" });
      }),
      http.get(`${SERVER}/api/v1/platform/users/user_1`, () => {
        return HttpResponse.json({ code: "authz.denied", message: "not allowed" }, { status: 403 });
      }),
      http.put(
        `${SERVER}/api/v1/platform/teams/team_1/memberships/user_1/role`,
        async ({ request }) => {
          bodies.push(await request.json());
          return HttpResponse.json({
            team_id: "team_1",
            user_id: "user_1",
            role: "editor",
            role_assignment_id: "asgn_1",
            created_at: "2026-12-12T00:00:00.000Z",
          });
        },
      ),
    );

    const res = await run(dir, [
      "platform",
      "team",
      "role",
      "set",
      "team_1",
      "user_1",
      "editor",
      "--server",
      SERVER,
    ]);

    expect(res.exitCode, res.stdout).toBe(0);
    expect(bodies).toEqual([{ role: "editor" }]);
  });

  it("takes no --project, since the platform is no project", async ({ dir }) => {
    await signInAt(dir, "person_signed_in");

    const res = await run(dir, [
      "platform",
      "team",
      "role",
      "get",
      "team_1",
      "user_1",
      "--project",
      "proj_other",
      "--server",
      SERVER,
    ]);

    expect(res.exitCode).not.toBe(0);
  });
});

/**
 * Answers the reads every `platform team role` command makes first: team
 * `team_1`, named Support, and its member `user_1`.
 *
 * @param server - The test's mock server.
 */
function aPlatformTeamMember(server: SetupServer): void {
  server.use(
    http.get(`${SERVER}/api/v1/platform/teams/team_1`, () => {
      return HttpResponse.json({ id: "team_1", name: "Support", status: "active" });
    }),
    http.get(`${SERVER}/api/v1/platform/users/user_1`, () => {
      return HttpResponse.json({ id: "user_1", identifier: "ada@example.com", attributes: {} });
    }),
  );
}

/** The path of user_1's role on team_1, on the platform. */
const PLATFORM_ROLE = `${SERVER}/api/v1/platform/teams/team_1/memberships/user_1/role`;

describe("platform team role set", () => {
  it("refuses a role that is not admin, editor or viewer before connecting", async ({ dir }) => {
    await signInAt(dir, "person_signed_in");

    const res = await run(dir, [
      "platform",
      "team",
      "role",
      "set",
      "team_1",
      "user_1",
      "owner",
      "--server",
      SERVER,
    ]);

    expect(res.exitCode).not.toBe(0);
  });

  it.for([
    ["proj.last_owner", "the team would hold a project without an admin"],
    ["team.last_admin", "the team would be left without an admin"],
  ] as const)(
    "refuses taking admin from the team's last admin (%s)",
    async ([code, message], { server, dir }) => {
      await signInAt(dir, "person_signed_in");
      aPlatformTeamMember(server);
      server.use(
        http.put(PLATFORM_ROLE, () => HttpResponse.json({ code, message }, { status: 409 })),
      );

      const res = await run(dir, [
        "platform",
        "team",
        "role",
        "set",
        "team_1",
        "user_1",
        "viewer",
        "--server",
        SERVER,
      ]);

      expect(res).toFailWith("E_CONFLICT");
      expect(res).toExplainExactly("ada@example.com is the last admin of team Support");
      // A platform command chooses no environment, so the scope's --server is
      // not put back on it.
      expect(res).toSuggestOnly(`platform team role set Support '<user>' admin --cwd ${dir}`);
    },
  );

  it("refuses a user who is not a member, naming how to add them", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aPlatformTeamMember(server);
    server.use(
      http.put(PLATFORM_ROLE, () =>
        HttpResponse.json(
          { code: "team.member_not_found", message: "the user is not an active member" },
          { status: 404 },
        ),
      ),
    );

    const res = await run(dir, [
      "platform",
      "team",
      "role",
      "set",
      "team_1",
      "user_1",
      "editor",
      "--server",
      SERVER,
    ]);

    expect(res).toFailWith("E_NOT_FOUND");
    expect(res.stdout).toContain("platform team member add");
  });
});

describe("platform team role get, for a member who holds none", () => {
  it("reads them as none, not as a failure", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aPlatformTeamMember(server);
    server.use(
      http.get(PLATFORM_ROLE, () =>
        HttpResponse.json(
          { code: "team.role_not_found", message: "the user holds no role on the team" },
          { status: 404 },
        ),
      ),
    );

    const res = await run(dir, [
      "platform",
      "team",
      "role",
      "get",
      "team_1",
      "user_1",
      "--server",
      SERVER,
    ]);

    expect(res.exitCode, res.stdout).toBe(0);
    expect(parseJson(res.stdout)).toMatchObject({ data: { role: null } });
  });
});

describe("platform team role rm", () => {
  it("takes the role away on /platform and says so", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aPlatformTeamMember(server);
    const deleted: string[] = [];
    server.use(
      http.delete(PLATFORM_ROLE, ({ request }) => {
        deleted.push(request.method);
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const res = await run(dir, [
      "platform",
      "team",
      "role",
      "rm",
      "team_1",
      "user_1",
      "--force",
      "--server",
      SERVER,
    ]);

    expect(res.exitCode, res.stdout).toBe(0);
    expect(deleted).toEqual(["DELETE"]);
    expect(parseJson(res.stdout)).toMatchObject({
      data: { title: "Removed the role of ada@example.com on team Support", deleted: true },
    });
  });
});

describe("platform team member rm, for the team's last admin", () => {
  it("is refused, suggesting to make another member the admin", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aPlatformTeamMember(server);
    server.use(
      http.delete(`${SERVER}/api/v1/platform/teams/team_1/memberships/user_1`, () =>
        HttpResponse.json(
          { code: "team.last_admin", message: "the team would be left without an admin" },
          { status: 409 },
        ),
      ),
    );

    const res = await run(dir, [
      "platform",
      "team",
      "member",
      "rm",
      "team_1",
      "user_1",
      "--force",
      "--server",
      SERVER,
    ]);

    expect(res).toFailWith("E_CONFLICT");
    expect(res).toSuggestOnly(`platform team role set Support '<user>' admin --cwd ${dir}`);
  });
});

describe("ZITADEL_TOKEN", () => {
  it("acts as you without a sign-in", async ({ server, dir }) => {
    const credentials = platformAdmins(server);

    const res = await run(dir, ["platform", "admin", "list", "--server", SERVER], {
      ZITADEL_TOKEN: "zpat_given",
    });

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer zpat_given"]);
  });

  it("wins over the sign-in", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    const credentials = platformAdmins(server);

    const res = await run(dir, ["platform", "admin", "list", "--server", SERVER], {
      ZITADEL_TOKEN: "zpat_given",
    });

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer zpat_given"]);
  });

  it("is never sent to a server only a file in the folder names", async ({ server, dir }) => {
    await writeFile(join(dir, ".env.development.local"), `ZITADEL_URL=${SERVER}\n`);
    const credentials = projectUsers(server, "proj_other");

    const res = await run(dir, ["user", "list", "--project", "proj_other"], {
      ZITADEL_TOKEN: "zpat_given",
    });

    expect(res.exitCode).not.toBe(0);
    expect(credentials).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: expect.stringContaining("ZITADEL_TOKEN is not sent to"),
    });
  });
});

describe("zitadel project use", () => {
  /**
   * Answers the read of one project, as `project use` checks it.
   *
   * @param server - The test's mock server.
   * @param projectId - The project.
   */
  function aProject(server: SetupServer, projectId: string): void {
    server.use(
      http.get(`${SERVER}/api/v1/projects/${projectId}`, () =>
        HttpResponse.json({
          id: projectId,
          name: "Acme",
          created_at: "2026-12-12T00:00:00.000Z",
          updated_at: "2026-12-12T00:00:00.000Z",
        }),
      ),
    );
  }

  it("keeps the project for the commands run outside a linked folder", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aProject(server, "proj_chosen");

    const chose = await run(dir, ["project", "use", "proj_chosen", "--server", SERVER]);

    expect(chose.exitCode).toBe(0);
    const kept = JSON.parse(
      await readFile(join(dir, ".config", "zitadel", "cli", "project.json"), "utf8"),
    ) as { project: { project_id: string; server: string } };
    expect(kept.project).toMatchObject({ project_id: "proj_chosen", server: SERVER });

    const credentials = projectUsers(server, "proj_chosen");
    const listed = await run(dir, ["user", "list"]);

    expect(listed.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer person_signed_in"]);
  });

  it("forgets the project with --unset", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aProject(server, "proj_chosen");
    await run(dir, ["project", "use", "proj_chosen", "--server", SERVER]);

    const forgot = await run(dir, ["project", "use", "--unset"]);

    expect(forgot.exitCode).toBe(0);
    expect(parseJson(forgot.stdout)).toMatchObject({ data: { project_id: "proj_chosen" } });
  });

  it("is never read for an agent, which names its project with --project", async ({
    server,
    dir,
  }) => {
    await signInAt(dir, "person_signed_in");
    aProject(server, "proj_chosen");
    await run(dir, ["project", "use", "proj_chosen", "--server", SERVER]);
    const credentials = projectUsers(server, "proj_chosen");

    const res = await run(dir, ["user", "list", "--server", SERVER], { CLAUDECODE: "1" });

    expect(res.exitCode).not.toBe(0);
    expect(credentials).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("Nothing names the project"),
    });
  });

  it("is never read with an --env-file", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aProject(server, "proj_chosen");
    await run(dir, ["project", "use", "proj_chosen", "--server", SERVER]);
    await writeFile(join(dir, "ci.env"), "ZITADEL_LOG=info\n");
    const credentials = projectUsers(server, "proj_chosen");

    const res = await run(dir, ["user", "list", "--server", SERVER, "--env-file", "ci.env"]);

    expect(res.exitCode).not.toBe(0);
    expect(credentials).toEqual([]);
  });

  it("is chosen by the person alone, never by an agent", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aProject(server, "proj_chosen");

    const res = await run(dir, ["project", "use", "proj_chosen", "--server", SERVER], {
      CLAUDECODE: "1",
    });

    expect(res.exitCode).not.toBe(0);
    expect(parseJson(res.stdout)).toMatchObject({
      message: expect.stringContaining("An agent does not choose the project"),
    });
  });

  it("never keeps a server only a file in the folder names", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aProject(server, "proj_chosen");
    await writeFile(join(dir, ".env.development.local"), `ZITADEL_URL=${SERVER}\n`);

    const res = await run(dir, ["project", "use", "proj_chosen"]);

    expect(res.exitCode).not.toBe(0);
    expect(parseJson(res.stdout)).toMatchObject({
      message: expect.stringContaining("is named only by"),
    });
  });

  it("never stands in for a folder linked to a project", async ({ server, dir }) => {
    await signInAt(dir, "person_signed_in");
    aProject(server, "proj_chosen");
    await run(dir, ["project", "use", "proj_chosen", "--server", SERVER]);
    await mkdir(join(dir, ".zitadel"), { recursive: true });
    await writeFile(
      join(dir, ".zitadel/secret"),
      JSON.stringify({
        project_id: "proj_folder",
        project_secret: "sk_proj_folder_full",
        preview_secret: "sk_proj_folder_preview",
        primary_origins: [],
        preview_origins: [],
        created_at: "2026-01-01T00:00:00Z",
      }),
    );
    const chosen = projectUsers(server, "proj_chosen");
    const folder = projectUsers(server, "proj_folder");

    const res = await run(dir, ["user", "list", "--server", SERVER]);

    expect(res.exitCode).toBe(0);
    expect(chosen).toEqual([]);
    expect(folder).toEqual(["Bearer sk_proj_folder_full"]);
  });
});

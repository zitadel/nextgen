import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import type { SetupServer } from "msw/node";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { DefaultProject } from "@/lib/default-project";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";
import { COMMANDS } from "@/index";
import { projectOf } from "@tests/helpers/api-answers";
import { parseJson, runCliForTest } from "@tests/helpers/run-cli";
import { aSignIn } from "@tests/helpers/sign-in";

const SERVER = "https://preview.zitadel.com";

/** A personal access token, as `ZITADEL_TOKEN` carries one. */
const TOKEN = "zpat_test";

/**
 * The variables a coding agent is recognised by, cleared, so a run in these
 * tests is a person's whatever runs the tests.
 */
const NO_AGENT: NodeJS.ProcessEnv = Object.fromEntries(
  [
    "AI_AGENT",
    "CLAUDECODE",
    "CLAUDE_CODE_SESSION_ID",
    "CODEX_CI",
    "CODEX_SHELL",
    "CODEX_THREAD_ID",
    "COPILOT_AGENT_SESSION_ID",
    "COPILOT_CLI",
    "CURSOR_AGENT",
    "CURSOR_CONVERSATION_ID",
    "GEMINI_CLI",
    "OPENCODE",
  ].map((name) => {
    return [name, ""];
  }),
);

/**
 * Links a directory to a project with a secret, as `zitadel setup` leaves it.
 *
 * @param cwd - The directory.
 * @param secret - The project secret.
 * @returns Once the files are written.
 */
async function linkTo(cwd: string, projectId: string, secret: string): Promise<void> {
  await mkdir(join(cwd, ".zitadel"), { recursive: true });
  await writeFile(
    join(cwd, ".zitadel/secret"),
    JSON.stringify({
      project_id: projectId,
      project_secret: secret,
      preview_secret: "sk_preview",
      primary_origins: [],
      preview_origins: [],
      created_at: "2026-01-01T00:00:00Z",
    }),
  );
}

/**
 * Runs a command with a config home of the test's own, so no sign-in or
 * chosen project kept on the machine running the tests is read.
 *
 * @param cwd - The directory the run addresses.
 * @param argv - The command line.
 * @param env - The variables the run sees.
 * @returns The run's result.
 */
async function run(cwd: string, argv: string[], env: NodeJS.ProcessEnv = {}) {
  return runCliForTest([...argv, "--cwd", cwd, "--json", "--non-interactive"], {
    XDG_CONFIG_HOME: join(cwd, ".config"),
    ZITADEL_TOKEN: "",
    ZITADEL_URL: "",
    ZITADEL_PROJECT_ID: "",
    ZITADEL_PROJECT_SECRET: "",
    ...NO_AGENT,
    ...env,
  });
}

/**
 * Answers the team query of every project, keeping which project and which
 * credential each request named.
 *
 * @param server - The test's mock server.
 * @param at - The server answering, the test's own unless another is named.
 * @returns The requests, in order.
 */
function teams(
  server: SetupServer,
  at: string = SERVER,
): { project: string | null; authorization: string | null }[] {
  const seen: { project: string | null; authorization: string | null }[] = [];
  server.use(
    http.post(`${at}/api/v1/projects/:projectId/teams/query`, ({ request }) => {
      seen.push({
        project: projectOf(request.url),
        authorization: request.headers.get("authorization"),
      });
      return HttpResponse.json({ teams: [] });
    }),
  );
  return seen;
}

describe("--project", () => {
  it("is taken by the project commands, and by no platform command", () => {
    const flagsOf = (id: string): string[] => {
      return Object.keys(COMMANDS[id]?.baseFlags ?? {});
    };

    expect(flagsOf("team:list")).toContain("project");
    expect(flagsOf("variable:list")).toContain("project");
    expect(flagsOf("platform:user:list")).not.toContain("project");
    expect(flagsOf("project:list")).not.toContain("project");
  });

  it("sends the folder's secret to the project it is for", async ({ server, dir }) => {
    const secret = "zsk_proj_mine.eyJhbGc.a.b.c.d";
    await linkTo(dir, "proj_mine", secret);
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_mine", "--server", SERVER], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(seen).toEqual([{ project: "proj_mine", authorization: `Bearer ${secret}` }]);
  });

  it("acts as you on another project, never sending the folder's secret there", async ({
    server,
    dir,
  }) => {
    await linkTo(dir, "proj_mine", "zsk_proj_mine.eyJhbGc.a.b.c.d");
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_other", "--server", SERVER], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(seen).toEqual([{ project: "proj_other", authorization: `Bearer ${TOKEN}` }]);
  });

  it("acts as you with the sign-in when no ZITADEL_TOKEN is set", async ({ server, dir }) => {
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: join(dir, ".config") }) ?? "";
    await new SignInStore(signInsPath(configDir)).write(
      SERVER,
      aSignIn({ access_token: "person_signed_in" }),
    );
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_other", "--server", SERVER]);

    expect(res.exitCode).toBe(0);
    expect(seen).toEqual([{ project: "proj_other", authorization: "Bearer person_signed_in" }]);
  });

  it("never sends a secret that names no project to a project only --project named", async ({
    server,
    dir,
  }) => {
    await linkTo(dir, "proj_mine", "sk_legacy");
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_other", "--server", SERVER], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(seen).toEqual([{ project: "proj_other", authorization: `Bearer ${TOKEN}` }]);
  });

  it("refuses another project when nobody signed in, naming the secret's own", async ({
    server,
    dir,
  }) => {
    await linkTo(dir, "proj_mine", "zsk_proj_mine.eyJhbGc.a.b.c.d");
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_other", "--server", SERVER]);

    expect(res.exitCode).toBe(3);
    expect(seen).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: `The project secret here is for proj_mine, not proj_other, and you are not signed in to ${SERVER}`,
    });
  });

  it("refuses a project named outside any folder when nobody signed in", async ({
    server,
    dir,
  }) => {
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_other", "--server", SERVER]);

    expect(res.exitCode).toBe(3);
    expect(seen).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: `You are not signed in to ${SERVER}, so proj_other cannot be acted on as you`,
    });
  });

  it("refuses the platform's own project", async ({ server, dir }) => {
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_platform", "--server", SERVER], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(3);
    expect(seen).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_VALIDATION",
      message: "proj_platform is the platform, not a project",
    });
  });
});

describe("ZITADEL_TOKEN", () => {
  /** A server only a file in the folder names. */
  const FOLDER_SERVER = "https://id.folder.example";

  /**
   * Names a server and a project in the folder's `.env`, as a committed file
   * might, with no secret beside it.
   *
   * @param cwd - The directory.
   * @returns Once the file is written.
   */
  async function nameInDotenv(cwd: string): Promise<void> {
    await writeFile(
      join(cwd, ".env"),
      `ZITADEL_URL=${FOLDER_SERVER}\nZITADEL_PROJECT_ID=proj_named\n`,
    );
  }

  it("is not sent to a server only a file in the folder names", async ({ server, dir }) => {
    await nameInDotenv(dir);
    const seen = teams(server, FOLDER_SERVER);

    const res = await run(dir, ["team", "list"], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).toBe(3);
    expect(seen).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: `ZITADEL_TOKEN is not sent to ${FOLDER_SERVER}, which only .env names`,
    });
  });

  it("is sent to that server once --server names it", async ({ server, dir }) => {
    await nameInDotenv(dir);
    const seen = teams(server, FOLDER_SERVER);

    const res = await run(dir, ["team", "list", "--server", FOLDER_SERVER], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(seen).toEqual([{ project: "proj_named", authorization: `Bearer ${TOKEN}` }]);
  });

  it("is not sent by a platform command to a server only the folder names", async ({ dir }) => {
    await nameInDotenv(dir);

    const res = await run(dir, ["platform", "user", "list"], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toBe(
      `ZITADEL_TOKEN is not sent to ${FOLDER_SERVER}, which only .env names`,
    );
  });
});

describe("a secret for another project", () => {
  it("is never sent, whatever named the project, when nobody signed in", async ({
    server,
    dir,
  }) => {
    await linkTo(dir, "proj_mine", "zsk_proj_mine.eyJhbGc.a.b.c.d");
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--server", SERVER], {
      ZITADEL_PROJECT_ID: "proj_other",
    });

    expect(res.exitCode).toBe(3);
    expect(seen).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: `The project secret here is for proj_mine, not proj_other, and you are not signed in to ${SERVER}`,
    });
  });
});

describe("the project `zitadel project use` chose", () => {
  /**
   * Chooses a project as `zitadel project use` does, in the test's config home.
   *
   * @param dir - The test's directory.
   * @param projectId - The project.
   * @returns Once it is kept.
   */
  async function choose(dir: string, projectId: string): Promise<void> {
    await DefaultProject.required({ XDG_CONFIG_HOME: join(dir, ".config") }).choose(
      SERVER,
      projectId,
    );
  }

  it("is acted on, as you, where no folder names a project", async ({ server, dir }) => {
    await choose(dir, "proj_chosen");
    const seen = teams(server);

    const res = await run(dir, ["team", "list"], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).toBe(0);
    expect(seen).toEqual([{ project: "proj_chosen", authorization: `Bearer ${TOKEN}` }]);
  });

  it("gives way to a folder linked to a project", async ({ server, dir }) => {
    await choose(dir, "proj_chosen");
    await linkTo(dir, "proj_mine", "zsk_proj_mine.eyJhbGc.a.b.c.d");
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--server", SERVER], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).toBe(0);
    expect(seen.map(({ project }) => project)).toEqual(["proj_mine"]);
  });

  it("gives way to --project", async ({ server, dir }) => {
    await choose(dir, "proj_chosen");
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_named"], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(seen.map(({ project }) => project)).toEqual(["proj_named"]);
  });

  it("names the server --project goes to when nothing else does", async ({ server, dir }) => {
    const selfHosted = "https://id.acme.example";
    await DefaultProject.required({ XDG_CONFIG_HOME: join(dir, ".config") }).choose(
      selfHosted,
      "proj_chosen",
    );
    const seen = teams(server, selfHosted);

    const res = await run(dir, ["team", "list", "--project", "proj_named"], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(seen).toEqual([{ project: "proj_named", authorization: `Bearer ${TOKEN}` }]);
  });

  it("chooses nothing when the kept server is not one", async ({ server, dir }) => {
    const chosen = DefaultProject.required({ XDG_CONFIG_HOME: join(dir, ".config") });
    await chosen.choose(SERVER, "proj_chosen");
    await writeFile(
      chosen.location,
      JSON.stringify({ version: 1, project: { server: "not a url", project_id: "proj_chosen" } }),
    );
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--server", SERVER], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).not.toBe(0);
    expect(seen).toEqual([]);
    expect((parseJson(res.stdout) as { message: string }).message).toContain("ZITADEL_PROJECT_ID");
  });

  it("chooses nothing when the file cannot be read", async ({ server, dir }) => {
    const chosen = DefaultProject.required({ XDG_CONFIG_HOME: join(dir, ".config") });
    await mkdir(chosen.location, { recursive: true });
    const seen = teams(server);

    const res = await run(dir, ["team", "list", "--project", "proj_named", "--server", SERVER], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(seen.map(({ project }) => project)).toEqual(["proj_named"]);
  });

  it("is refused when it is the platform's own project", async ({ server, dir }) => {
    await choose(dir, "proj_platform");
    const seen = teams(server);

    const res = await run(dir, ["team", "list"], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).toBe(3);
    expect(seen).toEqual([]);
    expect((parseJson(res.stdout) as { message: string }).message).toBe(
      "proj_platform is the platform, not a project",
    );
  });

  it("is refused to an agent even by a command that never connects", async ({ dir }) => {
    await choose(dir, "proj_chosen");

    const res = await run(dir, ["env"], { ZITADEL_TOKEN: TOKEN, CLAUDECODE: "1" });

    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toContain(
      "Name the project with --project",
    );
  });

  it("is refused to an agent, which names its project every time", async ({ server, dir }) => {
    await choose(dir, "proj_chosen");
    const seen = teams(server);

    const res = await run(dir, ["team", "list"], { ZITADEL_TOKEN: TOKEN, CLAUDECODE: "1" });

    expect(res.exitCode).toBe(3);
    expect(seen).toEqual([]);
    expect((parseJson(res.stdout) as { message: string }).message).toContain(
      "Name the project with --project",
    );
  });
});

describe("zitadel project use", () => {
  /**
   * Answers reading a project, keeping the credential each read carried.
   *
   * @param server - The test's mock server.
   * @returns The credentials, in order.
   */
  function projects(server: SetupServer): (string | null)[] {
    const credentials: (string | null)[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId`, ({ request, params }) => {
        credentials.push(request.headers.get("authorization"));
        return HttpResponse.json({
          id: params.projectId,
          name: "Shop",
          origins: [],
          created_at: "2026-01-01T00:00:00Z",
          updated_at: "2026-01-01T00:00:00Z",
        });
      }),
    );
    return credentials;
  }

  it("keeps a project of yours, read as you", async ({ server, dir }) => {
    const credentials = projects(server);

    const res = await run(dir, ["project", "use", "proj_shop", "--server", SERVER], {
      ZITADEL_TOKEN: TOKEN,
    });

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual([`Bearer ${TOKEN}`]);
    await expect(
      DefaultProject.required({ XDG_CONFIG_HOME: join(dir, ".config") }).read(),
    ).resolves.toMatchObject({ server: SERVER, project_id: "proj_shop" });
  });

  it("forgets the choice with --unset", async ({ dir }) => {
    const chosen = DefaultProject.required({ XDG_CONFIG_HOME: join(dir, ".config") });
    await chosen.choose(SERVER, "proj_shop");

    const res = await run(dir, ["project", "use", "--unset"]);

    expect(res.exitCode).toBe(0);
    await expect(chosen.read()).resolves.toBeUndefined();
  });

  it("refuses the platform's own project", async ({ dir }) => {
    const res = await run(dir, ["project", "use", "proj_platform"], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toBe(
      "proj_platform is the platform, not a project",
    );
  });

  it("asks a script to name the project", async ({ dir }) => {
    const res = await run(dir, ["project", "use"], { ZITADEL_TOKEN: TOKEN });

    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toBe("Name the project to use");
  });
});

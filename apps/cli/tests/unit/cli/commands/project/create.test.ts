import { mkdir, readdir, readFile, stat, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { parseEnv } from "node:util";

import { HttpResponse, http } from "msw";
import type { SetupServer } from "msw/node";
import { PROJECT_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import ignore from "ignore";
import { describe, expect } from "vitest";

import ProjectCreate from "@/cli/commands/project/create";
import { ZitadelError } from "@/lib/errors";
import { Folder } from "@/lib/folder";
import { Project } from "@/lib/project";
import { LocalRuntime } from "@/lib/server";
import { mcpServerEntry } from "@/lib/project/mcp-client";
import { it } from "@tests/fixtures";
import { write } from "@tests/helpers/git-repo";
import { aServerOf } from "@tests/helpers/local-server";
import { aBinaryRecord } from "@tests/helpers/runtime-record";
import { parseFlag } from "@tests/helpers/inputs";
import { rejectionOf } from "@tests/helpers/thrown-value";
import { expectedPublicCliCommand, parseJson, runCliForTest } from "@tests/helpers/run-cli";

const SERVER = "https://api.zitadel.example";

/** The credentials the server answers with, which no output may hold. */
const PROJECT_SECRET = "sk_proj_created_full";
const PREVIEW_SECRET = "sk_proj_created_preview";

/** What a server that creates projects was sent: each project it created. */
type Created = Array<Record<string, unknown>>;

/**
 * Answers project creation on any server, and the sign-up policy probe
 * as a server that takes the policy, or with `refusesSignupPolicy` as one
 * that does not know it yet.
 *
 * @param server - The test's msw server.
 * @param options - How the probe is answered, and what happens when a
 *   project is created, before the server answers.
 * @returns What it was sent to create.
 */
function aServerCreatingProjects(
  server: SetupServer,
  {
    refusesSignupPolicy = false,
    onCreate = async () => {},
  }: { refusesSignupPolicy?: boolean; onCreate?: () => Promise<void> } = {},
): Created {
  const created: Created = [];
  server.use(
    http.post("*/api/v1/projects", async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      created.push(body);
      await onCreate();
      return HttpResponse.json(
        {
          id: "proj_new",
          name: body.name,
          project_secret: PROJECT_SECRET,
          preview_secret: PREVIEW_SECRET,
          origins: body.origins,
          created_at: "2026-01-01T00:00:00.000Z",
        },
        { status: 201 },
      );
    }),
    http.get("*/api/v1/platform/residencies", () => {
      return HttpResponse.json({ residencies: [] });
    }),
    http.post("*/api/v1/projects/:projectId/policies/evaluate", () => {
      return refusesSignupPolicy
        ? HttpResponse.json(
            { code: "req.invalid", message: "the request is invalid" },
            { status: 400 },
          )
        : HttpResponse.json({ allowed: true });
    }),
  );
  return created;
}

/**
 * Runs `project create` in a folder against the test server.
 *
 * @param cwd - The folder.
 * @param extra - The flags after the defaults.
 * @returns The run and its envelope.
 */
async function create(cwd: string, ...extra: string[]) {
  return createOn(SERVER, cwd, extra);
}

/**
 * Runs `project create` in a folder against `serverUrl`.
 *
 * @param serverUrl - The server.
 * @param cwd - The folder.
 * @param extra - The flags after the defaults.
 * @param env - The environment to run with.
 * @returns The run and its envelope.
 */
async function createOn(
  serverUrl: string,
  cwd: string,
  extra: string[] = [],
  env: NodeJS.ProcessEnv = {},
) {
  const result = await runCliForTest(
    [
      "project",
      "create",
      "--cwd",
      cwd,
      "--server",
      serverUrl,
      "--origin",
      "http://localhost:3000",
      "--json",
      ...extra,
    ],
    env,
  );
  return {
    result,
    envelope: parseJson(result.stdout) as {
      status: string;
      code?: string;
      message?: string;
      hint?: string;
      details?: Record<string, unknown>;
      data: { project_id: string; team_id?: string; files: string[]; next_commands: string[] };
      warnings?: string[];
    },
  };
}

/** The files that hold the project's secret, which only their owner may read. */
const SECRET_FILES = [".zitadel/secret", ".env.development.local", ".env.local"];

/** What both env files name the project by. */
const PROJECT_ENV = {
  ZITADEL_URL: SERVER,
  ZITADEL_PROJECT_ID: "proj_new",
  ZITADEL_PROJECT_SECRET: PROJECT_SECRET,
  ZITADEL_PUBLISHABLE_KEY: PREVIEW_SECRET,
  ZITADEL_ISSUER: "http://localhost:3000",
};

/**
 * A local server the mock answers for, as `zitadel start` would run one, and
 * the address the CLI records for it and sends the admin session to.
 */
const LOCAL_SERVER = "http://localhost:9941";
const LOCAL_SERVER_IPV4 = "http://127.0.0.1:9941";

/**
 * The environment that ends the search for local state at `cwd`, which keeps
 * the developer's own `~/.zitadel/local` out of the test.
 *
 * @param cwd - The directory to treat as home.
 * @returns The environment to run with.
 */
function homeAt(cwd: string): NodeJS.ProcessEnv {
  return { HOME: cwd, USERPROFILE: cwd };
}

/**
 * Writes into `cwd` the local admin `zitadel start` creates, and the record
 * of the server it started there.
 *
 * @param cwd - The directory `start` ran in.
 * @param pid - The server's process, one that runs.
 * @returns Once both are written.
 */
async function aLocalAdminOf(cwd: string, pid: number): Promise<void> {
  await write(cwd, {
    ".zitadel/local/admin.json": JSON.stringify({
      email: "admin@zitadel.localhost",
      password: "local-admin-password",
      user_id: "user_localadmin",
      team_id: "team_localadmin",
    }),
  });
  await LocalRuntime.write(
    Folder.of(cwd),
    aBinaryRecord({
      pid,
      command: process.execPath,
      log_path: LocalRuntime.paths(cwd).logFile,
      server_version: String(LocalRuntime.bundledVersion()),
      port: Number(new URL(LOCAL_SERVER).port),
      server_url: LOCAL_SERVER,
      data_dir: LocalRuntime.paths(cwd).dataDir,
      cli_version: String(LocalRuntime.bundledVersion()),
    }),
  );
}

/**
 * Answers the local server's runtime document as one hosting its own platform
 * project does, at both of its addresses.
 *
 * @param server - The test's msw server.
 */
function hostingThePlatform(server: SetupServer): void {
  for (const base of [LOCAL_SERVER, LOCAL_SERVER_IPV4]) {
    server.use(
      http.get(`${base}/console/runtime.json`, () => {
        return HttpResponse.json({
          mode: "standalone",
          console_project_id: "proj_platform",
          publishable_key: "pk_platform",
        });
      }),
    );
  }
}

/**
 * Answers the local admin's sign-in and the claim it makes, or with
 * `failing` refuses the claim before it starts.
 *
 * @param server - The test's msw server.
 * @param options - Whether the claim fails.
 */
function signingInTheAdmin(server: SetupServer, { failing = false } = {}): void {
  const base = LOCAL_SERVER_IPV4;
  server.use(
    http.post(`${base}/api/v1/platform/auth_attempts`, () => {
      return HttpResponse.json({ attempt_id: "att_1" }, { status: 201 });
    }),
    http.post(`${base}/api/v1/platform/auth_attempts/:attempt/challenges`, () => {
      return HttpResponse.json({ challenge_id: "ch_1" }, { status: 201 });
    }),
    http.post(`${base}/api/v1/platform/auth_attempts/:attempt/challenges/:challenge/verify`, () => {
      return HttpResponse.json({ attempt_id: "att_1" });
    }),
    http.post(`${base}/api/v1/platform/auth_attempts/:attempt/handoff`, () => {
      return HttpResponse.json({ handoff_token: "handoff_1" });
    }),
    http.post(`${base}/api/v1/platform/sessions/exchange`, () => {
      return new HttpResponse(null, {
        headers: { "set-cookie": "zitadel_session=admin_session; Path=/; HttpOnly" },
      });
    }),
    http.post(`${base}/api/v1/projects/:projectId/claim/init`, () => {
      return failing
        ? HttpResponse.json({ code: "internal", message: "claim unavailable" }, { status: 500 })
        : HttpResponse.json({ challenge_id: "claim_ch_1" }, { status: 201 });
    }),
    http.get(`${base}/api/v1/platform/sessions/me/csrf`, () => {
      return HttpResponse.json({ csrf_token: "csrf_admin" });
    }),
    http.post(`${base}/api/v1/projects/:projectId/claim/complete`, ({ request }) => {
      if (request.headers.get("x-zitadel-csrf") === "csrf_admin") {
        return HttpResponse.json({
          team_id: "team_localadmin",
          claimed_at: "2027-01-01T00:00:00Z",
        });
      }
      return HttpResponse.json({ code: "auth.csrf_invalid", message: "no" }, { status: 403 });
    }),
  );
}

/** The cells of a deployment with two, eu1 the platform's built-in one. */
const CELLS = [
  { id: "eu1", jurisdiction: "eu", default: true },
  { id: "us1", jurisdiction: "us", default: false },
];

/** A person's token, given as `ZITADEL_TOKEN`. */
const PERSON_TOKEN = "pat_person";

/** What a create on a deployment with cells was sent. */
type CellCreate = { residency: string | null; authorization: string | null };

/**
 * Answers as a deployment with cells does, on top of
 * {@link aServerCreatingProjects}: it lists `cells`, and answers a create
 * with `answer`'s fields, a project id in us1, or `refusal` in place of the
 * project.
 *
 * @param server - The test's msw server.
 * @param options - The cells it lists, what it adds to a created project, and a refusal.
 * @returns The residency and credential each create was sent with.
 */
function aDeploymentWithCells(
  server: SetupServer,
  {
    cells = CELLS,
    answer = {},
    refusal,
  }: {
    cells?: typeof CELLS;
    answer?: Record<string, unknown>;
    refusal?: { status: number; body: Record<string, unknown> };
  } = {},
): CellCreate[] {
  aServerCreatingProjects(server);
  const sent: CellCreate[] = [];
  server.use(
    http.get("*/api/v1/platform/residencies", () => {
      return HttpResponse.json({ residencies: cells });
    }),
    http.post("*/api/v1/projects", async ({ request }) => {
      sent.push({
        residency: new URL(request.url).searchParams.get("residency"),
        authorization: request.headers.get("authorization"),
      });
      if (refusal !== undefined) {
        return HttpResponse.json(refusal.body, { status: refusal.status });
      }
      const body = (await request.json()) as Record<string, unknown>;
      return HttpResponse.json(
        {
          id: "proj_us1_01JZCELLPROJECT0000000000",
          name: body.name,
          project_secret: PROJECT_SECRET,
          preview_secret: PREVIEW_SECRET,
          origins: body.origins,
          created_at: "2026-01-01T00:00:00.000Z",
          claimed: false,
          ...answer,
        },
        { status: 201 },
      );
    }),
  );
  return sent;
}

/**
 * The environment of a run nobody signed in for: an empty config directory
 * and no `ZITADEL_TOKEN`.
 *
 * @param dir - The test's directory.
 * @returns The environment.
 */
function signedOut(dir: string): NodeJS.ProcessEnv {
  return { XDG_CONFIG_HOME: join(dir, ".config"), ZITADEL_TOKEN: "" };
}

/**
 * The environment of a run with a person's token.
 *
 * @param dir - The test's directory.
 * @returns The environment.
 */
function signedIn(dir: string): NodeJS.ProcessEnv {
  return { XDG_CONFIG_HOME: join(dir, ".config"), ZITADEL_TOKEN: PERSON_TOKEN };
}

describe("project create", () => {
  describe("--origin", () => {
    it.each([
      ["http://localhost:3000", "http://localhost:3000"],
      ["https://app.acme.com/login", "https://app.acme.com"],
      [" http://[::1]:5173 ", "http://[::1]:5173"],
    ])("reads %j as the origin %j", async (input, origin) => {
      await expect(parseFlag(ProjectCreate.flags.origin, input, "origin")).resolves.toBe(origin);
    });

    it.each(["localhost:3000", "ftp://acme.com", "not a url"])("refuses %j", async (input) => {
      const refusal = await rejectionOf(() => {
        return parseFlag(ProjectCreate.flags.origin, input, "origin");
      });

      expect(refusal).toBeInstanceOf(ZitadelError);
      expect(refusal).toMatchObject({
        code: "E_VALIDATION",
        message: `Invalid origin "${input}"`,
        hint: "Use the URL the app is served from, like http://localhost:3000.",
      });
    });
  });

  it("creates the project with its origin and no server defaults", async ({ dir, server }) => {
    const created = aServerCreatingProjects(server);

    await create(dir, "--name", "shop");

    expect(created).toEqual([
      {
        name: "shop",
        origins: [{ pattern: "http://localhost:3000", kind: "primary" }],
        seed_defaults: false,
      },
    ]);
  });

  it("answers with the project's id", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    const { envelope } = await create(dir);

    expect(envelope.data.project_id).toBe("proj_new");
  });

  it.for([PROJECT_SECRET, PREVIEW_SECRET])(
    "never prints the secret %s",
    async (secret, { dir, server }) => {
      aServerCreatingProjects(server);

      const { result } = await create(dir);

      expect(result.stdout + result.stderr).not.toContain(secret);
    },
  );

  it("keeps the secret in .zitadel/secret", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    await create(dir);

    expect(JSON.parse(await readFile(join(dir, ".zitadel/secret"), "utf8"))).toEqual({
      project_id: "proj_new",
      project_secret: PROJECT_SECRET,
      preview_secret: PREVIEW_SECRET,
      primary_origins: ["http://localhost:3000"],
      preview_origins: [],
      created_at: "2026-01-01T00:00:00.000Z",
    });
  });

  it.for(SECRET_FILES)("lets only its owner read %s", async (file, { dir, server }) => {
    aServerCreatingProjects(server);

    await create(dir);

    expect((await stat(join(dir, file))).mode & 0o777).toBe(0o600);
  });

  it("names the project for the CLI in .env.development.local", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    await create(dir);

    expect(parseEnv(await readFile(join(dir, ".env.development.local"), "utf8"))).toEqual(
      PROJECT_ENV,
    );
  });

  it("names the project for the app in .env.local, beside what it held", async ({
    dir,
    server,
  }) => {
    aServerCreatingProjects(server);
    await writeFile(join(dir, ".env.local"), "DATABASE_URL=postgres://localhost/app\n");

    await create(dir);

    expect(parseEnv(await readFile(join(dir, ".env.local"), "utf8"))).toEqual({
      DATABASE_URL: "postgres://localhost/app",
      ...PROJECT_ENV,
      ZITADEL_ENVIRONMENT: "development",
    });
  });

  it.for(["NEXT_PUBLIC_", "NUXT_PUBLIC_", "VITE_", "PUBLIC_"])(
    "names the project for the browser in .env.local under %s",
    async (prefix, { dir, server }) => {
      aServerCreatingProjects(server);

      await create(dir, "--public-prefix", prefix);

      expect(parseEnv(await readFile(join(dir, ".env.local"), "utf8"))).toEqual({
        ...PROJECT_ENV,
        ZITADEL_ENVIRONMENT: "development",
        [`${prefix}ZITADEL_PROJECT_ID`]: "proj_new",
        [`${prefix}ZITADEL_PUBLISHABLE_KEY`]: PREVIEW_SECRET,
      });
    },
  );

  it("keeps the public names out of .env.development.local", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    await create(dir, "--public-prefix", "VITE_");

    expect(parseEnv(await readFile(join(dir, ".env.development.local"), "utf8"))).toEqual(
      PROJECT_ENV,
    );
  });

  it("refuses a public prefix no framework uses", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    const { envelope } = await create(dir, "--public-prefix", "REACT_APP_");

    expect(envelope).toMatchObject({ status: "error", code: "E_VALIDATION" });
  });

  it.for([".zitadel/secret", ".env.development.local", ".env.local", ".env.production.local"])(
    "keeps %s out of version control",
    async (file, { dir, server }) => {
      aServerCreatingProjects(server);
      await writeFile(join(dir, ".gitignore"), "node_modules");

      await create(dir);

      expect(
        ignore()
          .add(await readFile(join(dir, ".gitignore"), "utf8"))
          .ignores(file),
      ).toBe(true);
    },
  );

  it("records the project in zitadel.json", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    await create(dir, "--preset", "passkey-first", "--use-case", "business");

    expect(JSON.parse(await readFile(join(dir, "zitadel.json"), "utf8"))).toEqual({
      $schema: PROJECT_FILE_SCHEMA_REF,
      project: "proj_new",
      server: SERVER,
      preset: "passkey-first",
      useCase: "business",
    });
  });

  it.for([
    ".zitadel/schemas/README.md",
    ".zitadel/flows/README.md",
    ".zitadel/policies/README.md",
    ".zitadel/policies/sign_up.json",
  ])("writes %s for the first deploy", async (file, { dir, server }) => {
    aServerCreatingProjects(server);

    const { envelope } = await create(dir);

    expect(envelope.data.files).toContain(file);
  });

  it("leaves the sign-up policy out for a server that does not take it", async ({
    dir,
    server,
  }) => {
    aServerCreatingProjects(server, { refusesSignupPolicy: true });

    const { envelope } = await create(dir);

    expect(envelope.data.files).not.toContain(".zitadel/policies/sign_up.json");
  });

  it("warns that a server without the sign-up policy gets none", async ({ dir, server }) => {
    aServerCreatingProjects(server, { refusesSignupPolicy: true });

    const { envelope } = await create(dir);

    expect(envelope.warnings).toEqual([
      "The server does not take a sign-up policy yet, so the default configuration has none",
    ]);
  });

  it("connects an agent's MCP client to the server's endpoint", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    await create(dir);

    expect(JSON.parse(await readFile(join(dir, ".mcp.json"), "utf8"))).toEqual({
      mcpServers: { zitadel: mcpServerEntry(`${SERVER}/api/v1/mcp`) },
    });
  });

  it("suggests the deploy and the claim that come next", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    const { envelope } = await create(dir);

    expect(envelope.data.next_commands).toEqual([
      expectedPublicCliCommand(
        `deploy --message 'Default configuration' --server ${SERVER} --cwd ${dir}`,
      ),
      expectedPublicCliCommand(`claim --server ${SERVER} --cwd ${dir}`),
    ]);
  });

  it.for(["zitadel.json", ".zitadel/secret"])(
    "refuses a folder whose %s says it holds a project",
    async (file, { dir, server }) => {
      aServerCreatingProjects(server);
      await mkdir(join(dir, ".zitadel"), { recursive: true });
      await writeFile(join(dir, file), "{}");

      const { envelope } = await create(dir);

      expect(envelope).toMatchObject({
        status: "error",
        code: "E_CONFLICT",
        message: `This folder already holds a Zitadel project: ${file} is there`,
      });
    },
  );

  it("creates no project for a folder that holds one", async ({ dir, server }) => {
    const created = aServerCreatingProjects(server);
    await writeFile(join(dir, "zitadel.json"), "{}");

    await create(dir);

    expect(created).toEqual([]);
  });

  it("refuses a configuration file it would replace", async ({ dir, server }) => {
    aServerCreatingProjects(server);
    await mkdir(join(dir, ".zitadel/policies"), { recursive: true });
    await writeFile(join(dir, ".zitadel/policies/sign_up.json"), "{}");

    const { envelope } = await create(dir);

    expect(envelope).toMatchObject({
      status: "error",
      code: "E_CONFLICT",
      message: ".zitadel/policies/sign_up.json already exists",
    });
  });

  it("creates no project when a configuration file is in the way", async ({ dir, server }) => {
    const created = aServerCreatingProjects(server);
    await mkdir(join(dir, ".zitadel/policies"), { recursive: true });
    await writeFile(join(dir, ".zitadel/policies/sign_up.json"), "{}");

    await create(dir);

    expect(created).toEqual([]);
  });

  it("creates no project on a dry run", async ({ dir, server }) => {
    const created = aServerCreatingProjects(server);

    await create(dir, "--dry-run");

    expect(created).toEqual([]);
  });

  it("writes nothing on a dry run", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    await create(dir, "--dry-run");

    expect(await readdir(dir)).toEqual([]);
  });
  describe("before it creates the project", () => {
    it("keeps the secrets out of version control already", async ({ dir, server }) => {
      const ignored: string[] = [];
      aServerCreatingProjects(server, {
        onCreate: async () => {
          ignored.push(await readFile(join(dir, ".gitignore"), "utf8"));
        },
      });

      await create(dir);

      expect(ignore().add(ignored.join("\n")).ignores(".zitadel/secret")).toBe(true);
    });

    it("refuses .zitadel/secret in a folder that is a link, creating nothing", async ({
      dir,
      server,
    }) => {
      const created = aServerCreatingProjects(server);
      await mkdir(join(dir, "config"));
      await symlink(join(dir, "config"), join(dir, ".zitadel"));

      const { envelope } = await create(dir);

      expect(created).toEqual([]);
      expect(envelope.message).toContain("Cannot write .zitadel/secret");
    });

    it.for([".env.development.local", ".env.local"])(
      "refuses %s on a link, creating nothing",
      async (file, { dir, server }) => {
        const created = aServerCreatingProjects(server);
        await writeFile(join(dir, "elsewhere"), "");
        await symlink(join(dir, "elsewhere"), join(dir, file));

        const { envelope } = await create(dir);

        expect(created).toEqual([]);
        expect(envelope).toMatchObject({ status: "error", code: "E_VALIDATION" });
        expect(envelope.message).toContain(`Cannot write ${file}`);
      },
    );

    it("refuses a folder where a file belongs, creating nothing", async ({ dir, server }) => {
      const created = aServerCreatingProjects(server);
      await mkdir(join(dir, ".env.local"));

      const { envelope } = await create(dir);

      expect(created).toEqual([]);
      expect(envelope.status).toBe("error");
      expect(envelope.message).toContain("Cannot write .env.local");
    });

    it("refuses the same on a dry run", async ({ dir, server }) => {
      aServerCreatingProjects(server);
      await mkdir(join(dir, ".env.local"));

      const { envelope } = await create(dir, "--dry-run");

      expect(envelope.status).toBe("error");
      expect(envelope.message).toContain("Cannot write .env.local");
    });

    it("refuses an env file that names another project, naming its keys", async ({
      dir,
      server,
    }) => {
      const created = aServerCreatingProjects(server);
      await writeFile(
        join(dir, ".env.local"),
        `ZITADEL_URL=${SERVER}\nZITADEL_PROJECT_ID=proj_old\nZITADEL_PROJECT_SECRET=sk_old\n`,
      );

      const { envelope } = await create(dir);

      expect(created).toEqual([]);
      expect(envelope).toMatchObject({
        status: "error",
        code: "E_CONFLICT",
        message:
          ".env.local already sets ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET, which the new project would replace",
      });
    });

    it("refuses an env file that names another server", async ({ dir, server }) => {
      aServerCreatingProjects(server);
      await writeFile(join(dir, ".env.development.local"), "ZITADEL_URL=https://other.example\n");

      const { envelope } = await create(dir, "--dry-run");

      expect(envelope).toMatchObject({
        status: "error",
        message:
          ".env.development.local already sets ZITADEL_URL, which the new project would replace",
      });
    });

    it("replaces another project's values with --force", async ({ dir, server }) => {
      aServerCreatingProjects(server);
      await writeFile(join(dir, ".env.local"), "ZITADEL_PROJECT_ID=proj_old\n");

      await create(dir, "--force");

      expect(parseEnv(await readFile(join(dir, ".env.local"), "utf8")).ZITADEL_PROJECT_ID).toBe(
        "proj_new",
      );
    });
  });

  describe("after it created the project", () => {
    it("names the project when linking the folder fails", async ({ dir, server }) => {
      aServerCreatingProjects(server, {
        onCreate: async () => {
          await writeFile(join(dir, "zitadel.json"), "{}");
        },
      });

      const { envelope } = await create(dir);

      expect(envelope.status).toBe("error");
      expect(envelope.message).toMatch(/^Created project proj_new, but linking this folder/);
      expect(envelope.details).toMatchObject({ project_id: "proj_new" });
    });

    it("has written the secret when linking the folder fails", async ({ dir, server }) => {
      aServerCreatingProjects(server, {
        onCreate: async () => {
          await writeFile(join(dir, "zitadel.json"), "{}");
        },
      });

      await create(dir);

      expect(JSON.parse(await readFile(join(dir, ".zitadel/secret"), "utf8"))).toMatchObject({
        project_id: "proj_new",
      });
    });

    it("warns when .mcp.json cannot be written, and succeeds", async ({ dir, server }) => {
      aServerCreatingProjects(server);
      await mkdir(join(dir, ".mcp.json"));

      const { envelope } = await create(dir);

      expect(envelope.status).toBe("ok");
      expect(envelope.warnings).toEqual([expect.stringMatching(/^Could not write \.mcp\.json/)]);
      expect(envelope.data.files).not.toContain(".mcp.json");
    });

    it("warns when .mcp.json connects to another endpoint", async ({ dir, server }) => {
      aServerCreatingProjects(server);
      await writeFile(
        join(dir, ".mcp.json"),
        JSON.stringify({
          mcpServers: { zitadel: mcpServerEntry("https://other.example/api/v1/mcp") },
        }),
      );

      const { envelope } = await create(dir);

      expect(envelope.warnings).toEqual([
        expect.stringContaining(
          '.mcp.json already points its "zitadel" server at https://other.example/api/v1/mcp',
        ),
      ]);
    });
  });

  describe("on a local server hosting the platform", () => {
    describe("with the local admin that started it in a parent directory", () => {
      it("answers the team it attached the project to", async ({ dir, server, daemon }) => {
        aServerCreatingProjects(server);
        hostingThePlatform(server);
        signingInTheAdmin(server);
        await aLocalAdminOf(dir, (await aServerOf(daemon, dir)).pid);
        const cwd = join(dir, "my-app");
        await mkdir(cwd);

        const { envelope } = await createOn(LOCAL_SERVER, cwd, [], homeAt(dir));

        expect(envelope.data.team_id).toBe("team_localadmin");
      });

      it("records the team in the secret file", async ({ dir, server, daemon }) => {
        aServerCreatingProjects(server);
        hostingThePlatform(server);
        signingInTheAdmin(server);
        await aLocalAdminOf(dir, (await aServerOf(daemon, dir)).pid);
        const cwd = join(dir, "my-app");
        await mkdir(cwd);

        await createOn(LOCAL_SERVER, cwd, [], homeAt(dir));

        expect((await Project.at(Folder.of(cwd)).secret()).data).toMatchObject({
          team_id: "team_localadmin",
          claimed_at: "2027-01-01T00:00:00Z",
        });
      });

      it("suggests only the deploy, with no claim left", async ({ dir, server, daemon }) => {
        aServerCreatingProjects(server);
        hostingThePlatform(server);
        signingInTheAdmin(server);
        await aLocalAdminOf(dir, (await aServerOf(daemon, dir)).pid);
        const cwd = join(dir, "my-app");
        await mkdir(cwd);

        const { envelope } = await createOn(LOCAL_SERVER, cwd, [], homeAt(dir));

        expect(envelope.data.next_commands).toEqual([
          expectedPublicCliCommand(
            `deploy --message 'Default configuration' --server ${LOCAL_SERVER} --cwd ${cwd}`,
          ),
        ]);
      });

      it("warns, and still succeeds, when the claim fails", async ({ dir, server, daemon }) => {
        aServerCreatingProjects(server);
        hostingThePlatform(server);
        signingInTheAdmin(server, { failing: true });
        await aLocalAdminOf(dir, (await aServerOf(daemon, dir)).pid);
        const cwd = join(dir, "my-app");
        await mkdir(cwd);

        const { envelope } = await createOn(LOCAL_SERVER, cwd, [], homeAt(dir));

        expect(envelope).toMatchObject({
          status: "ok",
          warnings: [expect.stringMatching(/^Could not attach the project to the local admin: /)],
        });
      });
    });

    describe("with no local admin here or above", () => {
      it("warns that the project has no team", async ({ dir, server }) => {
        aServerCreatingProjects(server);
        hostingThePlatform(server);

        const { envelope } = await createOn(LOCAL_SERVER, dir, [], homeAt(dir));

        expect(envelope).toMatchObject({
          status: "ok",
          warnings: [
            expect.stringContaining(`No local admin for ${LOCAL_SERVER} in ${dir} or its parents`),
          ],
        });
      });

      it("still suggests the claim", async ({ dir, server }) => {
        aServerCreatingProjects(server);
        hostingThePlatform(server);

        const { envelope } = await createOn(LOCAL_SERVER, dir, [], homeAt(dir));

        expect(envelope.data.next_commands).toContainEqual(
          expectedPublicCliCommand(`claim --server ${LOCAL_SERVER} --cwd ${dir}`),
        );
      });
    });
  });

  describe("--residency", () => {
    it.each(["us1", " eu1 "])("reads %j as a cell", async (input) => {
      await expect(parseFlag(ProjectCreate.flags.residency, input, "residency")).resolves.toBe(
        input.trim(),
      );
    });

    it.each(["US1", "1us", "u", "us_1", "a-very-long-cell-id-indeed"])(
      "refuses %j",
      async (input) => {
        const refusal = await rejectionOf(() => {
          return parseFlag(ProjectCreate.flags.residency, input, "residency");
        });

        expect(refusal).toMatchObject({
          code: "E_VALIDATION",
          message: `Invalid residency "${input}"`,
          hint: "A residency is the id of one of the server's cells, such as eu1 or us1.",
        });
      },
    );

    it("is refused to a run nobody signed in for", async ({ dir, server }) => {
      aDeploymentWithCells(server);

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedOut(dir));

      expect(envelope).toMatchObject({
        status: "error",
        code: "E_CREDENTIAL_MISSING",
        message: `Only a person who is signed in chooses a residency, and nobody is signed in to ${SERVER}`,
      });
    });

    it("creates nothing for a run nobody signed in for", async ({ dir, server }) => {
      const sent = aDeploymentWithCells(server);

      await createOn(SERVER, dir, ["--residency", "us1"], signedOut(dir));

      expect(sent).toEqual([]);
    });

    it("is refused by a server without cells", async ({ dir, server }) => {
      aDeploymentWithCells(server, { cells: [] });

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedIn(dir));

      expect(envelope).toMatchObject({
        status: "error",
        code: "E_VALIDATION",
        message: `${SERVER} has no cells, so it takes no residency`,
      });
    });

    it("is refused when it names none of the server's cells", async ({ dir, server }) => {
      aDeploymentWithCells(server);

      const { envelope } = await createOn(SERVER, dir, ["--residency", "ap1"], signedIn(dir));

      expect(envelope).toMatchObject({
        status: "error",
        code: "E_VALIDATION",
        message: `${SERVER} has no cell ap1`,
        hint: "Choose one of its cells: eu1, us1.",
      });
    });

    it("is checked by a dry run too", async ({ dir, server }) => {
      aDeploymentWithCells(server);

      const { envelope } = await createOn(
        SERVER,
        dir,
        ["--residency", "ap1", "--dry-run"],
        signedIn(dir),
      );

      expect(envelope).toMatchObject({ status: "error", code: "E_VALIDATION" });
    });

    it("creates the project in the cell, as the person", async ({ dir, server }) => {
      const sent = aDeploymentWithCells(server, {
        answer: { claimed: true, team_id: "team_mine" },
      });

      await createOn(SERVER, dir, ["--residency", "us1"], signedIn(dir));

      expect(sent).toEqual([{ residency: "us1", authorization: `Bearer ${PERSON_TOKEN}` }]);
    });

    it("records the team that holds the project at once", async ({ dir, server }) => {
      aDeploymentWithCells(server, { answer: { claimed: true, team_id: "team_mine" } });

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedIn(dir));

      expect(envelope.data).toMatchObject({ team_id: "team_mine", region: "us1" });
    });

    it("leaves no claim to make", async ({ dir, server }) => {
      aDeploymentWithCells(server, { answer: { claimed: true, team_id: "team_mine" } });

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedIn(dir));

      expect(envelope.data).not.toHaveProperty("claim_deadline");
    });

    it("names the cell a misdirected create belongs in", async ({ dir, server }) => {
      aDeploymentWithCells(server, {
        refusal: {
          status: 421,
          body: {
            code: "cell.misdirected",
            message:
              "The project belongs in the cell eu1, its residency. Send the request again with ?residency=eu1 to the deployment's address, which routes it to that cell.",
            details: { details: { served_by: "cell", cell_id: "eu1" } },
          },
        },
      });

      const { envelope } = await createOn(SERVER, dir, ["--residency", "eu1"], signedIn(dir));

      expect(envelope).toMatchObject({
        status: "error",
        code: "E_VALIDATION",
        message: `The project belongs in the cell eu1, which ${SERVER} does not serve`,
      });
    });

    it("links nothing when the create is misdirected", async ({ dir, server }) => {
      aDeploymentWithCells(server, {
        refusal: {
          status: 421,
          body: {
            code: "cell.misdirected",
            message: "no",
            details: { details: { served_by: "cell", cell_id: "eu1" } },
          },
        },
      });

      await createOn(SERVER, dir, ["--residency", "eu1"], signedIn(dir));

      await expect(stat(join(dir, "zitadel.json"))).rejects.toThrow();
    });
  });

  describe("an unclaimed project", () => {
    it("reports the claim deadline the server answers", async ({ dir, server }) => {
      aDeploymentWithCells(server, { answer: { claim_deadline: "2026-01-15T00:00:00Z" } });

      const { envelope } = await createOn(SERVER, dir, [], signedOut(dir));

      expect(envelope.data).toMatchObject({ claim_deadline: "2026-01-15T00:00:00.000Z" });
    });

    it("counts the window from its creation on a server that answers no deadline", async ({
      dir,
      server,
    }) => {
      aServerCreatingProjects(server);

      const { envelope } = await create(dir);

      expect(envelope.data).toMatchObject({ claim_deadline: "2026-01-15T00:00:00.000Z" });
    });

    it("names its region on a deployment with cells", async ({ dir, server }) => {
      aDeploymentWithCells(server, { answer: { claim_deadline: "2026-01-15T00:00:00Z" } });

      const { envelope } = await createOn(SERVER, dir, [], signedOut(dir));

      expect(envelope.data).toMatchObject({ region: "us1" });
    });

    it("has no region on a server without cells", async ({ dir, server }) => {
      aServerCreatingProjects(server);

      const { envelope } = await create(dir);

      expect(envelope.data).not.toHaveProperty("region");
    });

    it("says a deployment with cells deletes it at the deadline", async ({ dir, server }) => {
      aDeploymentWithCells(server, { answer: { claim_deadline: "2026-01-15T00:00:00Z" } });

      const result = await runCliForTest(
        [
          "project",
          "create",
          "--cwd",
          dir,
          "--server",
          SERVER,
          "--origin",
          "http://localhost:3000",
        ],
        signedOut(dir),
      );

      expect(result.stdout).toMatch(/Claim it before .+, or it is deleted with its data/);
    });

    it("says only that the claim ends on a server without cells", async ({ dir, server }) => {
      aServerCreatingProjects(server);

      const result = await runCliForTest(
        [
          "project",
          "create",
          "--cwd",
          dir,
          "--server",
          SERVER,
          "--origin",
          "http://localhost:3000",
        ],
        signedOut(dir),
      );

      expect(result.stdout).toMatch(/Claim it before .+; after that it can no longer be claimed/);
    });
  });
});

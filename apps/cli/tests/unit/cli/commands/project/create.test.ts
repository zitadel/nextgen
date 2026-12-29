import { mkdir, readdir, readFile, stat, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { parseEnv } from "node:util";

import { HttpResponse, http } from "msw";
import type { SetupServer } from "msw/node";
import { PROJECT_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import ignore from "ignore";
import { describe, expect, vi } from "vitest";
import { z } from "zod";

import ProjectCreate from "@/cli/commands/project/create";
import { ZitadelError } from "@/lib/errors";
import { Folder } from "@/lib/folder";
import { Project } from "@/lib/project";
import { LocalRuntime } from "@/lib/server";
import { mcpServerEntry } from "@/lib/project/mcp-client";
import type { StoredSignIn } from "@/lib/sign-in";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";
import { it } from "@tests/fixtures";
import { asTerminal } from "@tests/fixtures/terminal";
import { write } from "@tests/helpers/git-repo";
import { answering } from "@tests/helpers/keyboard";
import { aServerOf } from "@tests/helpers/local-server";
import { aBinaryRecord } from "@tests/helpers/runtime-record";
import { aSignIn } from "@tests/helpers/sign-in";
import { cliPackageRoot } from "@tests/helpers/oclif-build";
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
 * that does not know it yet. With `dropsLinkTarget` its answer has no
 * `link_target`, as a server that does not know the field yet.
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
    dropsLinkTarget = false,
    onCreate = async () => {},
  }: {
    refusesSignupPolicy?: boolean;
    dropsLinkTarget?: boolean;
    onCreate?: () => Promise<void>;
  } = {},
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
          ...(dropsLinkTarget ? {} : { link_target: body.link_target ?? null }),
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

/** A personal access token a run is given in `ZITADEL_TOKEN`. */
const PERSON_TOKEN = "zpat_person";

/** The personal team the server makes the owner of a project a person's token creates. */
const PERSONAL_TEAM = "team_personal";

/** What a create sends that the server's answer repeats. */
const CREATE_BODY = z.object({ name: z.string(), origins: z.array(z.unknown()) });

/** How the server refuses a create it was sent a person's token with. */
type OwnerRefusal = { status: number; code: string };

/**
 * Answers project creation as the server does: with a person's token the
 * project belongs to their personal team, which the answer names, and
 * without one it has no team. With `refusal`, a create that carries a token
 * is refused as that.
 *
 * @param server - The test's msw server.
 * @param options - How a create with a token is refused, if it is.
 * @returns The `Authorization` header of each create, `null` for none.
 */
function aServerCreatingOwnedProjects(
  server: SetupServer,
  { refusal }: { refusal?: OwnerRefusal } = {},
): Array<string | null> {
  aServerCreatingProjects(server);
  const authorizations: Array<string | null> = [];
  server.use(
    http.post("*/api/v1/projects", async ({ request }) => {
      const body = CREATE_BODY.parse(await request.json());
      const authorization = request.headers.get("authorization");
      authorizations.push(authorization);
      if (authorization !== null && refusal !== undefined) {
        return HttpResponse.json(
          { code: refusal.code, message: "refused" },
          { status: refusal.status },
        );
      }
      return HttpResponse.json(
        {
          id: "proj_new",
          name: body.name,
          project_secret: PROJECT_SECRET,
          preview_secret: PREVIEW_SECRET,
          origins: body.origins,
          created_at: "2026-01-01T00:00:00.000Z",
          ...(authorization === null ? {} : { team_id: PERSONAL_TEAM }),
        },
        { status: 201 },
      );
    }),
  );
  return authorizations;
}

/**
 * Keeps a sign-in for `server` under `configHome`, as `zitadel login` would.
 *
 * @param configHome - The directory a run is given as `XDG_CONFIG_HOME`.
 * @param server - The server signed in to.
 * @returns Once it is written.
 */
async function aSignInKeptAt(configHome: string, server: string): Promise<void> {
  const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
  await new SignInStore(signInsPath(configDir)).write(server, aSignIn());
}

/**
 * Keeps `signIn` for `server` under `configHome`, as `zitadel login` would.
 *
 * @param configHome - The directory a run is given as `XDG_CONFIG_HOME`.
 * @param server - The server signed in to.
 * @param signIn - The sign-in, as the test needs it.
 * @returns Once it is written.
 */
async function aSignInWrittenAt(
  configHome: string,
  server: string,
  signIn: StoredSignIn,
): Promise<void> {
  const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome }) ?? configHome;
  await new SignInStore(signInsPath(configDir)).write(server, signIn);
}

/** When a kept sign-in's access token ran out: long ago. */
const EXPIRED = "2020-01-01T00:00:00.000Z";

/** Where a kept sign-in is refreshed, as `aSignIn` names it. */
const TOKEN_ENDPOINT = aSignIn().token_endpoint;

/** How the server refuses a credential without the scope that creates a project. */
const SCOPE_REFUSAL = { status: 403, code: "auth.scope_insufficient" } as const;

/**
 * Answers a sign-in's refresh with a failure that is not `invalid_grant`, so
 * the sign-in stays kept and the run cannot use it.
 *
 * @param server - The test's msw server.
 */
function refreshingFails(server: SetupServer): void {
  server.use(
    http.post(TOKEN_ENDPOINT, () => {
      return HttpResponse.json(
        { error: "server_error", error_description: "the token endpoint is down" },
        { status: 500 },
      );
    }),
  );
}

/**
 * A run's environment that holds no person's credential, whatever the
 * developer's shell exports: no `ZITADEL_TOKEN`, and a config directory nobody
 * signed in from.
 */
const NO_SIGN_IN = {
  ZITADEL_TOKEN: "",
  XDG_CONFIG_HOME: join(tmpdir(), "zitadel-project-create-no-sign-in"),
};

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
    { ...NO_SIGN_IN, ...env },
  );
  return {
    result,
    envelope: parseJson(result.stdout) as {
      status: string;
      code?: string;
      message?: string;
      hint?: string;
      next_commands?: string[];
      details?: Record<string, unknown>;
      data: {
        project_id: string;
        team_id?: string;
        files: string[];
        next_commands: string[];
        /** What a dry run would send. */
        body?: Record<string, unknown>;
      };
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
  { id: "eu1", jurisdiction: "eu", platform: true },
  { id: "us1", jurisdiction: "us", platform: false },
];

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

/** A shared team of the platform, such as a company's, that the person admins. */
const COMPANY_TEAM = { id: "team_01KX3RG8A7F0N9WD3P2E4YM5C1", name: "Acme Corp" } as const;

/** Another, whose name is spelled like an id. */
const ID_LIKE_TEAM = { id: "team_01KX3RG8A7F0N9WD3P2E4YM5C2", name: "team_acme" } as const;

/** What a create that names a team was sent, and with which credential. */
type TeamCreate = { team_id: unknown; authorization: string | null };

/**
 * Answers project creation as the server does for a person who names a team:
 * the team owns the project, which the answer names, or `refusal` in place of
 * the project. It looks up the platform's teams by id and by name, and knows
 * {@link COMPANY_TEAM} and {@link ID_LIKE_TEAM}.
 *
 * @param server - The test's msw server.
 * @param options - How the create is refused, if it is, and how the lookup of a name is.
 * @returns The team each create was sent, and the ids and names looked up.
 */
function aServerCreatingTeamsProjects(
  server: SetupServer,
  {
    refusal,
    lookup,
    ignoresTeams = false,
  }: {
    refusal?: { status: number; code: string };
    lookup?: { status: number; code: string };
    /** Answer as a server without team_id does: the personal team owns every project. */
    ignoresTeams?: boolean;
  } = {},
): { sent: TeamCreate[]; looked: unknown[] } {
  aServerCreatingProjects(server);
  const sent: TeamCreate[] = [];
  const looked: unknown[] = [];
  server.use(
    http.get("*/api/v1/platform/teams/:id", ({ params }) => {
      looked.push(params.id);
      const { code, status } = lookup ?? { code: "team.team_not_found", status: 404 };
      return HttpResponse.json({ code, message: "refused" }, { status });
    }),
    http.post("*/api/v1/platform/teams/query", async ({ request }) => {
      const body = (await request.json()) as { filter?: Array<{ value?: unknown }> };
      const name = body.filter?.[0]?.value;
      looked.push(name);
      if (lookup !== undefined) {
        return HttpResponse.json(
          { code: lookup.code, message: "refused" },
          { status: lookup.status },
        );
      }
      return HttpResponse.json({
        teams: [COMPANY_TEAM, ID_LIKE_TEAM]
          .filter((team) => team.name === name)
          .map((team) => ({
            ...team,
            status: "active",
            created_at: "2026-01-01T00:00:00.000Z",
            updated_at: "2026-01-01T00:00:00.000Z",
          })),
      });
    }),
    http.post("*/api/v1/projects", async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      sent.push({ team_id: body.team_id, authorization: request.headers.get("authorization") });
      if (refusal !== undefined) {
        return HttpResponse.json(
          { code: refusal.code, message: "refused" },
          { status: refusal.status },
        );
      }
      return HttpResponse.json(
        {
          id: "proj_new",
          name: body.name,
          project_secret: PROJECT_SECRET,
          preview_secret: PREVIEW_SECRET,
          origins: body.origins,
          created_at: "2026-01-01T00:00:00.000Z",
          claimed: true,
          team_id: ignoresTeams ? PERSONAL_TEAM : (body.team_id ?? PERSONAL_TEAM),
        },
        { status: 201 },
      );
    }),
  );
  return { sent, looked };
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

/**
 * Creates the project as a person at a terminal, signed in by the shell. The
 * built CLI bundles its own prompts, so a prompt can only be answered by
 * running the command from source.
 *
 * @param dir - The test's directory.
 */
async function createAtTerminal(dir: string): Promise<void> {
  vi.stubEnv("XDG_CONFIG_HOME", join(dir, ".config"));
  vi.stubEnv("ZITADEL_TOKEN", PERSON_TOKEN);
  await asTerminal(() => {
    return ProjectCreate.run(
      ["--cwd", dir, "--server", SERVER, "--origin", "http://localhost:3000"],
      cliPackageRoot,
    );
  });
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

  it("sends the link target with the project", async ({ dir, server }) => {
    const created = aServerCreatingProjects(server);

    const { envelope } = await create(dir, "--link-target", "http://localhost:3000/login");

    expect(created).toMatchObject([{ link_target: "http://localhost:3000/login" }]);
    expect(envelope.warnings).toEqual([]);
  });

  it("warns when the server's answer has no link target", async ({ dir, server }) => {
    aServerCreatingProjects(server, { dropsLinkTarget: true });

    const { envelope } = await create(dir, "--link-target", "http://localhost:3000/login");

    expect(envelope.warnings).toEqual([
      "The server does not take a link target when it creates a project, so the project has none",
    ]);
  });

  it("shows the link target in the body of a dry run", async ({ dir, server }) => {
    aServerCreatingProjects(server);

    const { envelope } = await create(
      dir,
      "--dry-run",
      "--link-target",
      "http://localhost:3000/login",
    );

    expect(envelope.data).toMatchObject({
      body: { link_target: "http://localhost:3000/login" },
    });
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

    it.for([
      ["is not JSON", "{ // a comment\n}"],
      ["holds no object", "[]"],
      ["holds mcpServers that are no object", '{"mcpServers":[]}'],
    ] as const)(
      "warns when .mcp.json %s, leaves it and succeeds",
      async ([, source], { dir, server }) => {
        aServerCreatingProjects(server);
        await writeFile(join(dir, ".mcp.json"), source);

        const { envelope } = await create(dir);

        expect(envelope.status).toBe("ok");
        expect(envelope.warnings).toEqual([
          expect.stringMatching(
            /^\.mcp\.json is not a JSON object of MCP servers, so it was left as it is .+ add a server "zitadel" with the url .+\/api\/v1\/mcp\.$/,
          ),
        ]);
        expect(envelope.data.files).not.toContain(".mcp.json");
        expect(await readFile(join(dir, ".mcp.json"), "utf8")).toBe(source);
      },
    );

    it("says nothing about an .mcp.json that is empty", async ({ dir, server }) => {
      aServerCreatingProjects(server);
      await writeFile(join(dir, ".mcp.json"), "\n");

      const { envelope } = await create(dir);

      expect(envelope.warnings).toEqual([]);
      expect(envelope.data.files).toContain(".mcp.json");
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

  describe("with ZITADEL_TOKEN", () => {
    const AS_PERSON = { ZITADEL_TOKEN: PERSON_TOKEN };

    it("creates the project with the token", async ({ dir, server }) => {
      const authorizations = aServerCreatingOwnedProjects(server);

      await createOn(SERVER, dir, [], AS_PERSON);

      expect(authorizations).toEqual([`Bearer ${PERSON_TOKEN}`]);
    });

    it("answers the personal team that owns the project", async ({ dir, server }) => {
      aServerCreatingOwnedProjects(server);

      const { envelope } = await createOn(SERVER, dir, [], AS_PERSON);

      expect(envelope.data.team_id).toBe(PERSONAL_TEAM);
    });

    it("records the personal team in the secret file", async ({ dir, server }) => {
      aServerCreatingOwnedProjects(server);

      await createOn(SERVER, dir, [], AS_PERSON);

      expect((await Project.at(Folder.of(dir)).secret()).data.team_id).toBe(PERSONAL_TEAM);
    });

    it("suggests only the deploy, with no claim left", async ({ dir, server }) => {
      aServerCreatingOwnedProjects(server);

      const { envelope } = await createOn(SERVER, dir, [], AS_PERSON);

      expect(envelope.data.next_commands).toEqual([
        expectedPublicCliCommand(
          `deploy --message 'Default configuration' --server ${SERVER} --cwd ${dir}`,
        ),
      ]);
    });

    it("leaves the project with the personal team, not the local admin's", async ({
      dir,
      server,
      daemon,
    }) => {
      aServerCreatingOwnedProjects(server);
      hostingThePlatform(server);
      signingInTheAdmin(server);
      await aLocalAdminOf(dir, (await aServerOf(daemon, dir)).pid);
      const cwd = join(dir, "my-app");
      await mkdir(cwd);

      const { envelope } = await createOn(LOCAL_SERVER, cwd, [], { ...homeAt(dir), ...AS_PERSON });

      expect(envelope.data.team_id).toBe(PERSONAL_TEAM);
    });

    it.for([
      { status: 401, code: "auth.unauthorized" },
      SCOPE_REFUSAL,
      { status: 403, code: "claim.no_personal_team" },
      { status: 403, code: "claim.personal_team_not_active" },
    ] as const)(
      "offers the same command with --anonymous when refused with %j",
      async (refusal, { dir, server }) => {
        aServerCreatingOwnedProjects(server, { refusal });

        const { envelope } = await createOn(SERVER, dir, [], AS_PERSON);

        expect(envelope.next_commands).toEqual([expect.stringContaining("--anonymous")]);
      },
    );

    it.for([
      [
        { status: 401, code: "auth.unauthorized" },
        `${SERVER} did not accept ZITADEL_TOKEN, so no project was created`,
      ],
      [
        { status: 403, code: "auth.scope_insufficient" },
        `ZITADEL_TOKEN does not hold the project.write scope, so ${SERVER} created no project`,
      ],
      [
        { status: 403, code: "claim.no_personal_team" },
        `The account behind ZITADEL_TOKEN has no personal team on ${SERVER} yet, so no project was created`,
      ],
      [
        { status: 403, code: "claim.personal_team_not_active" },
        `The personal team of the account behind ZITADEL_TOKEN is not active on ${SERVER}, so no project was created`,
      ],
    ] as const)(
      "says why the server refused it with %j",
      async ([refusal, message], { dir, server }) => {
        aServerCreatingOwnedProjects(server, { refusal });

        const { envelope } = await createOn(SERVER, dir, [], AS_PERSON);

        expect(envelope).toMatchObject({ status: "error", code: "E_AUTH", message });
      },
    );
  });

  describe("with a sign-in zitadel login kept", () => {
    it("creates the project with the sign-in", async ({ dir, other, server }) => {
      const authorizations = aServerCreatingOwnedProjects(server);
      await aSignInKeptAt(other, SERVER);

      await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

      expect(authorizations).toEqual(["Bearer person_1"]);
    });

    it("answers the personal team that owns the project", async ({ dir, other, server }) => {
      aServerCreatingOwnedProjects(server);
      await aSignInKeptAt(other, SERVER);

      const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

      expect(envelope.data.team_id).toBe(PERSONAL_TEAM);
    });

    it("prefers ZITADEL_TOKEN to the sign-in", async ({ dir, other, server }) => {
      const authorizations = aServerCreatingOwnedProjects(server);
      await aSignInKeptAt(other, SERVER);

      await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other, ZITADEL_TOKEN: PERSON_TOKEN });

      expect(authorizations).toEqual([`Bearer ${PERSON_TOKEN}`]);
    });

    it.for([
      [
        { status: 401, code: "auth.unauthorized" },
        `${SERVER} did not accept your sign-in, so no project was created`,
      ],
      [
        { status: 403, code: "auth.scope_insufficient" },
        `Your sign-in does not hold the project.write scope, so ${SERVER} created no project`,
      ],
      [
        { status: 403, code: "claim.no_personal_team" },
        `The account behind your sign-in has no personal team on ${SERVER} yet, so no project was created`,
      ],
      [
        { status: 403, code: "claim.personal_team_not_active" },
        `The personal team of the account behind your sign-in is not active on ${SERVER}, so no project was created`,
      ],
    ] as const)(
      "says why the server refused it with %j",
      async ([refusal, message], { dir, other, server }) => {
        aServerCreatingOwnedProjects(server, { refusal });
        await aSignInKeptAt(other, SERVER);

        const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

        expect(envelope).toMatchObject({ status: "error", code: "E_AUTH", message });
      },
    );

    it("tells a sign-in without the scope to tick it on the consent page", async ({
      dir,
      other,
      server,
    }) => {
      aServerCreatingOwnedProjects(server, { refusal: SCOPE_REFUSAL });
      await aSignInKeptAt(other, SERVER);

      const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

      expect(envelope.hint).toContain("project.write on the consent page");
    });

    it("suggests signing in again at the server, then the same command with --anonymous, for a sign-in without the scope", async ({
      dir,
      other,
      server,
    }) => {
      aServerCreatingOwnedProjects(server, { refusal: SCOPE_REFUSAL });
      await aSignInKeptAt(other, SERVER);

      const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

      expect(envelope.next_commands).toEqual([
        expectedPublicCliCommand(`login --server ${SERVER} --cwd ${dir}`),
        expect.stringContaining("--anonymous"),
      ]);
    });

    it.for([
      ["ended", aSignIn({ access_token_expires_at: EXPIRED, refresh_token: undefined }), "E_AUTH"],
      ["could not be refreshed", aSignIn({ access_token_expires_at: EXPIRED }), "E_AUTH"],
    ] as const)(
      "refuses a sign-in that %s before it creates anything",
      async ([, kept, code], { dir, other, server }) => {
        const authorizations = aServerCreatingOwnedProjects(server);
        refreshingFails(server);
        await aSignInWrittenAt(other, SERVER, kept);

        const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

        expect([envelope.status, envelope.code, authorizations]).toEqual(["error", code, []]);
      },
    );

    it("refuses a sign-in whose server did not answer the refresh, as a network failure", async ({
      dir,
      other,
      server,
    }) => {
      server.use(
        http.post(TOKEN_ENDPOINT, () => {
          return HttpResponse.error();
        }),
      );
      await aSignInWrittenAt(other, SERVER, aSignIn({ access_token_expires_at: EXPIRED }));

      const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

      expect(envelope.code).toBe("E_NETWORK");
    });

    it.for([
      ["ended", aSignIn({ access_token_expires_at: EXPIRED, refresh_token: undefined })],
      ["could not be refreshed", aSignIn({ access_token_expires_at: EXPIRED })],
    ] as const)(
      "suggests signing in again, then the same command with --anonymous, for a sign-in that %s",
      async ([, kept], { dir, other, server }) => {
        refreshingFails(server);
        await aSignInWrittenAt(other, SERVER, kept);

        const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

        expect(envelope.next_commands).toEqual([
          expectedPublicCliCommand(`login --server ${SERVER} --cwd ${dir}`),
          expect.stringContaining("--anonymous"),
        ]);
      },
    );

    it("suggests the same command again, then with --anonymous, for a refresh nobody answered", async ({
      dir,
      other,
      server,
    }) => {
      server.use(
        http.post(TOKEN_ENDPOINT, () => {
          return HttpResponse.error();
        }),
      );
      await aSignInWrittenAt(other, SERVER, aSignIn({ access_token_expires_at: EXPIRED }));

      const { envelope } = await createOn(SERVER, dir, [], { XDG_CONFIG_HOME: other });

      expect(envelope.next_commands).toEqual([
        expect.not.stringContaining("--anonymous"),
        expect.stringContaining("--anonymous"),
      ]);
    });
  });

  describe("on a dry run", () => {
    it.for([
      ["with ZITADEL_TOKEN", [], { ZITADEL_TOKEN: PERSON_TOKEN }, "as you, with ZITADEL_TOKEN"],
      ["with neither", [], {}, "without your credential"],
      [
        "with --anonymous",
        ["--anonymous"],
        { ZITADEL_TOKEN: PERSON_TOKEN },
        "without your credential",
      ],
    ] as const)(
      "says it would create the project %s %s",
      async ([, flags, env, how], { dir, server }) => {
        aServerCreatingProjects(server);

        const { envelope } = await createOn(SERVER, dir, ["--dry-run", ...flags], env);

        expect(envelope.data).toMatchObject({ title: expect.stringContaining(how) });
      },
    );

    it("warns that the server was not asked whether it takes the credential", async ({
      dir,
      server,
    }) => {
      aServerCreatingProjects(server);

      const { envelope } = await createOn(SERVER, dir, ["--dry-run"], {
        ZITADEL_TOKEN: PERSON_TOKEN,
      });

      expect(envelope.warnings).toEqual([expect.stringContaining("The server was not asked")]);
    });
  });

  describe("with ZITADEL_URL in the shell naming another server, and no --server", () => {
    const ELSEWHERE = "https://zitadel.elsewhere.example";

    it("refuses to send ZITADEL_TOKEN to the cloud", async ({ dir }) => {
      const result = await runCliForTest(
        ["project", "create", "--cwd", dir, "--origin", "http://localhost:3000", "--json"],
        { ...NO_SIGN_IN, ZITADEL_URL: ELSEWHERE, ZITADEL_TOKEN: PERSON_TOKEN },
      );

      expect(parseJson(result.stdout)).toMatchObject({
        status: "error",
        code: "E_CREDENTIAL_MISSING",
        message: expect.stringContaining(`because the shell's ZITADEL_URL names ${ELSEWHERE}`),
      });
    });
  });

  describe("when the server fails for another reason", () => {
    it("reports the failure as it is, not as a refused credential", async ({ dir, server }) => {
      server.use(
        http.post("*/api/v1/projects", () => {
          return HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 });
        }),
      );

      const { envelope } = await createOn(SERVER, dir, [], { ZITADEL_TOKEN: PERSON_TOKEN });

      expect(envelope).toMatchObject({
        status: "error",
        code: expect.not.stringMatching(/^E_AUTH$/),
      });
    });
  });

  describe("on a local server this folder recorded at another spelling", () => {
    /**
     * Records in `cwd` a local server at its IPv4 address, as `zitadel start`
     * does, so `localhost` names the same server.
     *
     * @param cwd - The folder.
     * @returns Once it is written.
     */
    async function aServerRecordedAtIpv4(cwd: string): Promise<void> {
      await LocalRuntime.write(
        Folder.of(cwd),
        aBinaryRecord({ port: Number(new URL(LOCAL_SERVER).port), server_url: LOCAL_SERVER_IPV4 }),
      );
    }

    it("creates the project with the sign-in kept at the recorded address", async ({
      dir,
      other,
      server,
    }) => {
      const authorizations = aServerCreatingOwnedProjects(server);
      await aServerRecordedAtIpv4(dir);
      await aSignInKeptAt(other, LOCAL_SERVER_IPV4);

      await createOn(LOCAL_SERVER, dir, [], { ...homeAt(dir), XDG_CONFIG_HOME: other });

      expect(authorizations).toEqual(["Bearer person_1"]);
    });

    it("creates the project with the sign-in kept under the spelling it was named by", async ({
      dir,
      other,
      server,
    }) => {
      const authorizations = aServerCreatingOwnedProjects(server);
      await aServerRecordedAtIpv4(dir);
      await aSignInKeptAt(other, LOCAL_SERVER);

      await createOn(LOCAL_SERVER, dir, [], { ...homeAt(dir), XDG_CONFIG_HOME: other });

      expect(authorizations).toEqual(["Bearer person_1"]);
    });
  });

  describe("on a server off this machine over plain HTTP", () => {
    const PLAIN = "http://zitadel.example:8080";
    /** The run's environment with the suites' opt-out cleared. */
    const UNTRUSTED = { ZITADEL_ALLOW_INSECURE_HTTP: "" };

    it.for([
      ["ZITADEL_TOKEN", { ZITADEL_TOKEN: PERSON_TOKEN }],
      ["no credential", {}],
    ] as const)(
      "refuses to create the project with %s, sending nothing",
      async ([, given], { dir, server }) => {
        const authorizations = aServerCreatingOwnedProjects(server);

        const { envelope } = await createOn(PLAIN, dir, [], { ...UNTRUSTED, ...given });

        expect(envelope).toMatchObject({
          status: "error",
          code: "E_VALIDATION",
          message: `A project is not created on ${PLAIN} over plain HTTP`,
        });
        expect(envelope.hint).toContain("ZITADEL_ALLOW_INSECURE_HTTP=1 (exactly 1)");
        expect(authorizations).toEqual([]);
      },
    );

    it("refuses it on a dry run too", async ({ dir, server }) => {
      aServerCreatingOwnedProjects(server);

      const { envelope } = await createOn(PLAIN, dir, ["--dry-run"], UNTRUSTED);

      expect(envelope).toMatchObject({ status: "error", code: "E_VALIDATION" });
    });

    it("refuses it though a .env file in the folder sets ZITADEL_ALLOW_INSECURE_HTTP=1", async ({
      dir,
      server,
    }) => {
      const authorizations = aServerCreatingOwnedProjects(server);
      await write(dir, {
        ".env": "ZITADEL_ALLOW_INSECURE_HTTP=1\n",
        ".env.local": "ZITADEL_ALLOW_INSECURE_HTTP=1\n",
      });

      const { envelope } = await createOn(PLAIN, dir, [], UNTRUSTED);

      expect(envelope).toMatchObject({ status: "error", code: "E_VALIDATION" });
      expect(authorizations).toEqual([]);
    });

    it("refuses a sign-in whose refresh would go over plain HTTP, as that and not as a sign-in to redo", async ({
      dir,
      other,
      server,
    }) => {
      aServerCreatingOwnedProjects(server);
      await aSignInWrittenAt(
        other,
        SERVER,
        aSignIn({ access_token_expires_at: EXPIRED, token_endpoint: `${PLAIN}/oauth/token` }),
      );

      const { envelope } = await createOn(SERVER, dir, [], {
        ...UNTRUSTED,
        XDG_CONFIG_HOME: other,
      });

      expect(envelope).toMatchObject({
        code: "E_VALIDATION",
        message: `A sign-in is not sent to ${PLAIN} over plain HTTP`,
      });
    });

    it("creates it when ZITADEL_ALLOW_INSECURE_HTTP=1 says the network is trusted", async ({
      dir,
      server,
    }) => {
      const authorizations = aServerCreatingOwnedProjects(server);

      await createOn(PLAIN, dir, [], {
        ZITADEL_ALLOW_INSECURE_HTTP: "1",
        ZITADEL_TOKEN: PERSON_TOKEN,
      });

      expect(authorizations).toEqual([`Bearer ${PERSON_TOKEN}`]);
    });
  });

  describe("with neither", () => {
    it("creates the project with no credential", async ({ dir, server }) => {
      const authorizations = aServerCreatingOwnedProjects(server);

      await createOn(SERVER, dir);

      expect(authorizations).toEqual([null]);
    });
  });

  describe("with --anonymous", () => {
    it("creates the project with no credential, though ZITADEL_TOKEN is set and a sign-in kept", async ({
      dir,
      other,
      server,
    }) => {
      const authorizations = aServerCreatingOwnedProjects(server);
      await aSignInKeptAt(other, SERVER);

      await createOn(SERVER, dir, ["--anonymous"], {
        XDG_CONFIG_HOME: other,
        ZITADEL_TOKEN: PERSON_TOKEN,
      });

      expect(authorizations).toEqual([null]);
    });

    it("leaves the project to claim", async ({ dir, server }) => {
      aServerCreatingOwnedProjects(server);

      const { envelope } = await createOn(SERVER, dir, ["--anonymous"], {
        ZITADEL_TOKEN: PERSON_TOKEN,
      });

      expect(envelope.data.team_id).toBeUndefined();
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

    it("creates an unclaimed project in the cell for a run nobody signed in for", async ({
      dir,
      server,
    }) => {
      const sent = aDeploymentWithCells(server);

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedOut(dir));

      expect(sent).toEqual([{ residency: "us1", authorization: null }]);
      expect(envelope).toMatchObject({ status: "ok", data: { region: "us1" } });
    });

    it("goes with --anonymous", async ({ dir, server }) => {
      const sent = aDeploymentWithCells(server);

      await createOn(SERVER, dir, ["--residency", "us1", "--anonymous"], signedIn(dir));

      expect(sent).toEqual([{ residency: "us1", authorization: null }]);
    });

    it.for([
      ["as the person", [], signedIn],
      ["with nobody signed in", [], signedOut],
      ["with --anonymous", ["--anonymous"], signedIn],
      ["on a dry run", ["--dry-run"], signedIn],
      ["for a team", ["--team", COMPANY_TEAM.id], signedIn],
    ] as const)(
      "is required on a server with cells %s, and nothing is created without it",
      async ([, flags, env], { dir, server }) => {
        const sent = aDeploymentWithCells(server);

        const { envelope } = await createOn(SERVER, dir, [...flags], env(dir));

        expect(envelope).toMatchObject({
          status: "error",
          code: "E_VALIDATION",
          message: `Name the cell ${SERVER} keeps the project's data in`,
          hint: expect.stringContaining("one of its cells: eu1, us1."),
        });
        expect(sent).toEqual([]);
        await expect(stat(join(dir, "zitadel.json"))).rejects.toThrow();
      },
    );

    it("asks a person at a terminal, with no cell chosen for them", async ({ dir, server }) => {
      const sent = aDeploymentWithCells(server);
      const person = answering("us1");

      await createAtTerminal(dir);

      expect(person.asked()).toEqual([
        "Which region should keep the project's data? It cannot be changed later.",
      ]);
      expect(person.options()).toEqual([["eu1", "us1"]]);
      expect(sent).toEqual([{ residency: "us1", authorization: `Bearer ${PERSON_TOKEN}` }]);
    });

    it("connects an agent to the shared MCP endpoint of a server without cells, whatever cell its ids name", async ({
      dir,
      server,
    }) => {
      aDeploymentWithCells(server, { cells: [] });

      await createOn(SERVER, dir, [], signedIn(dir));

      expect(JSON.parse(await readFile(join(dir, ".mcp.json"), "utf8"))).toEqual({
        mcpServers: { zitadel: mcpServerEntry(`${SERVER}/api/v1/mcp`) },
      });
    });

    it("asks nothing on a server without cells", async ({ dir, server }) => {
      const sent = aDeploymentWithCells(server, { cells: [] });
      const person = answering();

      await createAtTerminal(dir);

      expect(person.asked()).toEqual([]);
      expect(sent).toEqual([{ residency: null, authorization: `Bearer ${PERSON_TOKEN}` }]);
    });

    it("leaves the refusal to the server when its cells cannot be read", async ({
      dir,
      server,
    }) => {
      aDeploymentWithCells(server, {
        refusal: {
          status: 400,
          body: { code: "proj.residency_required", message: "Send it with one of: eu1, us1." },
        },
      });
      server.use(
        http.get("*/api/v1/platform/residencies", () => {
          return HttpResponse.json({ code: "x", message: "no" }, { status: 404 });
        }),
      );

      const { envelope } = await createOn(SERVER, dir, [], signedIn(dir));

      expect(envelope).toMatchObject({
        status: "error",
        message: expect.stringContaining("one of: eu1, us1."),
      });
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

    it("connects an agent's MCP client to the project's own endpoint", async ({ dir, server }) => {
      aDeploymentWithCells(server);

      await createOn(SERVER, dir, ["--residency", "us1"], signedIn(dir));

      expect(JSON.parse(await readFile(join(dir, ".mcp.json"), "utf8"))).toEqual({
        mcpServers: {
          zitadel: mcpServerEntry(
            `${SERVER}/api/v1/projects/proj_us1_01JZCELLPROJECT0000000000/mcp`,
          ),
        },
      });
    });

    it("names the project's endpoint when .mcp.json connects to the shared one", async ({
      dir,
      server,
    }) => {
      aDeploymentWithCells(server);
      await writeFile(
        join(dir, ".mcp.json"),
        JSON.stringify({ mcpServers: { zitadel: mcpServerEntry(`${SERVER}/api/v1/mcp`) } }),
      );

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedIn(dir));

      expect(envelope.warnings).toEqual([
        expect.stringContaining(
          `Change its url to ${SERVER}/api/v1/projects/proj_us1_01JZCELLPROJECT0000000000/mcp`,
        ),
      ]);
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

  describe("--team", () => {
    it("sends a team's id as it is, as the person, without looking it up", async ({
      dir,
      server,
    }) => {
      const { sent, looked } = aServerCreatingTeamsProjects(server);

      await createOn(SERVER, dir, ["--team", COMPANY_TEAM.id], signedIn(dir));

      expect({ sent, looked }).toEqual({
        sent: [{ team_id: COMPANY_TEAM.id, authorization: `Bearer ${PERSON_TOKEN}` }],
        looked: [],
      });
    });

    it("looks a team's name up among the platform's teams and sends its id", async ({
      dir,
      server,
    }) => {
      const { sent } = aServerCreatingTeamsProjects(server);

      await createOn(SERVER, dir, ["--team", COMPANY_TEAM.name], signedIn(dir));

      expect(sent).toEqual([{ team_id: COMPANY_TEAM.id, authorization: `Bearer ${PERSON_TOKEN}` }]);
    });

    it("finds a team whose name starts as an id does", async ({ dir, server }) => {
      const { sent } = aServerCreatingTeamsProjects(server);

      await createOn(SERVER, dir, ["--team", ID_LIKE_TEAM.name], signedIn(dir));

      expect(sent).toEqual([{ team_id: ID_LIKE_TEAM.id, authorization: `Bearer ${PERSON_TOKEN}` }]);
    });

    it("sends what may be an id as it is when the credential may not look it up", async ({
      dir,
      server,
    }) => {
      const { sent } = aServerCreatingTeamsProjects(server, { lookup: SCOPE_REFUSAL });

      await createOn(SERVER, dir, ["--team", "team_localadmin"], signedIn(dir));

      expect(sent).toEqual([
        { team_id: "team_localadmin", authorization: `Bearer ${PERSON_TOKEN}` },
      ]);
    });

    it("answers the team that owns the project", async ({ dir, server }) => {
      aServerCreatingTeamsProjects(server);

      const { envelope } = await createOn(
        SERVER,
        dir,
        ["--team", COMPANY_TEAM.name],
        signedIn(dir),
      );

      expect(envelope.data.team_id).toBe(COMPANY_TEAM.id);
    });

    it("fails, naming both teams, when the server gives the project to another team", async ({
      dir,
      server,
    }) => {
      aServerCreatingTeamsProjects(server, { ignoresTeams: true });

      const { envelope } = await createOn(SERVER, dir, ["--team", COMPANY_TEAM.id], signedIn(dir));

      expect({ status: envelope.status, code: envelope.code, details: envelope.details }).toEqual({
        status: "error",
        code: "E_NOT_IMPLEMENTED",
        details: {
          team: COMPANY_TEAM.id,
          server: SERVER,
          project: "proj_new",
          owner: `the team ${PERSONAL_TEAM}`,
        },
      });
    });

    it("sends no team without --team", async ({ dir, server }) => {
      const { sent } = aServerCreatingTeamsProjects(server);

      await createOn(SERVER, dir, [], signedIn(dir));

      expect(sent).toEqual([{ team_id: undefined, authorization: `Bearer ${PERSON_TOKEN}` }]);
    });

    it("is refused with --anonymous, creating nothing", async ({ dir, server }) => {
      const { sent } = aServerCreatingTeamsProjects(server);

      const { envelope } = await createOn(
        SERVER,
        dir,
        ["--team", COMPANY_TEAM.id, "--anonymous"],
        signedIn(dir),
      );

      expect({ status: envelope.status, sent }).toEqual({ status: "error", sent: [] });
    });

    it("is refused to a run nobody signed in for, creating nothing", async ({ dir, server }) => {
      const { sent } = aServerCreatingTeamsProjects(server);

      const { envelope } = await createOn(SERVER, dir, ["--team", COMPANY_TEAM.id], signedOut(dir));

      expect({ code: envelope.code, sent }).toEqual({ code: "E_CREDENTIAL_MISSING", sent: [] });
    });

    it("refuses a name that names no team, creating nothing", async ({ dir, server }) => {
      const { sent } = aServerCreatingTeamsProjects(server);

      const { envelope } = await createOn(SERVER, dir, ["--team", "Nobody's"], signedIn(dir));

      expect({ code: envelope.code, message: envelope.message, sent }).toEqual({
        code: "E_NOT_FOUND",
        message: `No team named "Nobody's" on ${SERVER}, so no project was created`,
        sent: [],
      });
    });

    it("tells a credential that may not look a name up to pass the id", async ({ dir, server }) => {
      aServerCreatingTeamsProjects(server, { lookup: SCOPE_REFUSAL });

      const { envelope } = await createOn(
        SERVER,
        dir,
        ["--team", COMPANY_TEAM.name],
        signedIn(dir),
      );

      expect(envelope).toMatchObject({
        status: "error",
        code: "E_AUTH",
        message: `The team "${COMPANY_TEAM.name}" could not be looked up on ${SERVER}, so no project was created`,
      });
    });

    it.for([
      {
        refusal: { status: 404, code: "team.team_not_found" },
        code: "E_NOT_FOUND",
        message: `${SERVER} has no active team ${COMPANY_TEAM.id} that you belong to, so no project was created`,
      },
      {
        refusal: { status: 403, code: "team.admin_required" },
        code: "E_AUTH",
        message: `You are not an admin of the team ${COMPANY_TEAM.id}, so no project was created`,
      },
    ])(
      "explains the server's $refusal.code",
      async ({ refusal, code, message }, { dir, server }) => {
        aServerCreatingTeamsProjects(server, { refusal });

        const { envelope } = await createOn(
          SERVER,
          dir,
          ["--team", COMPANY_TEAM.id],
          signedIn(dir),
        );

        expect({ code: envelope.code, message: envelope.message }).toEqual({ code, message });
      },
    );

    it.for([
      { refusal: { status: 401, code: "unauthorized" } },
      { refusal: SCOPE_REFUSAL },
      { refusal: { status: 403, code: "claim.no_personal_team" } },
    ])(
      "reports a credential the server refuses with $refusal.code, without suggesting --anonymous",
      async ({ refusal }, { dir, server }) => {
        aServerCreatingTeamsProjects(server, { refusal });

        const { envelope } = await createOn(
          SERVER,
          dir,
          ["--team", COMPANY_TEAM.id],
          signedIn(dir),
        );

        expect(envelope).toMatchObject({
          status: "error",
          code: "E_AUTH",
          message: expect.stringContaining(SERVER),
        });
        expect(JSON.stringify(envelope)).not.toContain("--anonymous");
      },
    );

    it("reports a sign-in that ended, without suggesting --anonymous", async ({
      dir,
      other,
      server,
    }) => {
      aServerCreatingTeamsProjects(server);
      await aSignInWrittenAt(
        other,
        SERVER,
        aSignIn({ access_token_expires_at: EXPIRED, refresh_token: undefined }),
      );

      const { envelope } = await createOn(SERVER, dir, ["--team", COMPANY_TEAM.id], {
        XDG_CONFIG_HOME: other,
      });

      expect(envelope).toMatchObject({
        status: "error",
        code: "E_AUTH",
        next_commands: [expectedPublicCliCommand(`login --server ${SERVER} --cwd ${dir}`)],
      });
      expect(envelope.hint).not.toContain("--anonymous");
    });

    it("refuses ZITADEL_TOKEN for another server, without suggesting --anonymous", async ({
      dir,
    }) => {
      const result = await runCliForTest(
        [
          "project",
          "create",
          "--cwd",
          dir,
          "--origin",
          "http://localhost:3000",
          "--team",
          COMPANY_TEAM.id,
          "--json",
        ],
        {
          ...NO_SIGN_IN,
          ZITADEL_URL: "https://zitadel.elsewhere.example",
          ZITADEL_TOKEN: PERSON_TOKEN,
        },
      );

      expect(parseJson(result.stdout)).toMatchObject({
        status: "error",
        code: "E_CREDENTIAL_MISSING",
      });
      expect(result.stdout).not.toContain("--anonymous");
    });

    it("shows the team's id in the body of a dry run", async ({ dir, server }) => {
      const { sent } = aServerCreatingTeamsProjects(server);

      const { envelope } = await createOn(
        SERVER,
        dir,
        ["--dry-run", "--team", COMPANY_TEAM.id],
        signedIn(dir),
      );

      expect({ body: envelope.data.body, sent }).toEqual({
        body: expect.objectContaining({ team_id: COMPANY_TEAM.id }),
        sent: [],
      });
    });

    it.for([COMPANY_TEAM.name, ID_LIKE_TEAM.name])(
      "says on a dry run that the team's name %s is not looked up",
      async (name, { dir, server }) => {
        const { looked } = aServerCreatingTeamsProjects(server);

        const { envelope } = await createOn(
          SERVER,
          dir,
          ["--dry-run", "--team", name],
          signedIn(dir),
        );

        expect({ body: envelope.data.body, warnings: envelope.warnings, looked }).toEqual({
          body: expect.objectContaining({ team_id: `<the id of the team ${name}>` }),
          warnings: [
            expect.stringContaining("The server was not asked"),
            expect.stringContaining("The team was not looked up"),
          ],
          looked: [],
        });
      },
    );
  });

  describe("an unclaimed project", () => {
    it("reports the claim deadline the server answers", async ({ dir, server }) => {
      aDeploymentWithCells(server, { answer: { claim_deadline: "2026-01-15T00:00:00Z" } });

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedOut(dir));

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

      const { envelope } = await createOn(SERVER, dir, ["--residency", "us1"], signedOut(dir));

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
          "--residency",
          "us1",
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

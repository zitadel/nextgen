import { mkdir, readdir, readFile, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { parseEnv } from "node:util";

import { HttpResponse, http } from "msw";
import type { SetupServer } from "msw/node";
import { PROJECT_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import ignore from "ignore";
import { describe, expect } from "vitest";

import ProjectCreate from "@/cli/commands/project/create";
import { ZitadelError } from "@/lib/errors";
import { mcpServerEntry } from "@/lib/project/mcp-client";
import { it } from "@tests/fixtures";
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
 * Answers project creation on the test server, and the sign-up policy probe
 * as a server that takes the policy, or with `refusesSignupPolicy` as one
 * that does not know it yet.
 *
 * @param server - The test's msw server.
 * @param options - How the probe is answered.
 * @returns What it was sent to create.
 */
function aServerCreatingProjects(
  server: SetupServer,
  { refusesSignupPolicy = false } = {},
): Created {
  const created: Created = [];
  server.use(
    http.post(`${SERVER}/api/v1/projects`, async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      created.push(body);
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
    http.post(`${SERVER}/api/v1/policies/evaluate`, () => {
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
  const result = await runCliForTest([
    "project",
    "create",
    "--cwd",
    cwd,
    "--server",
    SERVER,
    "--origin",
    "http://localhost:3000",
    "--json",
    ...extra,
  ]);
  return {
    result,
    envelope: parseJson(result.stdout) as {
      status: string;
      code?: string;
      data: { project_id: string; files: string[]; next_commands: string[] };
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
});

import { mkdir, writeFile } from "node:fs/promises";
import type { SetupServer } from "msw/node";
import { join } from "node:path";

import {
  type GetRelease200,
  type ListEvents200,
  type ListEventsParams,
  type ListSchemas200,
  type ListSchemasParams,
  QueryRoleAssignmentsBodyFilterItemOperation,
  QueryApplicationsBodyFilterItemOperation,
  QueryConnectionsBodyFilterItemOperation,
  QuerySessionsBodyFilterItemOperation,
  QueryTeamsBodyFilterItemOperation,
  type QueryUsers200,
  QueryUsersBodyFilterItemOperation,
} from "@zitadel/api/generated/model";
import { pagedFunctions } from "@zitadel/api/client";
import { HttpResponse, http } from "msw";
import { describe, expect, vi } from "vitest";

import { it } from "@tests/fixtures";

import {
  CreateUserBody,
  GetTeamResponse,
  GetUserResponse,
  UpdateUserBody,
  QueryUsersBody,
  QueryUsersResponse,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";

import {
  CONNECTION_CREATE_BODY,
  type CheckedRegistry,
  create,
  get,
  list,
  type Platform,
  RESOURCES,
  range,
  releasePointers,
  resource,
  update,
} from "@/cli/commands/resources";
import { COMMANDS, WORKFLOW_COMMANDS } from "@/index";
import type { Facts } from "@/cli/core/base";
import { idArg } from "@/cli/core/crud/shared";
import { parseArg } from "@tests/helpers/inputs";
import { aConfigAt } from "@tests/helpers/suggestions";
import { tabulate } from "@tests/helpers/tabulate";
import {
  definitionOf,
  describeBody,
  type Json,
  parseFilter,
  parseSort,
  type ResourceDescriptor,
} from "@/cli/core/crud";
import { expectedPublicCliCommand, parseJson, runCliForTest } from "@tests/helpers/run-cli";
import { projectOf } from "@tests/helpers/api-answers";
import { aSignIn } from "@tests/helpers/sign-in";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

const SERVER = "https://preview.zitadel.com";
const OPERATIONS = ["equals", "greater_than"] as const;

/**
 * Makes a directory a project of the platform's, with a secret.
 *
 * @param cwd - The directory.
 * @returns Once the project's files are written.
 */
async function makeProject(cwd: string): Promise<void> {
  await mkdir(join(cwd, ".zitadel"), { recursive: true });
  await writeFile(
    join(cwd, ".zitadel/secret"),
    JSON.stringify({
      project_id: "proj_test",
      project_secret: "sk_proj_test_full",
      preview_secret: "sk_proj_test_preview",
      primary_origins: [],
      preview_origins: [],
      created_at: "2026-01-01T00:00:00Z",
    }),
  );
}

const user = (id: string) => ({
  id,
  schema: "sch_default",
  attributes: { email: `${id}@example.com` },
  identifier: `${id}@example.com`,
  identifier_property: "email",
  metadata: {
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    status: "active",
  },
});

async function run(cwd: string, argv: string[]) {
  return runCliForTest([...argv, "--cwd", cwd, "--server", SERVER, "--json", "--non-interactive"]);
}

/** The registry as the factory sees it, so a heterogeneous table still types. */
const entries = (): Array<[string, ResourceDescriptor<Platform>]> =>
  Object.entries(RESOURCES) as Array<[string, ResourceDescriptor<Platform>]>;

describe("resource registry", () => {
  it("registers list/get/create/update/delete commands for every entry", () => {
    for (const [topic, resource] of entries()) {
      expect(COMMANDS[`${topic}:list`], `${topic}:list`).toBeDefined();
      expect(COMMANDS[`${topic}:get`], `${topic}:get`).toBeDefined();
      // `release`, `application` and `project` mix generated reads (list/get)
      // with hand-written create under one singular topic, so the "a write
      // command exists iff the registry declares it" invariant does not hold —
      // those creates live in src/index.ts.
      if (topic === "release" || topic === "application" || topic === "project") {
        continue;
      }
      expect(Boolean(COMMANDS[`${topic}:create`])).toBe(Boolean(resource.create));
      expect(Boolean(COMMANDS[`${topic}:update`])).toBe(Boolean(resource.update));
      const deleteVerb = resource.delete?.verb ?? "delete";
      expect(Boolean(COMMANDS[`${topic}:${deleteVerb}`])).toBe(Boolean(resource.delete));
    }
  });

  it.each([
    ["user:create", { action: "create", resource_type: "user" }],
    ["user:update", { action: "update", resource_type: "user" }],
    ["user:delete", { action: "delete", resource_type: "user" }],
    ["team:create", { action: "create", resource_type: "team" }],
    ["team:update", { action: "update", resource_type: "team" }],
    ["team:deactivate", { action: "deactivate", resource_type: "team" }],
    ["role-assignment:create", { action: "create", resource_type: "role_assignment" }],
    ["role-assignment:delete", { action: "delete", resource_type: "role_assignment" }],
    ["user:list", {}],
    ["user:get", {}],
    ["session:revoke", {}],
    ["project:update", {}],
  ])("reports %s as the action and resource it changes, if any", (id, expected) => {
    const Command = COMMANDS[id] as unknown as new (
      argv: string[],
      config: ReturnType<typeof aConfigAt>,
    ) => { describe(): Facts };
    const facts = new Command([], aConfigAt("0.0.0-test")).describe();

    expect({ action: facts.action, resource_type: facts.resource_type }).toEqual({
      action: undefined,
      resource_type: undefined,
      ...expected,
    });
  });

  it("gives every generated project command --env and --env-file, and no --environment flag", () => {
    // Your projects and the platform's own accounts act as you and name no
    // project's environment; "the platform's own accounts act as you" covers
    // them.
    const generated = Object.entries(COMMANDS).filter(
      ([id, command]) =>
        definitionOf(command) !== undefined &&
        !id.startsWith("platform:") &&
        !id.startsWith("project:"),
    );
    expect(generated.length).toBeGreaterThan(0);
    for (const [id, command] of generated) {
      const flags = { ...command.baseFlags, ...command.flags };
      expect(Object.keys(flags), id).toEqual(expect.arrayContaining(["env", "env-file"]));
      expect(Object.keys(flags), id).not.toContain("environment");
      expect(
        Object.entries(flags)
          .filter(([, flag]) => flag.char === "e")
          .map(([name]) => name),
        id,
      ).toEqual(["env"]);
    }
  });

  it("reads the project and credential of --env-file", async ({ server, dir: cwd }) => {
    const file = join(cwd, "staging.env");
    await writeFile(file, "ZITADEL_PROJECT_ID=proj_staging\nZITADEL_PROJECT_SECRET=sk_staging\n");
    const seen: { project: string | null; authorization: string | null }[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/teams/query`, ({ request }) => {
        seen.push({
          project: projectOf(request.url),
          authorization: request.headers.get("authorization"),
        });
        return HttpResponse.json({ teams: [] });
      }),
    );

    const res = await run(cwd, ["team", "list", "--env-file", file]);

    expect(res.exitCode).toBe(0);
    expect(seen.at(-1)).toEqual({ project: "proj_staging", authorization: "Bearer sk_staging" });
  });

  // A read and a write verb, since the flag reached both through the generated
  // command's own flags and the base flags it inherits.
  it.for<[string, string[]]>([
    ["a read verb", ["user", "list", "--environment", "prod"]],
    ["a write verb", ["team", "create", "--name", "t", "--environment", "production"]],
  ])(
    "refuses the environment flag on %s before any request",
    async ([_case, argv], { dir: cwd }) => {
      await makeProject(cwd);

      const res = await run(cwd, argv);

      expect(res.exitCode).toBe(3);
      const json = parseJson(res.stdout) as { code: string; message: string };
      expect(json.code).toBe("E_VALIDATION");
      expect(json.message).toContain("Nonexistent flag");
    },
  );

  it("gives every field of every write a flag of its own, so none shadows another", () => {
    // A field whose flag would collide gets none (ADR 071 §2), which is safe
    // but loses the flag; this is where a schema change that causes one shows.
    const checked: string[] = [];
    for (const [topic, resource] of entries()) {
      for (const [verb, spec] of [
        ["create", resource.create],
        ["update", resource.update],
      ] as const) {
        if (!spec) {
          continue;
        }
        const command = COMMANDS[`${topic}:${verb}`];
        for (const field of describeBody(spec.schema, { root: spec.root })) {
          if (field.kind === "json") {
            continue;
          }
          expect(field.flag, `${topic} ${verb} ${field.name}`).toBeDefined();
          expect(Object.keys(command?.flags ?? {}), `${topic} ${verb}`).toContain(field.flag);
          checked.push(`${topic}:${verb}:${field.name}`);
        }
      }
    }
    expect(checked.length).toBeGreaterThan(20);
  });

  it("advertises only filter and sort fields the generated query schemas accept", () => {
    // Only a spec carrying `body` is sent as a structured query, and that body
    // is the authority on which fields exist. A GET list has no such schema,
    // so its fields are pinned by the live tests below instead.
    const checked: string[] = [];
    for (const [topic, resource] of entries()) {
      const list = resource.list;
      if (!list?.body) {
        continue;
      }
      checked.push(topic);
      for (const { field } of list.filters ?? []) {
        const result = list.body.safeParse({
          filter: [{ field, operation: "equals", value: "x" }],
        });
        expect(result.success, `${topic} filter field ${field}`).toBe(true);
      }
      for (const field of list.sorts ?? []) {
        const result = list.body.safeParse({ sorting: { field, direction: "asc" } });
        expect(result.success, `${topic} sort field ${field}`).toBe(true);
      }
      expect(
        list.body.safeParse({ filter: [{ field: "not_a_field", operation: "equals", value: "x" }] })
          .success,
      ).toBe(false);
    }
    // Guard against this check quietly covering nothing, which is what it did
    // when the registry shape changed underneath it.
    expect(checked.length).toBe(10);
  });
});

describe("filter grammar", () => {
  it("parses field=op:value and defaults the operation to equals", () => {
    const fields = [
      { field: "status", operations: OPERATIONS },
      { field: "created_at", operations: OPERATIONS },
      { field: "id", operations: OPERATIONS },
    ];
    expect(parseFilter("status=active", fields, OPERATIONS)).toMatchObject({
      operation: "equals",
      value: "active",
    });
    expect(
      parseFilter("created_at=greater_than:2026-01-01T00:00:00Z", fields, OPERATIONS),
    ).toMatchObject({
      operation: "greater_than",
      value: "2026-01-01T00:00:00Z",
    });
    expect(parseFilter("id=equals:a:b", fields, OPERATIONS)).toMatchObject({
      operation: "equals",
      value: "a:b",
    });
    expect(() => parseFilter("nonsense", fields, OPERATIONS)).toThrow(/Invalid --filter/);
  });

  it("parses field:direction and defaults to asc", () => {
    expect(parseSort("created_at:desc", ["created_at"])).toEqual({
      field: "created_at",
      direction: "desc",
    });
    expect(parseSort("created_at", ["created_at"])).toEqual({
      field: "created_at",
      direction: "asc",
    });
  });
});

describe("user list", () => {
  it("sends filters and sorting in the query body and returns a page", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, async ({ request }) => {
        bodies.push(await request.json());
        expect(request.headers.get("authorization")).toBe("Bearer sk_proj_test_full");
        return HttpResponse.json({
          users: [user("user_1"), user("user_2")],
          next_page_token: "p2",
        });
      }),
    );

    const res = await run(cwd, [
      "user",
      "list",
      "--filter",
      "status=active",
      "--filter",
      "created_at=greater_than:2026-01-01T00:00:00Z",
      "--sort",
      "created_at:desc",
      "--limit",
      "2",
    ]);

    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({
      limit: 2,
      sorting: { field: "created_at", direction: "desc" },
      filter: [
        { field: "status", operation: "equals", value: "active" },
        { field: "created_at", operation: "greater_than", value: "2026-01-01T00:00:00Z" },
      ],
    });
    const json = parseJson(res.stdout) as {
      status: string;
      command: string;
      data: { items: Array<{ id: string }>; count: number; next_page_token: string | null };
    };
    expect(json.status).toBe("ok");
    expect(json.command).toBe("user:list");
    expect(json.data.count).toBe(2);
    expect(json.data.items.map((u) => u.id)).toEqual(["user_1", "user_2"]);
    expect(json.data.next_page_token).toBe("p2");
  });

  it("drains every page with --all", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const tokens: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, async ({ request }) => {
        const body = (await request.json()) as { page_token?: string };
        tokens.push(body.page_token ?? null);
        return body.page_token
          ? HttpResponse.json({ users: [user("user_2")] })
          : HttpResponse.json({ users: [user("user_1")], next_page_token: "p2" });
      }),
    );

    const res = await run(cwd, ["user", "list", "--all"]);
    expect(res.exitCode).toBe(0);
    expect(tokens).toEqual([null, "p2"]);
    const json = parseJson(res.stdout) as { data: { count: number; next_page_token: null } };
    expect(json.data.count).toBe(2);
    expect(json.data.next_page_token).toBeNull();
  });

  it("follows a cursor back as the server wrote it with --all", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const tokens: unknown[] = [];
    server.use(
      http.post<never, { page_token?: string }>(
        `${SERVER}/api/v1/projects/:projectId/users/query`,
        async ({ request }) => {
          const body = await request.json();
          tokens.push(body.page_token ?? null);
          return body.page_token
            ? HttpResponse.json({ users: [user("user_2")] })
            : HttpResponse.json({ users: [user("user_1")], next_page_token: "p\u001b2" });
        },
      ),
    );

    await run(cwd, ["user", "list", "--all"]);

    expect(tokens).toEqual([null, "p\u001b2"]);
  });

  it("follows a cursor back as the server wrote it on a GET list with --all", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const tokens: (string | null)[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/events`, ({ request }) => {
        const token = new URL(request.url).searchParams.get("page_token");
        tokens.push(token);
        return HttpResponse.json({
          events: [],
          next_page_token: token === null ? "p\u001b2" : null,
        });
      }),
    );

    await run(cwd, ["event", "list", "--all"]);

    expect(tokens).toEqual([null, "p\u001b2"]);
  });

  it("writes a control character the server sent as an escape, and the cursor back as it came", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({
          users: [{ ...user("user_1"), identifier: "a\u001b[2J" }],
          next_page_token: "p\u001b2",
        }),
      ),
    );

    const res = await run(cwd, ["user", "list"]);

    // The bytes are what a terminal reads, and the serialiser spells a control
    // character out in them, so printing the output cannot drive the terminal.
    expect(res.stdout).toContain("a\\u001b[2J");
    // The value itself is the server's, so a script that sends the cursor back
    // sends what it was given: escaping it into the data would have changed it.
    expect(parseJson(res.stdout)).toMatchObject({
      data: { items: [{ identifier: "a\u001b[2J" }], next_page_token: "p\u001b2" },
    });
  });

  it("rejects an unknown filter field before any request", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["user", "list", "--filter", "email=a@b.c"]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { status: string; code: string; hint?: string };
    expect(json.status).toBe("error");
    expect(json.code).toBe("E_VALIDATION");
    expect(json.hint).toContain("Filterable fields");
  });

  it("emits tab-separated rows when stdout is not a terminal", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1"), user("user_2")] }),
      ),
    );
    const res = await runCliForTest([
      "user",
      "list",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);
    expect(res.exitCode).toBe(0);
    // The registry's columns for users: id, schema, status, created_at.
    const rows = res.stdout.trim().split("\n");
    expect(rows).toHaveLength(2);
    expect(rows[0]?.split("\t")).toEqual([
      "user_1",
      "user_1@example.com",
      "active",
      "2026-01-01T00:00:00Z",
    ]);
    // No header, no footer, no hint: the aligned table is for a terminal.
    expect(res.stdout).not.toContain("created_at");
    expect(res.stdout).not.toContain("2 users");
  });

  it("takes --plain to force the machine form", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")] }),
      ),
    );
    const res = await runCliForTest([
      "user",
      "list",
      "--plain",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);
    expect(res.exitCode).toBe(0);
    expect(res.stdout.trim().split("\t")[0]).toBe("user_1");
  });
});

describe("get rendering", () => {
  it("lays the record out field by field on a terminal", async ({ server, dir: cwd, terminal }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    terminal.tty(true);

    const res = await runCliForTest([
      "user",
      "get",
      "user_1",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);

    expect(res.exitCode).toBe(0);
    // Headed by what identifies the user, then labelled fields — not raw JSON.
    expect(res.stdout).toContain("user_1@example.com");
    expect(res.stdout).toMatch(/status\s+active/);
    expect(res.stdout).not.toContain('"metadata": {');
  });

  it("prints the whole object as plain text when piped, and JSON only with --json", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    const res = await runCliForTest([
      "user",
      "get",
      "user_1",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);

    expect(res.exitCode).toBe(0);
    expect(res.stdout).toMatch(/id\s+user_1/);
    expect(res.stdout).toMatch(/schema\s+sch_default/);
    expect(() => {
      JSON.parse(res.stdout);
    }).toThrow();
  });

  it("takes --fields on a terminal too", async ({ server, dir: cwd, terminal }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    terminal.tty(true);

    const res = await runCliForTest([
      "user",
      "get",
      "user_1",
      "--fields",
      "attributes.email",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);

    expect(res.stdout).toMatch(/email\s+user_1@example\.com/);
    expect(res.stdout).not.toContain("status");
  });

  it("shows a policy's config, the setting a reader looks it up for", async ({
    server,
    dir: cwd,
    terminal,
  }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/policies/pol_1`, () =>
        HttpResponse.json({
          id: "pol_1",
          revision_id: "polrev_1",
          project_id: "proj_test",
          policy: "password",
          config: { min_length: 12 },
          created_at: "2026-01-01T00:00:00Z",
          updated_at: "2026-01-01T00:00:00Z",
        }),
      ),
    );

    terminal.tty(true);

    const res = await runCliForTest([
      "policy",
      "get",
      "pol_1",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);

    expect(res.exitCode).toBe(0);
    expect(res.stdout).toMatch(/config\s+\{"min_length":12\}/);
  });

  it("shows an empty config, which says the policy enforces nothing", async ({
    server,
    dir: cwd,
    terminal,
  }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/policies/pol_1`, () =>
        HttpResponse.json({
          id: "pol_1",
          revision_id: "polrev_1",
          project_id: "proj_test",
          policy: "password",
          config: {},
          created_at: "2026-01-01T00:00:00Z",
          updated_at: "2026-01-01T00:00:00Z",
        }),
      ),
    );

    terminal.tty(true);

    const res = await runCliForTest([
      "policy",
      "get",
      "pol_1",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);

    expect(res.exitCode).toBe(0);
    expect(res.stdout).toMatch(/config\s+\{\}/);
  });
});

describe("policy", () => {
  const policy = {
    id: "pol_1",
    revision_id: "polrev_1",
    project_id: "proj_test",
    policy: "password",
    config: { min_length: 15 },
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };

  it("gets a policy by id", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/policies/pol_1`, ({ request }) => {
        expect(projectOf(request.url)).toBe("proj_test");
        return HttpResponse.json(policy);
      }),
    );

    const res = await run(cwd, ["policy", "get", "pol_1"]);

    expect(res.exitCode).toBe(0);
    expect((parseJson(res.stdout) as { data: { id: string } }).data.id).toBe("pol_1");
  });

  it("gets a policy by its operation through the list's filter", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const queries: URLSearchParams[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/policies`, ({ request }) => {
        queries.push(new URL(request.url).searchParams);
        return HttpResponse.json({ policies: [policy], next_page_token: null });
      }),
    );

    const res = await run(cwd, ["policy", "get", "password"]);

    expect(res.exitCode).toBe(0);
    expect(queries.at(-1)?.get("policy")).toBe("password");
    expect((parseJson(res.stdout) as { data: { id: string } }).data.id).toBe("pol_1");
  });

  it("answers E_NOT_FOUND for an operation the project has no policy for", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/policies`, () =>
        HttpResponse.json({ policies: [], next_page_token: null }),
      ),
    );

    const res = await run(cwd, ["policy", "get", "password"]);

    expect(res.exitCode).toBe(4);
    expect((parseJson(res.stdout) as { code: string }).code).toBe("E_NOT_FOUND");
  });

  it("answers E_NOT_FOUND for a name that is neither an id nor an operation, without a request", async ({
    dir: cwd,
  }) => {
    await makeProject(cwd);

    const res = await run(cwd, ["policy", "get", "passwords"]);

    expect(res.exitCode).toBe(4);
    expect((parseJson(res.stdout) as { code: string }).code).toBe("E_NOT_FOUND");
  });

  it("lists policies narrowed to one operation", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const queries: URLSearchParams[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/policies`, ({ request }) => {
        queries.push(new URL(request.url).searchParams);
        return HttpResponse.json({ policies: [policy], next_page_token: null });
      }),
    );

    const res = await run(cwd, ["policy", "list", "--filter", "policy=password"]);

    expect(res.exitCode).toBe(0);
    expect(queries.at(-1)?.get("policy")).toBe("password");
    expect((parseJson(res.stdout) as { data: { count: number } }).data.count).toBe(1);
  });
});

describe("user get / create / update / delete", () => {
  it("gets one user by id", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );
    const res = await run(cwd, ["user", "get", "user_1"]);
    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { data: { id: string } };
    expect(json.data.id).toBe("user_1");
  });

  it("maps a platform 404 to E_NOT_FOUND", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/users/user_missing`, () =>
        HttpResponse.json({ code: "user.not_found", message: "no such user" }, { status: 404 }),
      ),
    );
    const res = await run(cwd, ["user", "get", "user_missing"]);
    expect(res.exitCode).toBe(4);
    expect((parseJson(res.stdout) as { code: string }).code).toBe("E_NOT_FOUND");
  });

  it("creates a user from --data, scoping by project_id, and suggests the get command", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const urls: string[] = [];
    const bodies: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users`, async ({ request }) => {
        urls.push(request.url);
        bodies.push(await request.json());
        return HttpResponse.json(user("user_new"), { status: 201 });
      }),
    );
    const res = await run(cwd, [
      "user",
      "create",
      "--data",
      JSON.stringify({ schema: "sch_default", attributes: { email: "new@example.com" } }),
    ]);
    expect(res.exitCode).toBe(0);
    expect(projectOf(urls.at(-1) ?? "")).toBe("proj_test");
    expect(bodies.at(-1)).toEqual({
      schema: "sch_default",
      attributes: { email: "new@example.com" },
    });
    const json = parseJson(res.stdout) as { data: { id: string; next_commands: string[] } };
    expect(json.data.id).toBe("user_new");
    expect(json.data.next_commands[0]).toContain("user get user_new");
  });

  it("creates from --file", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const file = join(cwd, "user.json");
    await writeFile(file, JSON.stringify({ schema: "sch_default", attributes: {} }));
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users`, () =>
        HttpResponse.json(user("user_file"), { status: 201 }),
      ),
    );
    const res = await run(cwd, ["user", "create", "--file", file]);
    expect(res.exitCode).toBe(0);
    expect((parseJson(res.stdout) as { data: { id: string } }).data.id).toBe("user_file");
  });

  it("rejects a body whose field has the wrong type, without calling the API", async ({
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["team", "create", "--data", JSON.stringify({ name: 42 })]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as {
      code: string;
      message: string;
      details: { issues: unknown[] };
    };
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toBe("Body does not match the API schema");
    expect(json.details.issues.length).toBeGreaterThan(0);
  });

  it("names the missing field when --data omits a required one", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["user", "create", "--data", JSON.stringify({ attributes: {} })]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { message: string; details: { missing: string[] } };
    expect(json.message).toBe("user create is missing required field: --schema");
    expect(json.details.missing).toEqual(["schema"]);
  });

  it("previews a create with --dry-run", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, [
      "user",
      "create",
      "--dry-run",
      "--data",
      JSON.stringify({ schema: "sch_default", attributes: {} }),
    ]);
    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { data: { dry_run: boolean; verb: string } };
    expect(json.data).toMatchObject({ dry_run: true, verb: "create", topic: "user" });
  });

  it("patches a user", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"));
      }),
    );
    const res = await run(cwd, [
      "user",
      "update",
      "user_1",
      "--data",
      JSON.stringify({ attributes: { givenName: "Ada" } }),
    ]);
    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({ attributes: { givenName: "Ada" } });
  });

  it("asks the server on a dry run of a user update, and only then", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"));
      }),
    );
    const update = ["user", "update", "user_1", "--set", "attributes.givenName=Ada"];

    const res = await run(cwd, [...update, "--dry-run"]);
    await run(cwd, update);

    expect(res.exitCode).toBe(0);
    // A real update sends no dry_run at all: a server from before the field
    // refuses any body that names it, false included.
    expect(bodies).toEqual([
      { attributes: { givenName: "Ada" }, dry_run: true },
      { attributes: { givenName: "Ada" } },
    ]);
    const json = parseJson(res.stdout) as { data: Record<string, unknown> };
    expect(json.data).toMatchObject({
      dry_run: true,
      id: "user_1",
      body: { attributes: { givenName: "Ada" } },
      result: { id: "user_1" },
    });
  });

  it("leaves dry_run to --dry-run, never to the body flags", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"));
      }),
    );

    await run(cwd, [
      "user",
      "update",
      "user_1",
      "--set",
      "attributes.givenName=Ada",
      "--set",
      "dry_run:=true",
    ]);

    expect(bodies.filter((body) => (body as { dry_run?: unknown }).dry_run !== undefined)).toEqual(
      [],
    );
  });

  it("answers a refused dry run with one error envelope naming the fields", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(
          {
            code: "req.invalid",
            message: "invalid request",
            details: { details: { fields: ["attributes.phones.0.fax"] } },
          },
          { status: 400 },
        ),
      ),
    );

    const res = await run(cwd, [
      "user",
      "update",
      "user_1",
      "--set",
      "attributes.givenName=Ada",
      "--dry-run",
    ]);

    expect(res.exitCode).not.toBe(0);
    const json = parseJson(res.stdout) as { code: string; details: unknown };
    expect(json.code).toBe("E_VALIDATION");
    expect(JSON.stringify(json.details)).toContain("attributes.phones.0.fax");
  });

  it("requires --force to delete non-interactively", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["user", "delete", "user_1"]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { code: string; next_commands: string[] };
    expect(json.code).toBe("E_CONFIRMATION_REQUIRED");
    expect(json.next_commands[0]).toContain("user delete user_1 --force");
  });

  it("deletes with --force", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const hits: true[] = [];
    server.use(
      http.delete(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () => {
        hits.push(true);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const res = await run(cwd, ["user", "delete", "user_1", "--force"]);
    expect(res.exitCode).toBe(0);
    expect(hits.length > 0).toBe(true);
    expect((parseJson(res.stdout) as { data: unknown }).data).toEqual({
      title: "Deleted user user_1",
      id: "user_1",
      deleted: true,
    });
  });
});

describe("--file -", () => {
  it("fails fast when nothing is piped in, instead of waiting on the keyboard", async ({
    dir: cwd,
    terminal: _terminal,
  }) => {
    await makeProject(cwd);

    const res = await run(cwd, ["user", "create", "--file", "-"]);

    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { code: string; message: string; hint: string };
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toBe("--file - reads the body from a pipe, but nothing is piped in");
    expect(json.hint).toContain("--data");
  });
});

/** A value typed to a write that must never come back out. */
const CANARY = "s3cr3t-canary-7f3a";

/** What an id may look like, tried in turn until the resource's own check takes one. */
const SAMPLE_IDS = (topic: string): string[] => [
  `${noun(topic)}_1`,
  `${noun(topic).slice(0, 3)}_1`,
  "01JTESTAAAAAAAAAAAAAAAAAAA",
  "given_1",
];

/** A topic's noun, without the scope it lives in: `user` for `platform:user`. */
const noun = (topic: string): string => topic.split(":").at(-1) ?? topic;

/** An id the resource accepts, so a write reaches its body instead of refusing the id. */
const idFor = (topic: string, resource: ResourceDescriptor<Platform>): string => {
  const schema = resource.idSchema as
    | { safeParse: (value: unknown) => { success: boolean } }
    | undefined;
  const found = SAMPLE_IDS(topic).find((candidate) => {
    return schema === undefined || schema.safeParse(candidate).success;
  });
  if (found === undefined) {
    throw new Error(`no sample id for ${topic}: add one to SAMPLE_IDS`);
  }

  return found;
};

/** Every generated write: the topic, the verb, and the arguments it cannot run without. */
const WRITES = entries().flatMap(([topic, resource]) => {
  return (["create", "update"] as const).flatMap((verb) => {
    const command = COMMANDS[`${topic}:${verb}`];
    if (command === undefined || Object.hasOwn(WORKFLOW_COMMANDS, `${topic}:${verb}`)) {
      return [];
    }
    const required = Object.values(command.args ?? {}).filter((arg) => {
      return arg.required === true;
    });
    return [
      {
        topic,
        verb,
        given: required.map(() => {
          return idFor(topic, resource);
        }),
      },
    ];
  });
});

describe("--file - on every write, at a terminal", () => {
  it("covers every generated create and update", () => {
    const generated = Object.keys(COMMANDS).filter((id) => {
      return (
        /:(create|update)$/.test(id) &&
        !Object.hasOwn(WORKFLOW_COMMANDS, id) &&
        entries().some(([topic]) => id === `${topic}:create` || id === `${topic}:update`)
      );
    });

    expect(WRITES.map(({ topic, verb }) => `${topic}:${verb}`).sort()).toEqual(generated.sort());
  });

  it.for(WRITES)(
    "$topic $verb refuses, and suggests the run again with a path",
    async ({ topic, verb, given }, { dir: cwd, terminal: _terminal }) => {
      await makeProject(cwd);

      const res = await run(cwd, [...topic.split(":"), verb, ...given, "--file", "-"]);

      expect(res.exitCode).toBe(3);
      expect(parseJson(res.stdout)).toMatchObject({
        next_commands: [
          expect.stringContaining(
            [...topic.split(":"), verb, ...given, "--file '<path>'"].join(" "),
          ),
        ],
      });
    },
  );
});

/** Every repeatable `key=value` flag of a generated write, with the write it belongs to. */
const RECORD_FLAGS = WRITES.flatMap(({ topic, verb, given }) => {
  const flags = COMMANDS[`${topic}:${verb}`]?.flags ?? {};
  return Object.entries(flags)
    .filter(([name, flag]) => {
      return (
        name !== "set" &&
        flag.type === "option" &&
        flag.multiple === true &&
        /key:?=value/.test(flag.description ?? "")
      );
    })
    .map(([name]) => {
      return { topic, verb, given, flag: name };
    });
});

describe("a secret typed twice to a repeatable flag of a write", () => {
  it("is found on the writes that take one", () => {
    expect(RECORD_FLAGS.length).toBeGreaterThan(0);
  });

  it.for(RECORD_FLAGS)(
    "$topic $verb --$flag never prints the first, whichever the last is",
    async ({ topic, verb, given, flag }, { dir: cwd, terminal: _terminal }) => {
      await makeProject(cwd);

      const res = await run(cwd, [
        ...topic.split(":"),
        verb,
        ...given,
        "--file",
        "-",
        `--${flag}`,
        `password=${CANARY}`,
        `--${flag}`,
        "password:=null",
      ]);

      expect(res.stdout + res.stderr).not.toContain(CANARY);
    },
  );
});

describe("piped output", () => {
  it("omits the project and server lines when stdout is not a terminal", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")] }),
      ),
    );

    // The harness captures stdout, so process.stdout.isTTY is undefined here —
    // the same condition a pipe or a redirect creates.
    const res = await runCliForTest([
      "user",
      "list",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);

    expect(res.exitCode).toBe(0);
    expect(res.stdout).not.toContain("Project   ");
    expect(res.stdout).not.toContain("Server    ");
    // The result itself still travels on stdout, as one record per line.
    expect(res.stdout.trim()).toBe("user_1\tuser_1@example.com\tactive\t2026-01-01T00:00:00Z");
  });
});

describe("the drain spinner", () => {
  it("is stopped when a page fails, so it does not outlive the command", async ({
    server,
    dir: cwd,
    terminal,
  }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ code: "boom" }, { status: 500 }),
      ),
    );

    // The spinner holds a SIGINT handler between start and stop; counting them
    // proves the failing drain released it.
    terminal.tty(true);
    const before = process.listenerCount("SIGINT");
    // Human mode on purpose: `--json` silences the spinner, so a run with it
    // would prove nothing.
    const res = await runCliForTest([
      "user",
      "list",
      "--all",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
      "--no-telemetry",
    ]);
    expect(res.exitCode).toBe(4);
    expect(process.listenerCount("SIGINT")).toBe(before);
  });
});

describe("field validation is independent of the data", () => {
  it("refuses an unknown path before any request is made", async ({ dir: cwd }) => {
    await makeProject(cwd);
    // No handler is registered: reaching the server would fail the test.
    const res = await run(cwd, ["user", "list", "--fields", "id,emial"]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { message: string; details: { available: string[] } };
    expect(json.message).toContain("No such column: emial");
    expect(json.details.available).toContain("attributes.<key>");
  });

  it("refuses the same path on an empty page, where sampling could not judge", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [] }),
      ),
    );

    const res = await run(cwd, ["user", "list", "--fields", "id,emial"]);
    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toContain(
      "No such column: emial",
    );
  });

  it("accepts a path under the open attributes record", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")] }),
      ),
    );

    const res = await run(cwd, ["user", "list", "--fields", "id,attributes.email"]);
    expect(res.exitCode).toBe(0);
  });
});

describe("chosen columns", () => {
  it("takes --fields, resolving nested paths", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")] }),
      ),
    );

    const res = await run(cwd, ["user", "list", "--fields", "id,attributes.email"]);
    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { data: { items: Array<Record<string, unknown>> } };
    expect(Object.keys(json.data.items[0] ?? {}).sort()).toEqual(["attributes", "id"]);

    const rows = await runCliForTest([
      "user",
      "list",
      "--fields",
      "id,attributes.email",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);
    expect(rows.stdout.trim()).toBe("user_1\tuser_1@example.com");
  });

  it("names the columns a record actually has when a path is wrong", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")] }),
      ),
    );

    const res = await run(cwd, ["user", "list", "--fields", "id,nope"]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as {
      code: string;
      message: string;
      details: { missing: string[]; available: string[] };
    };
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toContain("No such column: nope");
    expect(json.details.missing).toEqual(["nope"]);
    // Derived from the response schema, so an open record is reported as a
    // prefix rather than as whatever keys this page happened to carry.
    expect(json.details.available).toContain("attributes.<key>");
    expect(json.details.available).toContain("metadata.status");
  });

  it("validates --fields on get whether the output is piped or not", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    const res = await run(cwd, ["user", "get", "user_1", "--fields", "nope"]);
    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toContain(
      "No such column: nope",
    );
  });

  it("rejects an empty --fields", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")] }),
      ),
    );
    const res = await run(cwd, ["user", "list", "--fields", " , "]);
    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toContain(
      "At least one column is needed",
    );
  });
});

describe("next page suggestion", () => {
  it("suggests a runnable next page that repeats the sorting and filters", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")], next_page_token: "p2" }),
      ),
    );

    const res = await run(cwd, [
      "user",
      "list",
      "--limit",
      "1",
      "--sort",
      "created_at:asc",
      "--filter",
      "status=active",
    ]);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { data: { next_commands: string[] } };
    expect(json.data.next_commands).toHaveLength(1);
    expect(json.data.next_commands[0]).toContain(
      "user list --limit 1 --sort created_at:asc --filter status=active --page-token p2 --json",
    );
  });

  it("repeats the named parameters of a GET-backed list", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/events`, () =>
        HttpResponse.json({ events: [{ id: "evt_1" }], next_page_token: "p2" }),
      ),
    );

    const res = await run(cwd, [
      "event",
      "list",
      "--filter",
      "category=entity",
      "--filter",
      "category=auth",
      "--limit",
      "1",
    ]);

    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { data: { next_commands: string[] } };
    expect(json.data.next_commands[0]).toContain(
      "event list --filter category=entity --filter category=auth --limit 1 --page-token p2 --json",
    );
  });

  it("quotes a value a shell would otherwise split", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/teams/query`, () =>
        HttpResponse.json({ teams: [], next_page_token: "p2" }),
      ),
    );

    const res = await run(cwd, ["team", "list", "--filter", "name=contains:two words"]);
    expect(res.exitCode).toBe(0);
    const json = parseJson(res.stdout) as { data: { next_commands: string[] } };
    expect(json.data.next_commands[0]).toContain("--filter 'name=contains:two words'");
  });

  it("suggests nothing on the last page", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")] }),
      ),
    );

    const res = await run(cwd, ["user", "list"]);
    const json = parseJson(res.stdout) as {
      data: { next_page_token: null; next_commands?: string[] };
    };
    expect(json.data.next_page_token).toBeNull();
    expect(json.data.next_commands).toBeUndefined();
  });

  it("suggests nothing after --all drained every page", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const pages = [{ users: [user("user_1")], next_page_token: "p2" }, { users: [user("user_2")] }];
    const served = vi.fn();
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () => {
        served();
        return HttpResponse.json(pages[served.mock.calls.length - 1] ?? {});
      }),
    );

    const res = await run(cwd, ["user", "list", "--all"]);
    const json = parseJson(res.stdout) as { data: { next_commands?: string[] } };
    expect(json.data.next_commands).toBeUndefined();
  });
});

describe("body field flags", () => {
  it("builds the body from one flag per schema field", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/teams/query`, () =>
        HttpResponse.json({ teams: [] }),
      ),
      http.post(`${SERVER}/api/v1/projects/:projectId/teams`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ id: "team_1", name: "platform" }, { status: 201 });
      }),
    );

    const res = await run(cwd, ["team", "create", "--name", "platform"]);
    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({ name: "platform" });
  });

  it("collects repeated key=value entries into an open record", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"), { status: 201 });
      }),
    );

    const res = await run(cwd, [
      "user",
      "create",
      "--schema",
      "sch_default",
      "--attributes",
      "email=ada@example.com",
      "--attributes",
      "givenName=Ada",
    ]);
    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({
      schema: "sch_default",
      attributes: { email: "ada@example.com", givenName: "Ada" },
    });
  });

  it("lets a field flag override the same key in --data", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/teams`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ id: "team_1", name: "flag-wins" }, { status: 201 });
      }),
    );

    const res = await run(cwd, [
      "team",
      "create",
      "--data",
      JSON.stringify({ name: "from-data" }),
      "--name",
      "flag-wins",
    ]);
    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({ name: "flag-wins" });
  });

  it("rejects a value outside a field's allowed set before any request", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, [
      "role-assignment",
      "create",
      "--role",
      "robot",
      "--data",
      JSON.stringify({ user: { user_id: "user_1" } }),
    ]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { code: string; message: string };
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toContain("robot");
  });

  it("names the required flags that are missing", async ({ dir: cwd }) => {
    await makeProject(cwd);
    // The locator (`user`/`team`) is a nested object, so it rides in --data;
    // `role` is the only required scalar flag the framework knows about.
    const res = await run(cwd, [
      "role-assignment",
      "create",
      "--data",
      JSON.stringify({ user: { user_id: "user_1" } }),
    ]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as {
      code: string;
      message: string;
      hint: string;
      details: { missing: string[] };
    };
    expect(json.code).toBe("E_VALIDATION");
    expect(json.message).toBe("role-assignment create is missing required field: --role");
    expect(json.hint).toContain("--role");
    expect(json.details.missing).toEqual(["role"]);
  });

  it("accepts a required field supplied through --data instead of its flag", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/role_assignments`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ id: "asgn_1" }, { status: 201 });
      }),
    );

    const res = await run(cwd, [
      "role-assignment",
      "create",
      "--data",
      JSON.stringify({ user: { user_id: "user_1" }, role: "viewer" }),
    ]);
    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({ user: { user_id: "user_1" }, role: "viewer" });
  });

  it("reports a single missing field in the singular", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["user", "create", "--attributes", "email=a@b.c"]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { message: string; hint: string };
    expect(json.message).toBe("user create is missing required field: --schema");
    expect(json.hint).toContain("include it in --data");
  });

  it("points a write missing a field at its help", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["user", "create", "--attributes", "email=a@b.c"]);
    const json = parseJson(res.stdout) as { next_commands: string[] };
    expect(json.next_commands).toEqual([expectedPublicCliCommand("user create --help")]);
  });

  it("points at both input modes when no body is given at all", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["team", "create"]);
    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { message: string; hint: string };
    expect(json.message).toBe("team create needs a body");
    expect(json.hint).toContain("--data");
  });

  it("points a write without a body at its help", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["team", "create"]);
    const json = parseJson(res.stdout) as { next_commands: string[] };
    expect(json.next_commands).toEqual([expectedPublicCliCommand("team create --help")]);
  });

  it("updates through field flags too", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/teams/team_1`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json({ id: "team_1", name: "renamed" });
      }),
    );

    const res = await run(cwd, ["team", "update", "team_1", "--name", "renamed"]);
    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({ name: "renamed" });
  });
});

describe("nested bodies", () => {
  const CONNECTION_FLAGS = [
    "--slug",
    "acme-sso",
    "--protocol",
    "oidc",
    "--display-name",
    "Acme SSO",
    "--oidc-issuer",
    "https://sso.acme.example",
    "--oidc-client-id",
    "abc123",
    "--oidc-client-secret",
    "${{ ACME_SSO_CLIENT_SECRET }}",
    "--oidc-scopes",
    "openid",
    "--oidc-scopes",
    "email",
  ];
  const connection = {
    slug: "acme-sso",
    protocol: "oidc",
    display_name: "Acme SSO",
    oidc: {
      issuer: "https://sso.acme.example",
      client_id: "abc123",
      client_secret: "${{ ACME_SSO_CLIENT_SECRET }}",
      scopes: ["openid", "email"],
    },
  };

  /** Capture the connection `POST /connections` receives. */
  const capturingConnections = (
    server: SetupServer,
  ): { connection?: Record<string, unknown> }[] => {
    const seen: { connection?: Record<string, unknown> }[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/connections`, async ({ request }) => {
        seen.push((await request.json()) as { connection?: Record<string, unknown> });
        return HttpResponse.json({ id: "conn_1", slug: "acme-sso" }, { status: 201 });
      }),
    );
    return seen;
  };

  it("creates an identity provider connection from its nested fields alone", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const seen = capturingConnections(server);

    const res = await run(cwd, ["connection", "create", ...CONNECTION_FLAGS]);

    expect(res.exitCode).toBe(0);
    expect(seen.at(-1)?.connection).toMatchObject(connection);
  });

  it("takes the connection document inline, its client_secret a reference", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const seen = capturingConnections(server);

    const res = await run(cwd, ["connection", "create", "--data", JSON.stringify(connection)]);

    expect(res.exitCode).toBe(0);
    expect(seen.at(-1)?.connection).toMatchObject(connection);
  });

  const { client_secret: _reference, ...teamOidc } = connection.oidc;
  const team = { ...connection, team_id: "team_1", enabled: true, oidc: teamOidc };
  const wholeBody = { connection: team, client_secret: "from-the-provider" };
  // A file, since `--data` refuses a client_secret as a credential on the
  // command line before the command reads the document.
  it.for<[string, object, string[], string]>([
    ["team_id", team, [], "team_id and enabled"],
    ["enabled without team_id", { ...connection, enabled: false, oidc: teamOidc }, [], "enabled"],
    ["the whole request body", wholeBody, [], "team_id, enabled, and client_secret"],
    [
      "the whole request body and the field flags",
      wholeBody,
      CONNECTION_FLAGS,
      "team_id, enabled, and client_secret",
    ],
    [
      "a client secret beside a project connection's fields",
      { ...connection, client_secret: "from-the-provider" },
      [],
      "client_secret",
    ],
  ])(
    "refuses a document with %s before it asks for a missing field",
    async ([_case, document, flags, named], { server, dir: cwd }) => {
      await makeProject(cwd);
      const seen = capturingConnections(server);
      const file = join(cwd, "connection.json");
      await writeFile(file, JSON.stringify(document));

      const res = await run(cwd, ["connection", "create", "--file", file, ...flags]);

      expect(res.exitCode).toBe(2);
      const json = parseJson(res.stdout) as { code: string; message: string };
      expect(json.code).toBe("E_NOT_IMPLEMENTED");
      expect(json.message).toBe(
        `connection create cannot write a team connection or its client secret yet: the document sets ${named}`,
      );
      expect(res.stdout).not.toContain("from-the-provider");
      expect(seen).toEqual([]);
    },
  );

  it("takes a project connection whose id_jag block has its own enabled", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const seen = capturingConnections(server);
    const trusting = {
      ...connection,
      id_jag: { issuer: "https://sso.acme.example", domains: ["acme.example"], enabled: false },
    };

    const res = await run(cwd, ["connection", "create", "--data", JSON.stringify(trusting)]);

    expect(res.exitCode).toBe(0);
    expect(seen.at(-1)?.connection).toMatchObject(trusting);
  });

  it("takes a connection file's $schema pointer", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const seen = capturingConnections(server);

    const res = await run(cwd, [
      "connection",
      "create",
      "--data",
      JSON.stringify({ $schema: "../meta/connection.json", ...connection }),
    ]);

    expect(res.exitCode).toBe(0);
    expect(seen.at(-1)?.connection).toMatchObject(connection);
  });

  it("offers a project connection's flags only", () => {
    const fields = describeBody(CONNECTION_CREATE_BODY, { root: "connection" });
    expect(fields).toHaveLength(23);
    expect(fields.map((field) => field.name)).not.toEqual(
      expect.arrayContaining([expect.stringMatching(/^(team_id|enabled)$/)]),
    );
    expect(fields.find((field) => field.name === "oidc.client_secret")).toMatchObject({
      requiredWith: ["oidc"],
    });
  });

  it("refuses a literal client secret on the command line, pointing at a reference", async ({
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const literal = CONNECTION_FLAGS.map((arg) =>
      arg === "${{ ACME_SSO_CLIENT_SECRET }}" ? "hunter2" : arg,
    );

    const res = await run(cwd, ["connection", "create", ...literal]);

    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { message: string; hint: string };
    expect(json.message).toContain('Refusing to read "client_secret" from --oidc-client-secret');
    expect(json.hint).toContain("${{ NAME }}");
  });

  it("takes an endpoint URL, which is no credential though its name says token", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const seen = capturingConnections(server);

    const res = await run(cwd, [
      "connection",
      "create",
      ...CONNECTION_FLAGS,
      "--set",
      "oidc.token_endpoint=https://sso.acme.example/token",
      "--dry-run",
    ]);

    expect(res.exitCode).toBe(0);
    expect(seen.at(-1)).toBeUndefined();
    expect(res.stdout).toContain("https://sso.acme.example/token");
  });

  it("lists the fields an oidc block is missing once it is given", async ({ dir: cwd }) => {
    await makeProject(cwd);

    const res = await run(cwd, [
      "connection",
      "create",
      "--slug",
      "a",
      "--protocol",
      "oidc",
      "--display-name",
      "A",
      "--oidc-client-id",
      "a",
    ]);

    expect(res.exitCode).toBe(3);
    const json = parseJson(res.stdout) as { message: string; details: { missing: string[] } };
    expect(json.message).toBe(
      "connection create is missing required fields: --oidc-issuer, --oidc-client-secret",
    );
    expect(json.details.missing).toEqual(["oidc.issuer", "oidc.client_secret"]);
  });

  it("refuses a --set path the connection does not have", async ({ dir: cwd }) => {
    await makeProject(cwd);

    const res = await run(cwd, [
      "connection",
      "create",
      ...CONNECTION_FLAGS,
      "--set",
      "oidc.isuer=x",
    ]);

    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toContain(
      "--set oidc.isuer names no field of this body",
    );
  });

  it("changes one attribute of a --file body instead of replacing them all", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const file = join(cwd, "user.json");
    await writeFile(
      file,
      JSON.stringify({
        schema: "sch_default",
        attributes: { email: "ada@example.com", givenName: "Ada" },
      }),
    );
    const bodies: unknown[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"), { status: 201 });
      }),
    );

    const res = await run(cwd, [
      "user",
      "create",
      "--file",
      file,
      "--attributes",
      "givenName=Augusta",
    ]);

    expect(res.exitCode).toBe(0);
    expect(bodies.at(-1)).toEqual({
      schema: "sch_default",
      attributes: { email: "ada@example.com", givenName: "Augusta" },
    });
  });

  it("still refuses a password in an inline --data body", async ({ dir: cwd }) => {
    await makeProject(cwd);

    const res = await run(cwd, [
      "user",
      "create",
      "--data",
      JSON.stringify({
        schema: "sch_default",
        attributes: { email: "a@b.c", password: "hunter2" },
      }),
    ]);

    expect(res.exitCode).toBe(3);
    expect((parseJson(res.stdout) as { message: string }).message).toContain(
      'Refusing to read "password" from --data',
    );
  });

  it.for([
    {
      field: "hashing method",
      flags: ["--password-hash-algorithm", "bcrypt", "--password-hash-params-cost", "12"],
      body: { password_hash: { algorithm: "bcrypt", params: { cost: 12 } } },
    },
    {
      field: "link target",
      flags: ["--link-target", "https://app.acme.com/sign-in"],
      body: { link_target: "https://app.acme.com/sign-in" },
    },
  ])(
    "sets a project's $field through its field flags",
    async ({ flags, body }, { server, dir: cwd }) => {
      const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: join(cwd, ".config") }) ?? "";
      await new SignInStore(signInsPath(configDir)).write(SERVER, aSignIn());
      const bodies: unknown[] = [];
      server.use(
        http.patch(`${SERVER}/api/v1/projects/prj_1`, async ({ request }) => {
          bodies.push(await request.json());
          return HttpResponse.json({ id: "prj_1", name: "p" });
        }),
      );

      // A project is updated as you, as every project command of yours is.
      const res = await runCliForTest(
        [
          "project",
          "update",
          "prj_1",
          ...flags,
          "--cwd",
          cwd,
          "--server",
          SERVER,
          "--json",
          "--non-interactive",
        ],
        { XDG_CONFIG_HOME: join(cwd, ".config") },
      );

      expect(res.exitCode).toBe(0);
      expect(bodies.at(-1)).toEqual(body);
    },
  );

  it("previews a connection with its reference and its fixed values shown", async ({
    dir: cwd,
  }) => {
    await makeProject(cwd);

    const res = await run(cwd, ["connection", "create", ...CONNECTION_FLAGS, "--dry-run"]);

    expect(res.exitCode).toBe(0);
    expect(res.stdout).not.toContain("«redacted»");
    expect(
      (parseJson(res.stdout) as { data: { body: { connection: Record<string, unknown> } } }).data
        .body.connection,
    ).toMatchObject({ oidc: { client_secret: "${{ ACME_SSO_CLIENT_SECRET }}" } });
  });
});

describe("dry runs", () => {
  it("previews a delete without --force, since it sends nothing", async ({ dir: cwd }) => {
    await makeProject(cwd);
    const res = await run(cwd, ["team", "deactivate", "team_1", "--dry-run"]);
    expect(res.exitCode).toBe(0);
    expect((parseJson(res.stdout) as { data: unknown }).data).toEqual({
      dry_run: true,
      title: "Would deactivate team team_1 (dry run)",
      verb: "deactivate",
      topic: "team",
      id: "team_1",
      next_commands: [
        expectedPublicCliCommand(`team deactivate team_1 --server ${SERVER} --cwd ${cwd}`),
      ],
    });
  });

  it("keeps a credential out of the preview when the body came from a file", async ({
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const file = join(cwd, "body.json");
    await writeFile(
      file,
      JSON.stringify({ schema: "sch_default", attributes: { password: "hunter2" } }),
    );

    const res = await run(cwd, ["user", "create", "--file", file, "--dry-run"]);
    expect(res.exitCode).toBe(0);
    expect(res.stdout).not.toContain("hunter2");
    expect(res.stdout).toContain("«redacted»");
  });
});

describe("an empty list writes nothing", () => {
  it("leaves stdout empty when piped, so `wc -l` counts no records", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [] }),
      ),
    );

    const res = await runCliForTest([
      "user",
      "list",
      "--cwd",
      cwd,
      "--server",
      SERVER,
      "--non-interactive",
    ]);

    expect(res.exitCode).toBe(0);
    expect(res.stdout).toBe("");
  });

  it("still reports the empty page in the envelope", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [] }),
      ),
    );

    const res = await run(cwd, ["user", "list"]);
    expect((parseJson(res.stdout) as { data: { count: number } }).data.count).toBe(0);
  });
});

describe("delete outcomes", () => {
  it("names the command after what the endpoint does, not after removal", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.delete(
        `${SERVER}/api/v1/projects/:projectId/teams/team_1`,
        () => new HttpResponse(null, { status: 204 }),
      ),
    );

    const res = await run(cwd, ["team", "deactivate", "team_1", "--force"]);
    expect(res.exitCode).toBe(0);
    // ADR 024: the API deactivates the team and leaves it readable.
    expect((parseJson(res.stdout) as { data: unknown }).data).toEqual({
      title: "Deactivated team team_1",
      id: "team_1",
      deactivated: true,
    });
  });

  it("still reports a user delete as deleted", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.delete(
        `${SERVER}/api/v1/projects/:projectId/users/user_1`,
        () => new HttpResponse(null, { status: 204 }),
      ),
    );

    const res = await run(cwd, ["user", "delete", "user_1", "--force"]);
    expect((parseJson(res.stdout) as { data: unknown }).data).toEqual({
      title: "Deleted user user_1",
      id: "user_1",
      deleted: true,
    });
  });
});

describe("page tokens are opaque", () => {
  it("quotes a token that would otherwise be split by a shell", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [user("user_1")], next_page_token: "tok en;rm -rf /" }),
      ),
    );

    const res = await run(cwd, ["user", "list"]);
    const json = parseJson(res.stdout) as { data: { next_commands: string[] } };
    expect(json.data.next_commands[0]).toContain("--page-token 'tok en;rm -rf /'");
  });
});

describe("other resources", () => {
  it("session revoke terminates the session and says so", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.delete(
        `${SERVER}/api/v1/projects/:projectId/sessions/sess_1`,
        () => new HttpResponse(null, { status: 204 }),
      ),
    );
    const res = await run(cwd, ["session", "revoke", "sess_1", "--force"]);
    expect(res.exitCode).toBe(0);
    expect((parseJson(res.stdout) as { data: unknown }).data).toEqual({
      title: "Revoked session sess_1",
      id: "sess_1",
      revoked: true,
    });
  });

  it("team list scopes the query by project_id", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const urls: string[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/projects/:projectId/teams/query`, ({ request }) => {
        urls.push(request.url);
        return HttpResponse.json({ teams: [] });
      }),
    );
    const res = await run(cwd, ["team", "list"]);
    expect(res.exitCode).toBe(0);
    expect(projectOf(urls.at(-1) ?? "")).toBe("proj_test");
  });

  it("event list sends the shared filter grammar as query parameters", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const urls: string[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/events`, ({ request }) => {
        urls.push(request.url);
        return HttpResponse.json({
          events: [{ id: "evt_1", event_type: "user.created", category: "entity" }],
        });
      }),
    );
    // The caller writes the same grammar as every other list; the registry
    // maps each operation onto the query parameter the endpoint spells it as.
    const res = await run(cwd, [
      "event",
      "list",
      "--filter",
      "category=entity",
      "--filter",
      "category=auth",
      "--filter",
      "created_at=greater_than_or_equal:2026-01-01T00:00:00Z",
      "--filter",
      "operation_id=createUser",
      "--filter",
      "status_class=4xx",
      "--filter",
      "status_class=5xx",
      "--filter",
      "correlation_id=corr_6c1f0d2be4a94c0f9a3d5b7e8f102a4c",
      "--limit",
      "5",
    ]);
    expect(res.exitCode).toBe(0);
    const params = new URL(urls.at(-1) ?? "").searchParams;
    expect(projectOf(urls.at(-1))).toBe("proj_test");
    expect(params.has("project_id")).toBe(false);
    expect(params.getAll("category")).toEqual(["entity", "auth"]);
    // The chain one sign-in, invitation or claim took, by its events' ID.
    expect(params.get("correlation_id")).toBe("corr_6c1f0d2be4a94c0f9a3d5b7e8f102a4c");
    expect(params.getAll("operation_id")).toEqual(["createUser"]);
    expect(params.getAll("status_class")).toEqual(["4xx", "5xx"]);
    expect(params.get("created_after")).toBe("2026-01-01T00:00:00Z");
    expect(params.get("limit")).toBe("5");
    const json = parseJson(res.stdout) as { data: { items: Array<{ id: string }> } };
    expect(json.data.items[0]?.id).toBe("evt_1");
  });

  it("event list maps --sort direction onto the order query parameter", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const urls: string[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/events`, ({ request }) => {
        urls.push(request.url);
        return HttpResponse.json({ events: [] });
      }),
    );
    // The events registry declares `sortParam: "order"`, so the shared
    // `--sort <field>:<direction>` grammar reaches `GET /events` as the flat
    // `order` parameter the endpoint spells its direction as — a newest-first
    // audit view is `--sort occurred_at:desc`.
    const res = await run(cwd, ["event", "list", "--sort", "occurred_at:desc"]);
    expect(res.exitCode).toBe(0);
    expect(new URL(urls.at(-1) ?? "").searchParams.get("order")).toBe("desc");
  });
});

describe("configuration resources are read-only", () => {
  it("exposes only list and get for every configuration topic", () => {
    for (const topic of ["schema", "release", "flow-definition", "branding"]) {
      const resource = RESOURCES[topic as keyof typeof RESOURCES];
      expect(resource, topic).toBeDefined();
      expect(Object.keys(resource!), topic).toEqual(
        expect.not.arrayContaining(["create", "update", "delete"]),
      );
      expect(COMMANDS[`${topic}:list` as keyof typeof COMMANDS], topic).toBeDefined();
      expect(COMMANDS[`${topic}:get` as keyof typeof COMMANDS], topic).toBeDefined();
    }
  });

  it("lists schemas through the shared filter grammar", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({
          schemas: [
            {
              id: "sch_1",
              schema: { objectType: "human-user", kind: "user-schema" },
              metadata: { created_at: "2026-01-01T00:00:00Z" },
            },
          ],
        });
      }),
    );

    const res = await run(cwd, [
      "schema",
      "list",
      "--filter",
      "object_type=human-user",
      "--limit",
      "5",
    ]);

    expect(res.exitCode).toBe(0);
    expect(urls.at(-1)?.searchParams.get("object_type")).toBe("human-user");
    expect(projectOf(urls.at(-1))).toBe("proj_test");
    expect(urls.at(-1)?.searchParams.get("limit")).toBe("5");
    const json = parseJson(res.stdout) as { data: { items: Array<{ id: string }> } };
    expect(json.data.items.map((s) => s.id)).toEqual(["sch_1"]);
  });

  it("reads a page of branding revisions and the cursor to the next", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/branding`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({
          branding: [{ id: "brand_1", created_at: "2026-01-01T00:00:00Z" }],
          next_page_token: "t2",
        });
      }),
    );

    const res = await run(cwd, ["branding", "list", "--limit", "5"]);

    expect(res.exitCode).toBe(0);
    expect(projectOf(urls.at(-1))).toBe("proj_test");
    expect(urls.at(-1)?.searchParams.get("limit")).toBe("5");
    const json = parseJson(res.stdout) as {
      data: { items: Array<{ id: string }>; next_page_token: string | null };
    };
    expect(json.data.items.map((b) => b.id)).toEqual(["brand_1"]);
    expect(json.data.next_page_token).toBe("t2");
  });
});

describe("schema list shows the current schemas, not the history", () => {
  // Editing a schema mints a new revision, so the unfiltered list is a history
  // of the same object types repeated. `schema list` asks the endpoint for
  // the latest of each instead, which is what the console shows.
  it("sends revisions=latest when the caller does not say", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({
          schemas: [
            {
              id: "sch_04",
              schema: { objectType: "human-user", kind: "user-schema" },
              metadata: { created_at: "2026-07-02T00:00:00Z" },
            },
            {
              id: "sch_05",
              schema: { objectType: "machine-user", kind: "user-schema" },
              metadata: { created_at: "2026-07-03T00:00:00Z" },
            },
          ],
        });
      }),
    );

    const res = await run(cwd, ["schema", "list"]);

    expect(res.exitCode).toBe(0);
    expect(urls.at(-1)?.searchParams.get("revisions")).toBe("latest");
    const json = parseJson(res.stdout) as { data: { items: Array<{ id: string }> } };
    expect(json.data.items.map((s) => s.id)).toEqual(["sch_04", "sch_05"]);
  });

  it("still gives the full history when asked for it", async ({ server, dir: cwd }) => {
    // The behaviour #947 protected is one filter away, not gone.
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({ schemas: [] });
      }),
    );

    const res = await run(cwd, ["schema", "list", "--filter", "revisions=all"]);

    expect(res.exitCode).toBe(0);
    expect(urls.at(-1)?.searchParams.get("revisions")).toBe("all");
  });

  it("lets a named field beat its own default", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const seen: Array<string | null> = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas`, ({ request }) => {
        seen.push(new URL(request.url).searchParams.get("revisions"));
        return HttpResponse.json({ schemas: [] });
      }),
    );

    await run(cwd, ["schema", "list", "--filter", "revisions=latest"]);
    await run(cwd, ["schema", "list", "--filter", "object_type=human-user"]);

    // Naming it wins; naming a different field leaves the default in place.
    expect(seen).toEqual(["latest", "latest"]);
  });
});

describe("a schema or flow is addressable by name as well as by id", () => {
  it("fetches a revision directly when given one", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const paths: string[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas/sch_04`, ({ request }) => {
        paths.push(new URL(request.url).pathname);
        return HttpResponse.json({ id: "sch_04", schema: { objectType: "human-user" } });
      }),
    );

    const res = await run(cwd, ["schema", "get", "sch_04"]);

    expect(res.exitCode).toBe(0);
    expect(paths.at(-1)).toBe(`/api/v1/projects/proj_test/schemas/sch_04`);
  });

  // A customer's `$id` is any string the API accepts, so the client has to
  // send it whole. Unencoded, the `//` collapses on a redirect and the fetch
  // 404s — the bug behind #1272.
  it("encodes a revision id that is a URL", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const id = "https://zitadel.com/schemas/v1/default-human-user.json";
    const paths: string[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas/:id`, ({ request }) => {
        paths.push(new URL(request.url).pathname);
        return HttpResponse.json({ id, schema: { objectType: "human-user" } });
      }),
    );

    const res = await run(cwd, ["schema", "get", id]);

    expect(res.exitCode).toBe(0);
    expect(paths.at(-1)).toBe(`/api/v1/projects/proj_test/schemas/${encodeURIComponent(id)}`);
    const json = parseJson(res.stdout) as { data: { id: string } };
    expect(json.data.id).toBe(id);
  });

  // `urn:example:human` is a revision id with none of the shapes the CLI used
  // to test for. The server decides what an id is, not a prefix check.
  it("fetches a revision whose id looks like neither a prefix nor a URL", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const paths: string[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas/:id`, ({ request }) => {
        paths.push(new URL(request.url).pathname);
        return HttpResponse.json({ id: "urn:example:human", schema: { objectType: "human-user" } });
      }),
    );

    const res = await run(cwd, ["schema", "get", "urn:example:human"]);

    expect(res.exitCode).toBe(0);
    expect(paths.at(-1)).toBe(
      `/api/v1/projects/proj_test/schemas/${encodeURIComponent("urn:example:human")}`,
    );
  });

  it("resolves an object type to its current revision once the fetch 404s", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(
        `${SERVER}/api/v1/projects/:projectId/schemas/:id`,
        () => new HttpResponse(null, { status: 404 }),
      ),
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({
          schemas: [{ id: "sch_04", schema: { objectType: "human-user", kind: "user-schema" } }],
        });
      }),
    );

    const res = await run(cwd, ["schema", "get", "human-user"]);

    expect(res.exitCode).toBe(0);
    expect(urls.at(-1)?.searchParams.get("object_type")).toBe("human-user");
    expect(urls.at(-1)?.searchParams.get("revisions")).toBe("latest");
    const json = parseJson(res.stdout) as { data: { id: string } };
    expect(json.data.id).toBe("sch_04");
  });

  it("says so when the ref is neither a revision nor an object type", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.get(
        `${SERVER}/api/v1/projects/:projectId/schemas/:id`,
        () => new HttpResponse(null, { status: 404 }),
      ),
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas`, () =>
        HttpResponse.json({ schemas: [] }),
      ),
    );

    const res = await run(cwd, ["schema", "get", "nonexistent"]);

    expect(res.exitCode).not.toBe(0);
    const json = parseJson(res.stdout) as { code: string; message: string };
    expect(json.code).toBe("E_NOT_FOUND");
    expect(json.message).toContain("nonexistent");
  });

  // A 500 is the server failing, not the server saying "that was a name".
  // Falling through to the list would turn it into a misleading E_NOT_FOUND.
  it("does not fall back to the object-type lookup on a non-404", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const hits: true[] = [];
    server.use(
      http.get(
        `${SERVER}/api/v1/projects/:projectId/schemas/:id`,
        () => new HttpResponse(null, { status: 500 }),
      ),
      http.get(`${SERVER}/api/v1/projects/:projectId/schemas`, () => {
        hits.push(true);
        return HttpResponse.json({ schemas: [] });
      }),
    );

    const res = await run(cwd, ["schema", "get", "human-user"]);

    expect(res.exitCode).not.toBe(0);
    expect(hits.length > 0).toBe(false);
    const json = parseJson(res.stdout) as { code: string };
    expect(json.code).not.toBe("E_NOT_FOUND");
  });

  it("resolves a flow name to its newest revision", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/flow_definitions`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({
          flow_definitions: [{ id: "flowdef_9", flow_definition: { name: "default-login" } }],
        });
      }),
    );

    const res = await run(cwd, ["flow-definition", "get", "default-login"]);

    expect(res.exitCode).toBe(0);
    expect(urls.at(-1)?.searchParams.get("name")).toBe("default-login");
    const json = parseJson(res.stdout) as { data: { id: string } };
    expect(json.data.id).toBe("flowdef_9");
  });
});

describe("flow definitions list the current flows", () => {
  // #1246 added `revisions` to GET /flow_definitions, so flows now behave like
  // schemas: a bare list is the current flows, not every revision of each.
  it("sends revisions=latest when the caller does not say", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/flow_definitions`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({ flow_definitions: [] });
      }),
    );

    const res = await run(cwd, ["flow-definition", "list"]);

    expect(res.exitCode).toBe(0);
    expect(urls.at(-1)?.searchParams.get("revisions")).toBe("latest");
  });

  it("still gives the full history when asked", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const urls: URL[] = [];
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/flow_definitions`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({ flow_definitions: [] });
      }),
    );

    await run(cwd, ["flow-definition", "list", "--filter", "revisions=all"]);

    expect(urls.at(-1)?.searchParams.get("revisions")).toBe("all");
  });
});

describe("the release resource", () => {
  it("lists whether each release is revoked, and when it was created", () => {
    expect(RESOURCES.release.columns).toEqual(
      expect.arrayContaining(["revoked_at", "metadata.created_at"]),
    );
  });

  it("shows a release's content hash and revocation", () => {
    expect(RESOURCES.release.detail).toEqual(
      expect.arrayContaining(["content_hash", "revoked_at"]),
    );
  });

  it("shows the resources a release pins as a table under its fields", async () => {
    const release: GetRelease200 = {
      id: "rel_1",
      project_id: "proj_1",
      content_hash: "sha256:1",
      metadata: { git_dirty: false, created_at: "2026-01-01T00:00:00.000Z" },
      revoked_at: null,
      pointers: [
        { kind: "schema", handle: "human-user", revision_id: "sch_1" },
        { kind: "flow_definition", handle: "default-login", revision_id: "fd_1" },
      ],
    };

    expect(await RESOURCES.release.get.sections?.(release, tabulate)).toEqual([
      await releasePointers(release, tabulate),
    ]);
    expect(await releasePointers(release, tabulate)).toBe(
      [
        "resources",
        "    kind              handle          revision_id",
        "   ───────────────────────────────────────────────",
        "    schema            human-user      sch_1",
        "    flow_definition   default-login   fd_1",
      ].join("\n"),
    );
  });
});

describe("the query resources' filters", () => {
  it.each([
    ["user", QueryUsersBodyFilterItemOperation],
    ["team", QueryTeamsBodyFilterItemOperation],
    ["session", QuerySessionsBodyFilterItemOperation],
    ["role-assignment", QueryRoleAssignmentsBodyFilterItemOperation],
    ["connection", QueryConnectionsBodyFilterItemOperation],
    ["application", QueryApplicationsBodyFilterItemOperation],
  ] as const)("offer the operations the %s query takes, and no other", (topic, operations) => {
    const offered = new Set<string>(
      (RESOURCES[topic].list?.filters ?? []).flatMap((filter) => filter.operations),
    );
    // Every query's enum holds `starts_with`, but only a field an index answers
    // it for takes it, so a resource without such a field offers it nowhere.
    const expected = Object.values(operations).filter(
      (operation) => operation !== "starts_with" || offered.has(operation),
    );

    expect([...offered].sort()).toEqual(expected.sort());
  });

  it("offer starts_with on the fields an index answers it for, and no other", () => {
    const fields = Object.entries(RESOURCES).flatMap(([topic, resource]) =>
      (resource.list?.filters ?? [])
        .filter((filter) => (filter.operations as readonly string[]).includes("starts_with"))
        .map((filter) => `${topic}.${filter.field}`),
    );

    expect(fields).toEqual(["user.identifier", "platform:user.identifier"]);
  });
});

describe("the registry builders", () => {
  const users = list({
    body: QueryUsersBody,
    item: QueryUsersResponse.shape.users.element,
    call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
    items: (page) => page.users,
    next: (page) => page.next_page_token,
  });
  const user = get({
    call: ({ client, projectId }, id) => client.getUser(projectId, id),
    response: GetUserResponse,
  });

  it("takes paths the list and get answer with", () => {
    const checked = resource({
      singular: "user",
      idField: "id",
      columns: ["id", "metadata.status"],
      heading: "identifier",
      detail: ["id", "metadata.created_at"],
      list: users,
      get: user,
    });

    expect(checked.columns).toEqual(["id", "metadata.status"]);
  });

  it("reads the id a write answered with off its id field", () => {
    const checked = resource({
      singular: "user",
      idField: "id",
      columns: ["id"],
      heading: "identifier",
      detail: ["id"],
      list: users,
      get: user,
    });

    expect(checked.idOf({ id: "user_1", identifier: "a" })).toBe("user_1");
  });

  it("refuses a column a listed item does not have", () => {
    resource({
      singular: "user",
      idField: "id",
      // @ts-expect-error a listed user has no `metadata.statu`
      columns: ["id", "metadata.statu"],
      heading: "identifier",
      detail: ["id"],
      list: users,
      get: user,
    });
  });

  it("refuses a heading the record does not have", () => {
    resource({
      singular: "user",
      idField: "id",
      columns: ["id"],
      // @ts-expect-error a user has no `nam`
      heading: "nam",
      detail: ["id"],
      list: users,
      get: user,
    });
  });

  it("refuses detail the record does not have", () => {
    resource({
      singular: "user",
      idField: "id",
      columns: ["id"],
      heading: "identifier",
      // @ts-expect-error a user has no `metadata.updated`
      detail: ["id", "metadata.updated"],
      list: users,
      get: user,
    });
  });

  it("refuses an id field a listed item does not have", () => {
    resource({
      singular: "user",
      // @ts-expect-error a listed user carries `user_id`, not `id`
      idField: "id",
      columns: ["user_id"],
      heading: "identifier",
      detail: ["id"],
      list: list({
        body: QueryUsersBody,
        call: async () => ({ users: [{ user_id: "user_1" }] }),
        items: (page) => page.users,
        next: () => undefined,
      }),
      get: user,
    });
  });

  it("refuses an id field the record does not have", () => {
    resource({
      singular: "user",
      // @ts-expect-error the record carries `identifier`, not `id`
      idField: "id",
      columns: ["id"],
      heading: "identifier",
      detail: ["identifier"],
      list: users,
      get: get({ call: async () => ({ identifier: "a" }) }),
    });
  });

  it("refuses an id field the created resource does not answer with", () => {
    resource({
      singular: "user",
      idField: "id",
      columns: ["id"],
      heading: "identifier",
      detail: ["id"],
      list: users,
      get: user,
      // @ts-expect-error this create answers with `user_id`, not the `id` field
      create: create(CreateUserBody, async () => ({ user_id: "user_1" })),
    });
  });

  it("refuses an id field the updated resource does not answer with", () => {
    resource({
      singular: "user",
      idField: "id",
      columns: ["id"],
      heading: "identifier",
      detail: ["id"],
      list: users,
      get: user,
      // @ts-expect-error this update answers with `user_id`, not the `id` field
      update: update(UpdateUserBody, async () => ({ user_id: "user_1" })),
    });
  });

  it("refuses items the page does not hold", () => {
    list({
      body: QueryUsersBody,
      call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
      // @ts-expect-error the page holds its users under `users`
      items: (page) => page.user,
      next: (page) => page.next_page_token,
    });
  });

  it("takes an unpaged list without a cursor", () => {
    const branding = list({
      paged: false,
      call: ({ client, projectId }) => client.listBranding(projectId),
      items: (page) => page.branding,
    });

    expect(branding.paged).toBe(false);
  });

  it("refuses a paged list without a cursor", () => {
    // @ts-expect-error a paged list reads its cursor with `next`
    list({
      body: QueryUsersBody,
      call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
      items: (page: QueryUsers200) => page.users,
    });
  });

  it("refuses a filter field the query body does not filter by", () => {
    list({
      body: QueryUsersBody,
      // @ts-expect-error a user query filters by `status`, not `state`
      filters: [{ field: "state", operations: ["equals"] }],
      call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
      items: (page: QueryUsers200) => page.users,
      next: (page: QueryUsers200) => page.next_page_token,
    });
  });

  it("refuses a sort field the query body does not sort by", () => {
    list({
      body: QueryUsersBody,
      // @ts-expect-error a user query sorts by `created_at`, not `created`
      sorts: ["created"],
      call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
      items: (page: QueryUsers200) => page.users,
      next: (page: QueryUsers200) => page.next_page_token,
    });
  });

  it("refuses a filter that is no query parameter of a GET list", () => {
    // @ts-expect-error schemas are listed by `object_type`, not `objectType`
    list({
      filters: [{ field: "objectType", operations: ["equals"] }],
      call: ({ client, projectId }: Platform, params: Omit<ListSchemasParams, "project_id">) =>
        client.listSchemas(projectId, { ...params }),
      items: (page: ListSchemas200) => page.schemas,
      next: (page: ListSchemas200) => page.next_page_token,
    });
  });

  it("refuses a sort parameter a GET list does not take", () => {
    list({
      sorts: ["metadata.created_at"],
      // @ts-expect-error schemas take no `order` parameter
      sortParam: "order",
      call: ({ client, projectId }: Platform, params: Omit<ListSchemasParams, "project_id">) =>
        client.listSchemas(projectId, { ...params }),
      items: (page: ListSchemas200) => page.schemas,
      next: (page: ListSchemas200) => page.next_page_token,
    });
  });

  it("refuses an operation the query body does not take", () => {
    list({
      body: QueryUsersBody,
      // @ts-expect-error a user query takes no `ends_with` operation
      filters: [{ field: "status", operations: ["ends_with"] }],
      call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
      items: (page: QueryUsers200) => page.users,
      next: (page: QueryUsers200) => page.next_page_token,
    });
  });

  it("refuses a value a GET parameter does not take", () => {
    // @ts-expect-error schemas list `all` or `latest` revisions, not `newest`
    list({
      filters: [{ field: "revisions", operations: ["equals"], values: ["all", "newest"] }],
      call: ({ client, projectId }: Platform, params: Omit<ListSchemasParams, "project_id">) =>
        client.listSchemas(projectId, { ...params }),
      items: (page: ListSchemas200) => page.schemas,
      next: (page: ListSchemas200) => page.next_page_token,
    });
  });

  it("refuses a default a GET parameter does not take", () => {
    // @ts-expect-error schemas list `all` or `latest` revisions, not `newest`
    list({
      filters: [{ field: "revisions", operations: ["equals"], default: "newest" }],
      call: ({ client, projectId }: Platform, params: Omit<ListSchemasParams, "project_id">) =>
        client.listSchemas(projectId, { ...params }),
      items: (page: ListSchemas200) => page.schemas,
      next: (page: ListSchemas200) => page.next_page_token,
    });
  });

  it("refuses a range parameter a GET list does not take", () => {
    // @ts-expect-error events take `created_after`, not `created_afer`
    list({
      filters: [
        {
          field: "created_at",
          ...range({ greater_than_or_equal: "created_afer" }),
        },
      ],
      call: ({ client, projectId }: Platform, params: Omit<ListEventsParams, "project_id">) =>
        client.listEvents(projectId, { ...params }),
      items: (page: ListEvents200) => page.events,
      next: (page: ListEvents200) => page.next_page_token,
    });
  });

  it("offers exactly the operations a range names a parameter for", () => {
    expect(
      range({ greater_than: "created_after", less_than: "created_before" }).operations,
    ).toEqual(["greater_than", "less_than"]);
  });

  it("refuses a range operation no query takes", () => {
    // @ts-expect-error no query takes a `between` operation
    range({ between: "created_after" });
  });

  it("refuses a repeat that widens on a query body", () => {
    list({
      body: QueryUsersBody,
      // @ts-expect-error a user query applies every repeat of a field, so none widens
      filters: [{ field: "status", operations: ["equals"], combine: "or" }],
      call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
      items: (page: QueryUsers200) => page.users,
      next: (page: QueryUsers200) => page.next_page_token,
    });
  });

  it("refuses a repeat that widens on a GET parameter taking one value", () => {
    list({
      // @ts-expect-error events take one `actor_id`, so its repeats cannot widen
      filters: [{ field: "actor_id", operations: ["equals"], combine: "or" }],
      call: ({ client, projectId }: Platform, params: Omit<ListEventsParams, "project_id">) =>
        client.listEvents(projectId, { ...params }),
      items: (page: ListEvents200) => page.events,
      next: (page: ListEvents200) => page.next_page_token,
    });
  });

  it("refuses a GET parameter taking a list that does not say its repeats widen", () => {
    // @ts-expect-error events take a list of `event_type`, whose repeats widen
    list({
      filters: [{ field: "event_type", operations: ["equals"] }],
      call: ({ client, projectId }: Platform, params: Omit<ListEventsParams, "project_id">) =>
        client.listEvents(projectId, { ...params }),
      items: (page: ListEvents200) => page.events,
      next: (page: ListEvents200) => page.next_page_token,
    });
  });

  it("refuses a range written without range()", () => {
    // @ts-expect-error only range() pairs a range's operations with their parameters
    list({
      filters: [
        {
          field: "created_at",
          operations: ["greater_than_or_equal", "less_than"],
          params: { greater_than_or_equal: "created_after" },
        },
      ],
      call: ({ client, projectId }: Platform, params: Omit<ListEventsParams, "project_id">) =>
        client.listEvents(projectId, { ...params }),
      items: (page: ListEvents200) => page.events,
      next: (page: ListEvents200) => page.next_page_token,
    });
  });

  it("refuses an operation other than equals on a GET parameter", () => {
    // @ts-expect-error a parameter carries its value as it is, so it filters by equals
    list({
      filters: [{ field: "created_after", operations: ["greater_than"] }],
      call: ({ client, projectId }: Platform, params: Omit<ListEventsParams, "project_id">) =>
        client.listEvents(projectId, { ...params }),
      items: (page: ListEvents200) => page.events,
      next: (page: ListEvents200) => page.next_page_token,
    });
  });

  it("refuses a GET sort the listed item does not have", () => {
    list({
      // @ts-expect-error events are ordered by `occurred_at`
      sorts: ["occured_at"],
      sortParam: "order",
      call: ({ client, projectId }: Platform, params: Omit<ListEventsParams, "project_id">) =>
        client.listEvents(projectId, { ...params }),
      items: (page: ListEvents200) => page.events,
      next: (page: ListEvents200) => page.next_page_token,
    });
  });

  it("sends each operation of the events' created_at range as its own parameter", () => {
    expect(RESOURCES.event.list?.filters?.find((f) => f.field === "created_at")).toMatchObject({
      operations: ["greater_than_or_equal", "less_than"],
      params: { greater_than_or_equal: "created_after", less_than: "created_before" },
    });
  });

  it("refuses filters on a GET list whose call parameter is untyped", () => {
    list({
      // @ts-expect-error an untyped parameter would check no filter, so none is taken
      filters: [{ field: "object_type", operations: ["equals"] }],
      call: ({ client, projectId }: Platform, params: Json) =>
        client.listSchemas(projectId, { ...params }),
      items: (page: ListSchemas200) => page.schemas,
      next: (page: ListSchemas200) => page.next_page_token,
    });
  });

  it("checks a GET list by its parameters even when one is called filter", () => {
    const filtered = list({
      filters: [{ field: "filter", operations: ["equals"] }],
      call: ({ client, projectId }: Platform, _params: { filter?: string }) =>
        client.listSchemas(projectId),
      items: (page) => page.schemas,
      next: (page) => page.next_page_token,
    });

    expect(filtered.filters?.[0]?.field).toBe("filter");
  });

  it("refuses an item schema of another operation", () => {
    list({
      body: QueryUsersBody,
      // @ts-expect-error a team's schema does not parse into a listed user
      item: GetTeamResponse,
      call: ({ client, projectId }, body) => client.queryUsers(projectId, body),
      items: (page) => page.users,
      next: (page) => page.next_page_token,
    });
  });

  it("refuses a response schema of another operation", () => {
    get({
      call: ({ client, projectId }, id) => client.getUser(projectId, id),
      // @ts-expect-error a team's schema does not parse into a user
      response: GetTeamResponse,
    });
  });

  it("refuses an entry resource() did not check", () => {
    const registry = {
      // @ts-expect-error a plain descriptor skips every check above
      user: {
        singular: "user",
        idField: "id",
        columns: ["id"],
        heading: "identifier",
        detail: ["id"],
        list: users,
        get: user,
      },
    } satisfies CheckedRegistry;

    expect(Object.keys(registry)).toEqual(["user"]);
  });
});

describe("the paged resources' lists", () => {
  it.each([
    ["user", pagedFunctions.queryUsers],
    ["team", pagedFunctions.queryTeams],
    ["session", pagedFunctions.querySessions],
    ["event", pagedFunctions.listEvents],
    ["role-assignment", pagedFunctions.queryRoleAssignments],
    ["connection", pagedFunctions.queryConnections],
    ["application", pagedFunctions.queryApplications],
    ["project", pagedFunctions.listMyProjects],
    ["release", pagedFunctions.listReleases],
  ] as const)("read %s's pages with the readers the client generates", (topic, readers) => {
    const list = RESOURCES[topic].list;

    expect([list?.items, list?.next]).toEqual([readers.items, readers.next]);
  });
});

describe("the id of a resource whose id has a format", () => {
  const IDS = {
    user: ["user_01KX5N7C9D2E7F0N9WD3P2E4YM6", "a user"],
    session: ["sess_01KX5N7C9D2E7F0N9WD3P2E4YM6", "a session"],
    release: ["rel_01M6KPFXAE68N6G2X1HN5XD29R", "a release"],
  } as const;
  const TOPICS = Object.keys(IDS) as Array<keyof typeof IDS>;

  /**
   * The positional a resource's verbs take for its id.
   *
   * @param topic - The resource the positional belongs to.
   * @returns The positional as the resource declares it.
   */
  function positional(topic: keyof typeof IDS) {
    const arg = idArg(RESOURCES[topic], topic).id;
    if (arg === undefined) {
      throw new Error(`${topic} declares no id positional`);
    }
    return arg;
  }

  it.each(TOPICS)("takes a %s id, trimmed", async (topic) => {
    const [id] = IDS[topic];

    await expect(parseArg(positional(topic), ` ${id}\n`, "id")).resolves.toBe(id);
  });

  it.each(
    TOPICS.flatMap((topic) => {
      const prefix = IDS[topic][0].split("_")[0];
      const others = TOPICS.filter((other) => {
        return other !== topic;
      }).map((other) => {
        return [topic, `a ${other} id`, IDS[other][0]] as const;
      });
      return [
        ...others,
        [topic, "a blank", "   "] as const,
        [topic, "a prefix alone", `${prefix}_`] as const,
        [topic, "a space inside", `${prefix}_has space`] as const,
      ];
    }),
  )("%s refuses %s, saying what its id is", async (topic, _, value) => {
    await expect(parseArg(positional(topic), value, "id")).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining(`must be ${IDS[topic][1]} ID`),
      hint: "List them to find one.",
    });
  });

  it.each(TOPICS)("%s gives every verb that takes an id the list hint", async (topic) => {
    const positionals = Object.entries(COMMANDS).flatMap(([id, command]) => {
      const arg = command.args?.id;
      return id.startsWith(`${topic}:`) && arg !== undefined ? [arg] : [];
    });

    expect(positionals.length).toBeGreaterThan(0);
    for (const arg of positionals) {
      await expect(parseArg(arg, "nope", "id")).rejects.toMatchObject({
        hint: "List them to find one.",
      });
    }
  });
});

describe("an id no verb that takes one accepts", () => {
  const VERBS = Object.entries(COMMANDS).flatMap(([id, command]) => {
    const arg = command.args?.id;
    return /:(get|update|delete)$/.test(id) && arg !== undefined ? [[id, arg] as const] : [];
  });

  it("is found on get, update and delete commands", () => {
    const verbs = new Set(
      VERBS.map(([id]) => {
        return id.split(":").pop();
      }),
    );

    expect([...verbs].sort()).toEqual(["delete", "get", "update"]);
  });

  it.each([
    ["blank", ""],
    ["a dot", "."],
    ["two dots", ".."],
    ["a control character", "user_1\u001b[2J"],
    ["a line break", "user_1\nx"],
  ])("is refused when it is %s", async (_, value) => {
    for (const [id, arg] of VERBS) {
      await expect(parseArg(arg, value, "id"), id).rejects.toMatchObject({
        code: "E_VALIDATION",
      });
    }
  });
});

describe("an id the CLI refuses", () => {
  it("keeps the details its refusal carries in the failure envelope", async ({ dir: cwd }) => {
    await makeProject(cwd);

    const res = await run(cwd, ["user", "get", "..", "--json"]);

    expect(res).toFailWith("E_VALIDATION");
    expect(parseJson(res.stdout)).toMatchObject({ details: { argument: "id" } });
  });
});

describe("a record read with --fields", () => {
  it("is cut to the fields named under --json", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.get(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    const res = await run(cwd, ["user", "get", "user_1", "--fields", "id", "--json"]);

    expect(parseJson(res.stdout)).toMatchObject({ data: { id: "user_1" } });
    expect(res.stdout).not.toContain('"attributes"');
  });
});

describe("an update that removes fields", () => {
  const removing = ["user", "update", "user_1", "--set", "attributes.nickname:=null"];

  it("is refused without --force when nothing can be asked, and sends nothing", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"));
      }),
    );

    const res = await run(cwd, removing);

    expect(res).toFailWith("E_CONFIRMATION_REQUIRED");
    expect(bodies).toEqual([]);
  });

  it("is sent with --force", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"));
      }),
    );

    const res = await run(cwd, [...removing, "--force"]);

    expect(res.exitCode).toBe(0);
    expect(bodies).toEqual([{ attributes: { nickname: null } }]);
  });

  it("is previewed by --dry-run without asking", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(user("user_1"));
      }),
    );

    const res = await run(cwd, [...removing, "--dry-run", "--json"]);

    expect(res).toSucceed();
    expect(parseJson(res.stdout)).toMatchObject({ data: { dry_run: true } });
    expect(bodies).toEqual([{ attributes: { nickname: null }, dry_run: true }]);
  });

  it("is warned about by --dry-run, which suggests the real run with --force", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    const res = await run(cwd, [...removing, "--dry-run", "--json"]);

    expect(parseJson(res.stdout)).toMatchObject({
      status: "ok",
      warnings: [expect.stringContaining("nickname")],
      data: { next_commands: [expect.stringContaining("--force")] },
    });
    expect(parseJson(res.stdout)).toMatchObject({
      data: { next_commands: [expect.not.stringContaining("--dry-run")] },
    });
  });

  it("is not warned about by --dry-run when the update removes nothing", async ({
    server,
    dir: cwd,
  }) => {
    await makeProject(cwd);
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    const res = await run(cwd, [
      "user",
      "update",
      "user_1",
      "--set",
      "attributes.givenName=Ada",
      "--dry-run",
      "--json",
    ]);

    expect(parseJson(res.stdout)).toMatchObject({
      data: { next_commands: [expect.not.stringContaining("--force")] },
    });
    expect(parseJson(res.stdout)).not.toHaveProperty(
      "warnings",
      expect.arrayContaining([expect.anything()]),
    );
  });

  it("is not asked about when the update removes nothing", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    server.use(
      http.patch(`${SERVER}/api/v1/projects/:projectId/users/user_1`, () =>
        HttpResponse.json(user("user_1")),
      ),
    );

    const res = await run(cwd, ["user", "update", "user_1", "--set", "attributes.givenName=Ada"]);

    expect(res.exitCode).toBe(0);
  });
});

describe("the platform's own accounts act as you", () => {
  /**
   * Runs a command with a config home of the test's own, so no sign-in kept on
   * the machine running the tests is read.
   *
   * @param cwd - The project directory.
   * @param argv - The command line.
   * @param env - The variables the run sees.
   * @returns The run's result.
   */
  async function runAsYou(cwd: string, argv: string[], env: NodeJS.ProcessEnv = {}) {
    return runCliForTest(
      [...argv, "--cwd", cwd, "--server", SERVER, "--json", "--non-interactive"],
      { XDG_CONFIG_HOME: join(cwd, ".config"), ...env },
    );
  }

  /**
   * Keeps a sign-in for the test's server, as `zitadel login` leaves one.
   *
   * @param cwd - The project directory, whose config home the run reads.
   * @param accessToken - The sign-in's access token.
   * @returns Once it is written.
   */
  async function signInAt(cwd: string, accessToken: string): Promise<void> {
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: join(cwd, ".config") }) ?? "";
    await new SignInStore(signInsPath(configDir)).write(
      SERVER,
      aSignIn({ access_token: accessToken }),
    );
  }

  /**
   * Answers the platform's user query, keeping each request's credential.
   *
   * @param server - The test's mock server.
   * @returns The credentials the requests carried, in order.
   */
  function platformUsers(server: SetupServer): (string | null)[] {
    const credentials: (string | null)[] = [];
    server.use(
      http.post(`${SERVER}/api/v1/platform/users/query`, ({ request }) => {
        credentials.push(request.headers.get("authorization"));
        return HttpResponse.json({ users: [user("user_1")], next_page_token: null });
      }),
    );
    return credentials;
  }

  it("sends the sign-in, never the project's secret", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    await signInAt(cwd, "person_signed_in");
    const credentials = platformUsers(server);

    const res = await runAsYou(cwd, ["platform", "user", "list"]);

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer person_signed_in"]);
  });

  it("needs no project to run in", async ({ server, dir: cwd }) => {
    await signInAt(cwd, "person_signed_in");
    const credentials = platformUsers(server);

    const res = await runAsYou(cwd, ["platform", "user", "list"]);

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer person_signed_in"]);
  });

  it("refuses a run without a sign-in, naming how to sign in", async ({ server, dir: cwd }) => {
    await makeProject(cwd);
    const credentials = platformUsers(server);

    const res = await runAsYou(cwd, ["platform", "user", "list"]);

    expect(res.exitCode).toBe(3);
    expect(credentials).toEqual([]);
    expect(parseJson(res.stdout)).toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message: "You are not signed in to https://preview.zitadel.com",
      hint: expect.stringMatching(/login/),
    });
  });

  it.for(["--env", "--env-file"])(
    "refuses %s, which names a project's environment",
    async (flag, { dir: cwd }) => {
      const res = await runAsYou(cwd, ["platform", "user", "list", flag, "prod"]);

      expect(res.exitCode).toBe(3);
      expect((parseJson(res.stdout) as { message: string }).message).toContain("Nonexistent flag");
    },
  );

  it.for(["platform:user", "platform:team", "platform:session"])(
    "gives %s --server but not --env or --env-file",
    (topic) => {
      const { baseFlags } = COMMANDS[`${topic}:list`] as unknown as {
        baseFlags: Record<string, unknown>;
      };

      expect(Object.keys(baseFlags)).toContain("server");
      expect(Object.keys(baseFlags)).not.toContain("env");
      expect(Object.keys(baseFlags)).not.toContain("env-file");
    },
  );

  it("leaves a project's resources their --env and --env-file", () => {
    const { baseFlags } = COMMANDS["user:list"] as unknown as {
      baseFlags: Record<string, unknown>;
    };

    expect(Object.keys(baseFlags)).toEqual(expect.arrayContaining(["env", "env-file", "server"]));
  });

  it("deletes on the platform's path as you", async ({ server, dir: cwd }) => {
    await signInAt(cwd, "person_signed_in");
    const credentials: (string | null)[] = [];
    server.use(
      http.delete(`${SERVER}/api/v1/platform/users/user_1`, ({ request }) => {
        credentials.push(request.headers.get("authorization"));
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const res = await runAsYou(cwd, ["platform", "user", "delete", "user_1", "--force"]);

    expect(res.exitCode).toBe(0);
    expect(credentials).toEqual(["Bearer person_signed_in"]);
  });
});

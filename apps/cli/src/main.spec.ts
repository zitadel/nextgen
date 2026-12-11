import { writeFile } from "node:fs/promises";
import path from "node:path";

import { ApiError } from "@zitadel/api/runtime/fetch";

import {
  FakeProject,
  policy,
  readJson,
  schema,
  temporaryDirectory,
  writeJson,
} from "../tests/support.ts";
import type { Target } from "./lib/environments.ts";
import { type Io, main } from "./main.ts";

type Run = {
  code: number;
  out: string[];
  err: string[];
  json: () => Record<string, unknown>;
  targets: Target[];
};

async function run(
  argv: string[],
  options: {
    cwd: string;
    project?: FakeProject;
    env?: Io["env"];
    interactive?: boolean;
    answer?: boolean;
  },
): Promise<Run> {
  const out: string[] = [];
  const err: string[] = [];
  const targets: Target[] = [];
  const code = await main(argv, {
    cwd: options.cwd,
    env: options.env ?? { ZITADEL_PROJECT_SECRET: "secret" },
    out: (line) => out.push(line),
    err: (line) => err.push(line),
    interactive: options.interactive ?? false,
    ask: async () => options.answer ?? false,
    connect: (target) => {
      targets.push(target);
      return options.project ?? new FakeProject();
    },
  });
  return {
    code,
    out,
    err,
    targets,
    json: () => JSON.parse(out.join("\n")) as Record<string, unknown>,
  };
}

async function repository(): Promise<string> {
  const root = await temporaryDirectory();
  await writeJson(root, "zitadel.json", {
    environments: {
      staging: { project_id: "proj_s", url: "https://s.example" },
      production: { project_id: "proj_p", url: "https://p.example" },
    },
  });
  return root;
}

const shop = () =>
  new FakeProject([
    { kind: "schema", document: schema("human-user") },
    { kind: "policy", document: policy("password", { min_length: 12 }) },
  ]);

describe("zitadel", () => {
  it("prints the help and fails when no command is given", async () => {
    const result = await run([], { cwd: await temporaryDirectory() });

    expect(result.code).toBe(1);
    expect(result.out.join("\n")).toContain("pull");
  });

  it("keeps to one JSON object with --json, for the help and for a missing command", async () => {
    const cwd = await temporaryDirectory();

    const help = await run(["--help", "--json"], { cwd });
    const none = await run(["--json"], { cwd });
    const flag = await run(["diff", "--only", "schemas", "--json"], { cwd });

    expect(help.out).toHaveLength(1);
    expect(help.json()).toMatchObject({ ok: true, command: "help" });
    expect(none.code).toBe(1);
    expect(none.json()).toMatchObject({ ok: false, error: { code: "usage" } });
    expect(flag.json()).toMatchObject({
      ok: false,
      error: { code: "usage", message: "Unknown option '--only'" },
    });
  });

  it("refuses a command it does not have", async () => {
    const result = await run(["deploy", "--json"], { cwd: await repository() });

    expect(result.code).toBe(1);
    expect(result.json()).toMatchObject({ ok: false, command: "deploy", error: { code: "usage" } });
  });

  it("talks to the environment --env names, with that environment's own secret", async () => {
    const root = await repository();

    const result = await run(["pull", "--env", "production"], {
      cwd: root,
      project: shop(),
      env: { ZITADEL_PROJECT_SECRET: "shared", ZITADEL_PROJECT_SECRET_PRODUCTION: "own" },
    });

    expect(result.code).toBe(0);
    expect(result.targets).toEqual([
      { environment: "production", projectId: "proj_p", url: "https://p.example", token: "own" },
    ]);
  });

  it("reads the project secret from .env.local beside the map file", async () => {
    const root = await repository();
    await writeFile(path.join(root, ".env.local"), "ZITADEL_PROJECT_SECRET=from-file\n");

    const result = await run(["pull", "--env", "staging"], { cwd: root, project: shop(), env: {} });

    expect(result.targets[0]?.token).toBe("from-file");
  });

  it("asks for --env when the map names several environments", async () => {
    const result = await run(["diff", "--json"], { cwd: await repository() });

    expect(result.code).toBe(1);
    expect(result.json()).toMatchObject({ ok: false, error: { code: "environment_required" } });
  });

  it("pulls into the config directory and says what it wrote, as one JSON object with --json", async () => {
    const root = await repository();

    const result = await run(["pull", "--env", "staging", "--json"], {
      cwd: root,
      project: shop(),
    });

    expect(result.out).toHaveLength(1);
    expect(result.json()).toMatchObject({
      ok: true,
      command: "pull",
      environment: "staging",
      project_id: "proj_s",
      written: ["policies/password.json", "schemas/human-user.json"],
    });
    expect(await readJson(root, "zitadel/policies/password.json")).toEqual(
      policy("password", { min_length: 12 }),
    );
  });

  it("shows a difference, and exits 2 for it only with --exit-code", async () => {
    const root = await repository();
    const project = shop();
    await run(["pull", "--env", "staging"], { cwd: root, project });
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 20 }));

    const plain = await run(["diff", "--env", "staging"], { cwd: root, project });
    const strict = await run(["diff", "--env", "staging", "--exit-code"], { cwd: root, project });

    expect(plain.code).toBe(0);
    expect(plain.out.join("\n")).toContain("~ policies/password.json");
    expect(plain.out.join("\n")).toContain("config.min_length");
    expect(strict.code).toBe(2);
  });

  it("applies without asking when nobody is at the terminal", async () => {
    const root = await repository();
    const project = shop();
    await run(["pull", "--env", "staging"], { cwd: root, project });
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 20 }));

    const result = await run(["apply", "--env", "staging", "-m", "longer passwords"], {
      cwd: root,
      project,
    });

    expect(result.code).toBe(0);
    expect(project.applied[0]?.message).toBe("longer passwords");
    expect(result.out[0]).toContain("Applied to staging (proj_s)");
  });

  it("asks a person at the terminal, shows the change, and writes nothing on no", async () => {
    const root = await repository();
    const project = shop();
    await run(["pull", "--env", "staging"], { cwd: root, project });
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 20 }));

    const result = await run(["apply", "--env", "staging"], {
      cwd: root,
      project,
      interactive: true,
      answer: false,
    });

    expect(result.code).toBe(1);
    expect(result.err.join("\n")).toContain("~ policies/password.json");
    expect(project.applied).toEqual([]);
  });

  it("does not ask with --yes", async () => {
    const root = await repository();
    const project = shop();
    await run(["pull", "--env", "staging"], { cwd: root, project });
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 20 }));

    const result = await run(["apply", "--env", "staging", "--yes"], {
      cwd: root,
      project,
      interactive: true,
      answer: false,
    });

    expect(result.code).toBe(0);
    expect(project.applied).toHaveLength(1);
  });

  it("reports a dry run and leaves the project alone", async () => {
    const root = await repository();
    const project = shop();
    await run(["pull", "--env", "staging"], { cwd: root, project });
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 20 }));

    const result = await run(["apply", "--env", "staging", "--dry-run", "--json"], {
      cwd: root,
      project,
    });

    expect(result.code).toBe(0);
    expect(result.json()).toMatchObject({ ok: true, applied: false, dry_run: true });
    expect(project.applied).toEqual([]);
  });

  it("lists the resources the server refused", async () => {
    const root = await repository();
    const project = shop();
    await run(["pull", "--env", "staging"], { cwd: root, project });
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 0 }));
    project.applyLoginConfig = async () => {
      throw new ApiError(
        400,
        "https://s.example/api/v1/login_config",
        {
          code: "rel.invalid",
          message: "the login config is invalid",
          details: {
            resources: [
              {
                kind: "policy",
                index: 0,
                handle: "password",
                code: "pol.invalid",
                message: "min_length must be at least 1",
              },
              {
                kind: "application",
                index: 0,
                handle: "shop",
                code: "app.invalid",
                message: "application: invalid",
                details: { details: { "/clients/0/client_id": "a client sets its client_id" } },
              },
            ],
          },
        },
        "PUT /login_config returned 400",
      );
    };

    const result = await run(["apply", "--env", "staging", "--json"], { cwd: root, project });

    expect(result.code).toBe(1);
    expect(result.json()).toMatchObject({
      ok: false,
      error: {
        code: "rel.invalid",
        details: [
          "policy password: min_length must be at least 1",
          "application shop /clients/0/client_id: a client sets its client_id",
        ],
      },
    });
  });

  it("names the fields of a request the server could not read", async () => {
    const root = await repository();
    const project = shop();
    await run(["pull", "--env", "staging"], { cwd: root, project });
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 0 }));
    project.applyLoginConfig = async () => {
      throw new ApiError(
        400,
        "https://s.example/api/v1/login_config",
        {
          code: "req.invalid",
          message: "The request is invalid.",
          details: { details: { fields: ["set.policies.[0].config.min_length"] } },
        },
        "PUT /login_config returned 400",
      );
    };

    const result = await run(["apply", "--env", "staging"], { cwd: root, project });

    expect(result.code).toBe(1);
    expect(result.err.join("\n")).toContain("field set.policies.[0].config.min_length");
  });

  describe("doctor", () => {
    const statuses = (result: Run) =>
      (result.json().checks as { id: string; environment: string | null; status: string }[]).map(
        ({ id, environment, status }) => `${environment ?? "-"} ${id} ${status}`,
      );

    it("checks every environment and is healthy when all is in order", async () => {
      const root = await repository();
      const project = shop();
      await run(["pull", "--env", "staging"], { cwd: root, project });

      const result = await run(["doctor", "--json"], { cwd: root, project });

      expect(result.code).toBe(0);
      expect(result.out).toHaveLength(1);
      expect(result.json()).toMatchObject({ ok: true, command: "doctor", healthy: true });
      expect(statuses(result)).toEqual([
        "- map ok",
        "- files ok",
        "staging credential ok",
        "staging server ok",
        "staging project ok",
        "staging connection ok",
        "staging in_sync ok",
        "production credential ok",
        "production server ok",
        "production project ok",
        "production connection ok",
        "production in_sync ok",
      ]);
      expect(result.json().environments).toEqual([
        {
          name: "staging",
          url: "https://s.example",
          local: false,
          project_id: "proj_s",
          project_name: "Shop",
          claim: "claimed",
          development: false,
        },
        expect.objectContaining({ name: "production", project_id: "proj_p" }),
      ]);
      expect(project.applied).toEqual([]);
    });

    it("fails for a variable the files reference that a project lacks, and names it", async () => {
      const root = await repository();
      const project = shop();
      await run(["pull", "--env", "staging"], { cwd: root, project });
      await writeJson(root, "zitadel/idps/google.json", {
        slug: "google",
        oidc: { client_id: "${{ GOOGLE_ID }}", client_secret: "${{ GOOGLE_SECRET }}" },
      });
      project.variables.add("GOOGLE_ID");

      const result = await run(["doctor", "--env", "staging", "--json"], { cwd: root, project });

      expect(result.code).toBe(1);
      expect(result.json()).toMatchObject({ ok: false, healthy: false });
      expect(result.json().checks).toContainEqual(
        expect.objectContaining({ id: "variables", status: "fail", details: ["GOOGLE_SECRET"] }),
      );
      expect(statuses(result)).toContain("staging in_sync warn");
    });

    it("reports a missing secret for one environment and still checks the other", async () => {
      const root = await repository();
      const project = shop();
      await run(["pull", "--env", "staging"], { cwd: root, project });

      const result = await run(["doctor", "--json"], {
        cwd: root,
        project,
        env: { ZITADEL_PROJECT_SECRET_STAGING: "s" },
      });

      expect(result.code).toBe(1);
      expect(statuses(result)).toEqual(
        expect.arrayContaining(["staging connection ok", "production credential fail"]),
      );
    });

    it("reports a server that refuses the secret, with what to do", async () => {
      const root = await repository();
      const project = shop();
      await run(["pull", "--env", "staging"], { cwd: root, project });
      project.getProject = async () => {
        throw new ApiError(
          401,
          "https://s.example/api/v1/projects/proj_s",
          { code: "auth.unauthenticated", message: "The request lacks valid credentials." },
          "GET /projects/proj_s returned 401",
        );
      };

      const result = await run(["doctor", "--env", "staging"], { cwd: root, project });

      expect(result.code).toBe(1);
      const out = result.out.join("\n");
      expect(out).toContain("ok    https://s.example is up.");
      expect(out).toContain("FAIL  proj_s could not be read with its secret");
      expect(out).toContain("Check the project secret");
    });

    it("tells a server that is down from a secret it refuses, and stops there", async () => {
      const root = await repository();
      const project = shop();
      project.up = false;

      const result = await run(["doctor", "--env", "staging", "--json"], { cwd: root, project });

      expect(result.code).toBe(1);
      expect(statuses(result)).toEqual([
        "- map ok",
        "- files warn",
        "staging credential ok",
        "staging server fail",
      ]);
      expect(result.json().environments).toEqual([
        { name: "staging", url: "https://s.example", local: false, project_id: "proj_s" },
      ]);
    });

    it("says where each environment points, and marks a development project", async () => {
      const root = await repository();
      const project = shop();
      project.origins = [
        { pattern: "http://localhost:3000" },
        { pattern: "http://*.localhost:5173" },
      ];
      project.claim = {
        status: "unclaimed",
        window_ends_at: new Date(Date.now() + 10 * 24 * 60 * 60 * 1000).toISOString(),
      };

      const result = await run(["doctor", "--env", "staging"], { cwd: root, project });

      const until = project.claim.window_ends_at?.slice(0, 10);
      expect(result.code).toBe(0);
      expect(result.out.slice(0, 2)).toEqual([
        "Environments",
        `  staging: Shop (proj_s) on https://s.example  [unclaimed until ${until}, development]`,
      ]);
      expect(result.out.join("\n")).toContain(
        `ok    "Shop" (proj_s) is not claimed; it stops on ${until} unless a person claims it. It serves only loopback origins: a development project.`,
      );
    });

    it("warns when an unclaimed project is about to stop, and fails on a stopped one", async () => {
      const root = await repository();
      const soon = shop();
      soon.claim = {
        status: "unclaimed",
        window_ends_at: new Date(Date.now() + 36 * 60 * 60 * 1000).toISOString(),
      };
      const stopped = shop();
      stopped.claim = {
        status: "stopped",
        window_ends_at: "2026-12-01T00:00:00Z",
        deletes_at: "2026-12-08T00:00:00Z",
      };

      const warned = await run(["doctor", "--env", "staging", "--json"], {
        cwd: root,
        project: soon,
      });
      const failed = await run(["doctor", "--env", "staging", "--json"], {
        cwd: root,
        project: stopped,
      });

      expect(warned.code).toBe(0);
      expect(warned.json().checks).toContainEqual(
        expect.objectContaining({
          id: "project",
          status: "warn",
          message: expect.stringContaining("stops in 2 days"),
          hint: expect.stringContaining("claim link"),
        }),
      );
      expect(failed.code).toBe(1);
      expect(statuses(failed).at(-1)).toBe("staging project fail");
      expect(failed.json().checks).toContainEqual(
        expect.objectContaining({
          message:
            '"Shop" (proj_s) is stopped: nobody claimed it by 2026-12-01, and it is deleted on 2026-12-08.',
        }),
      );
    });

    it("lists file problems, and warns without failing when there are no files yet", async () => {
      const root = await repository();
      const empty = await run(["doctor", "--json"], { cwd: root, project: shop() });
      await writeJson(root, "zitadel/policies/password.json", policy("sign_up", {}));
      const broken = await run(["doctor", "--json"], { cwd: root, project: shop() });

      expect(empty.code).toBe(0);
      expect(statuses(empty)).toContain("- files warn");
      expect(broken.code).toBe(1);
      expect(broken.json().checks).toContainEqual(
        expect.objectContaining({
          id: "files",
          status: "fail",
          details: [expect.stringContaining("name the file sign_up.json")],
        }),
      );
    });

    it("works without a map file, from the variables the app reads", async () => {
      const root = await temporaryDirectory();
      const project = shop();
      const env = {
        ZITADEL_PROJECT_ID: "proj_1",
        ZITADEL_URL: "http://localhost:8080",
        ZITADEL_PROJECT_SECRET: "s",
      };
      await run(["pull"], { cwd: root, project, env });

      const result = await run(["doctor"], { cwd: root, project, env });

      expect(result.code).toBe(0);
      expect(result.out.slice(0, 2)).toEqual([
        "Environments",
        "  default: Shop (proj_1) on http://localhost:8080  [this machine, claimed]",
      ]);
      expect(result.out.join("\n")).toContain("warn  There is no zitadel.json");
      expect(result.out.at(-1)).toBe("Nothing failed; 1 warning.");
    });
  });

  it("validates without a project or a secret", async () => {
    const root = await repository();
    await writeJson(root, "zitadel/policies/password.json", policy("password", { min_length: 12 }));

    const result = await run(["validate", "--json"], { cwd: root, env: {} });

    expect(result.code).toBe(0);
    expect(result.json()).toMatchObject({ ok: true, command: "validate", resources: 1 });
    expect(result.targets).toEqual([]);
  });

  it("fails validation with every problem listed", async () => {
    const root = await repository();
    await writeJson(root, "zitadel/policies/password.json", policy("sign_up", {}));

    const result = await run(["validate"], { cwd: root, env: {} });

    expect(result.code).toBe(1);
    expect(result.err.join("\n")).toContain("name the file sign_up.json");
  });
});

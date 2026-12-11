import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";

import { temporaryDirectory, writeJson } from "../../tests/support.ts";
import {
  findWorkspace,
  readVariables,
  resolveTarget,
  secretVariableOf,
  type Workspace,
} from "./environments.ts";

const workspace = (environments: Workspace["environments"]): Workspace => ({
  root: "/repo",
  configDir: "/repo/zitadel",
  environments,
  mapped: Object.keys(environments).length > 0,
});

const two = workspace({
  staging: { project_id: "proj_s", url: "https://s.example" },
  production: { project_id: "proj_p", url: "https://p.example" },
});

describe("findWorkspace", () => {
  it("finds the map file from a directory below it", async () => {
    const root = await temporaryDirectory();
    await writeJson(root, "zitadel.json", {
      environments: { staging: { project_id: "proj_s", url: "https://s.example" } },
    });
    await mkdir(path.join(root, "app", "src"), { recursive: true });

    const found = await findWorkspace(path.join(root, "app", "src"));

    expect(found.root).toBe(root);
    expect(found.configDir).toBe(path.join(root, "zitadel"));
    expect(found.environments).toEqual({
      staging: { project_id: "proj_s", url: "https://s.example" },
    });
  });

  it("uses the working directory when there is no map file", async () => {
    const root = await temporaryDirectory();

    expect(await findWorkspace(root)).toEqual({
      root,
      configDir: path.join(root, "zitadel"),
      environments: {},
      mapped: false,
    });
  });

  it("does not look past the repository's root for a map file", async () => {
    const outside = await temporaryDirectory();
    await writeJson(outside, "zitadel.json", {
      environments: { stray: { project_id: "proj_x", url: "https://x.example" } },
    });
    const repository = path.join(outside, "repo");
    await mkdir(path.join(repository, ".git"), { recursive: true });

    const found = await findWorkspace(repository);

    expect(found.mapped).toBe(false);
    expect(found.root).toBe(repository);
  });

  it("without a map file, takes the app's directory from a directory below it", async () => {
    const app = await temporaryDirectory();
    await writeJson(app, "package.json", { name: "shop" });
    await mkdir(path.join(app, "app", "login"), { recursive: true });

    const found = await findWorkspace(path.join(app, "app", "login"));

    expect(found.root).toBe(app);
    expect(found.configDir).toBe(path.join(app, "zitadel"));
  });

  it("takes the config directory the map file names", async () => {
    const root = await temporaryDirectory();
    await writeJson(root, "zitadel.json", { config: "auth/config" });

    expect((await findWorkspace(root)).configDir).toBe(path.join(root, "auth", "config"));
  });

  it.each([
    ["a config directory outside the repository", { config: "../elsewhere" }],
    ["an environment without a url", { environments: { staging: { project_id: "proj_s" } } }],
    ["environments that are a list", { environments: [] }],
  ])("refuses %s", async (_what, content) => {
    const root = await temporaryDirectory();
    await writeJson(root, "zitadel.json", content);

    await expect(findWorkspace(root)).rejects.toMatchObject({ code: "invalid_map" });
  });
});

describe("readVariables", () => {
  it("adds what .env.local and .env hold, and never replaces what is set", async () => {
    const root = await temporaryDirectory();
    await writeFile(
      path.join(root, ".env.local"),
      "ZITADEL_PROJECT_SECRET=from-local\nONLY_LOCAL=1\n",
    );
    await writeFile(path.join(root, ".env"), "ZITADEL_PROJECT_SECRET=from-env\nONLY_ENV=2\n");

    const variables = await readVariables(root, { ONLY_LOCAL: "host" });

    expect(await readVariables(root, { ZITADEL_PROJECT_SECRET: "" })).toMatchObject({
      ZITADEL_PROJECT_SECRET: "from-local",
    });
    expect(variables).toMatchObject({
      ZITADEL_PROJECT_SECRET: "from-local",
      ONLY_LOCAL: "host",
      ONLY_ENV: "2",
    });
  });
});

describe("resolveTarget", () => {
  it("takes the named environment and its own secret before the shared one", () => {
    const target = resolveTarget(two, "production", {
      ZITADEL_PROJECT_SECRET: "shared",
      ZITADEL_PROJECT_SECRET_PRODUCTION: "own",
    });

    expect(target).toEqual({
      environment: "production",
      projectId: "proj_p",
      url: "https://p.example",
      token: "own",
    });
  });

  it("needs no --env when the map names one environment", () => {
    const one = workspace({ staging: { project_id: "proj_s", url: "https://s.example" } });

    expect(resolveTarget(one, undefined, { ZITADEL_PROJECT_SECRET: "shared" }).environment).toBe(
      "staging",
    );
  });

  it("asks for --env when the map names several", () => {
    expect(() => resolveTarget(two, undefined, { ZITADEL_PROJECT_SECRET: "x" })).toThrow(
      expect.objectContaining({ code: "environment_required" }),
    );
  });

  it("names the environments it knows when asked for another", () => {
    expect(() => resolveTarget(two, "preview", { ZITADEL_PROJECT_SECRET: "x" })).toThrow(
      /staging, production/,
    );
  });

  it("takes the project from the variables the app reads when there is no map", () => {
    const target = resolveTarget(workspace({}), undefined, {
      ZITADEL_PROJECT_ID: "proj_1",
      ZITADEL_URL: "http://localhost:8080",
      ZITADEL_PROJECT_SECRET: "secret",
    });

    expect(target).toEqual({
      environment: undefined,
      projectId: "proj_1",
      url: "http://localhost:8080",
      token: "secret",
    });
  });

  it("refuses to run without a project or without a secret", () => {
    expect(() => resolveTarget(workspace({}), undefined, {})).toThrow(
      expect.objectContaining({ code: "no_project" }),
    );
    expect(() => resolveTarget(two, "staging", {})).toThrow(
      expect.objectContaining({ code: "no_credential" }),
    );
  });

  it("does not take a name every object has for an environment", () => {
    expect(() => resolveTarget(two, "constructor", { ZITADEL_PROJECT_SECRET: "x" })).toThrow(
      expect.objectContaining({ code: "unknown_environment" }),
    );
  });

  it("names an environment's secret variable in upper case", () => {
    expect(secretVariableOf("eu-staging")).toBe("ZITADEL_PROJECT_SECRET_EU_STAGING");
  });
});

// The cells trial on Vercel (deploy/cloud/cells-vercel): the vercel.json it
// renders and what its script accepts. Nothing here reaches Vercel.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtemp, readFile, rm, stat } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, describe, test } from "vitest";

import { render } from "../deploy/cloud/cells-vercel/render.mjs";
import { cellVariables, publicOrigin, urlProblem } from "../deploy/cloud/cells-vercel/trial.mjs";

const trial = fileURLToPath(new URL("../deploy/cloud/cells-vercel/trial.mjs", import.meta.url));
const tempDirs = [];
afterEach(async () => {
  await Promise.all(tempDirs.splice(0).map((dir) => rm(dir, { recursive: true, force: true })));
});

/** The service the rendered rewrites send a request to, as Vercel reads them. */
function destination(config, target, headers = {}) {
  const url = new URL(target, "https://cells.example");
  const holds = ({ type, key, value }) => {
    const actual = type === "query" ? url.searchParams.get(key) : (headers[key] ?? null);
    return actual !== null && (value === undefined || new RegExp(`^${value}$`).test(actual));
  };
  const pattern = (source) => source.replace(/:\w+(\()?/g, (_, group) => group ?? "[^/]+");
  const rewrite = config.rewrites.find(
    ({ source, has = [] }) =>
      new RegExp(`^${pattern(source)}$`).test(url.pathname) && has.every(holds),
  );
  return rewrite?.destination.service;
}

describe("the rendered vercel.json", () => {
  const config = render("claude/cells");

  test("runs each cell in its own region", () => {
    const regions = ["platform", "us1", "jp1"].map((name) => {
      const { command, functions } = config.services[name];
      return [command.join(" "), Object.values(functions)[0].regions];
    });
    assert.deepEqual(regions, [
      ["cell eu1", ["fra1"]],
      ["cell us1", ["cle1"]],
      ["cell jp1", ["hnd1"]],
    ]);
  });

  test("sends a project, a secret and a create to their cell", () => {
    const at = (target, headers) => destination(config, target, headers);
    assert.equal(at("/api/v1/projects/proj_us1_01J/users"), "us1");
    assert.equal(at("/api/v1/projects/proj_jp1_01J/users"), "jp1");
    assert.equal(at("/api/v1/projects/proj_eu1_01J/users"), "platform");
    assert.equal(at("/api/v1/projects?residency=jp1"), "jp1");
    assert.equal(at("/api/v1/projects?residency=eu1"), "platform");
    assert.equal(at("/api/v1/projects/query", { authorization: "Bearer zs_us1_abc" }), "us1");
    assert.equal(at("/api/v1/platform/residencies"), "platform");
  });

  test("keeps the cells' own calls off the public address", () => {
    assert.equal(destination(config, "/_cp/v1/cells/join"), undefined);
    assert.equal(destination(config, "/_cell/v1/projects"), undefined);
    const bindings = Object.values(config.services).flatMap((service) => service.bindings ?? []);
    assert.deepEqual(
      bindings.map(({ service, env }) => [service, env]),
      [
        ["platform", "CELL_US1_NEXTGEN_CELL_PLATFORM_URL"],
        ["platform", "CELL_JP1_NEXTGEN_CELL_PLATFORM_URL"],
      ],
    );
  });

  test("runs every cell's cron jobs on its own server", () => {
    const jobs = config.crons.map(({ path }) => path).filter((path) => path.includes("jobs"));
    assert.deepEqual(
      jobs.map((path) => destination(config, path)),
      ["platform", "us1", "jp1"],
    );
  });

  test("migrates every database before it seeds the platform's", () => {
    const { buildCommand } = config.services.database;
    const steps = buildCommand.match(/cell \w+ (migrate|seed)/g);
    assert.deepEqual(steps, [
      "cell eu1 migrate",
      "cell us1 migrate",
      "cell jp1 migrate",
      "cell eu1 seed",
    ]);
    assert.ok(buildCommand.startsWith("export VERCEL_GIT_COMMIT_REF='claude/cells' && "));
  });

  test("quotes a branch name for the shell", () => {
    const { buildCommand } = render("a'$(id)$&").services.database;
    const [assignment] = buildCommand.split(" && ");
    const shown = spawnSync("sh", ["-c", `${assignment}; printf %s "$VERCEL_GIT_COMMIT_REF"`], {
      encoding: "utf8",
    });
    assert.equal(shown.stdout, "a'$(id)$&");
  });

  test("is not deployed by a push", () => {
    assert.deepEqual(config.git, { deploymentEnabled: false });
  });
});

describe("trial.mjs", () => {
  const url = (port, { host = "db.example", ssl = "sslmode=verify-full" } = {}) =>
    `postgresql://role:pw@${host}:${port}/postgres?${ssl}`;

  test("takes the pooled and the direct URL of one database", () => {
    assert.equal(urlProblem(url(6432), url(5432)), "");
    assert.match(urlProblem(url(5432), url(6432)), /pooled URL must name port 6432/);
    assert.match(urlProblem(url(6432), url(5432, { ssl: "sslmode=require" })), /direct URL needs/);
    assert.match(urlProblem(url(6432), url(5432, { host: "other" })), /different databases/);
    assert.match(urlProblem("pw", url(5432)), /pooled URL is not a URL/);
    assert.match(urlProblem("mysql://h:6432/x", url(5432)), /not a postgres/);
  });

  test("never repeats a URL it refuses, which holds a password", () => {
    assert.doesNotMatch(urlProblem(url(1), url(5432)), /pw/);
  });

  test("mints each cell's key once, readable by its owner only", async () => {
    const dir = await mkdtemp(join(tmpdir(), "cells-vercel-test-"));
    tempDirs.push(dir);
    const eu1 = cellVariables("eu1", dir);
    const us1 = cellVariables("us1", dir);
    assert.deepEqual(cellVariables("eu1", dir), eu1);
    assert.notEqual(eu1.MASTER_KEY_PEM_B64, us1.MASTER_KEY_PEM_B64);
    assert.deepEqual([eu1.NEXTGEN_ROLE, us1.NEXTGEN_ROLE], ["platform", "cell"]);
    assert.equal(us1.BOOTSTRAP_ADMIN_USER_JSON_B64, undefined);
    const { password } = JSON.parse(await readFile(join(dir, "admin.json"), "utf8"));
    const document = Buffer.from(eu1.BOOTSTRAP_ADMIN_USER_JSON_B64, "base64").toString();
    assert.ok(!document.includes(password));
    for (const file of ["admin.json", "eu1.json", "us1.json"]) {
      assert.equal((await stat(join(dir, file))).mode & 0o777, 0o600);
    }
  });

  test("takes the origin the servers take", () => {
    const own = ["cells-trial-team.vercel.app", "cells-trial.vercel.app"];
    assert.equal(publicOrigin(own), "https://cells-trial.vercel.app");
    assert.equal(
      publicOrigin([...own, "cells-of-the-trial.example.com"]),
      "https://cells-of-the-trial.example.com",
    );
    assert.throws(() => publicOrigin([]), /run deploy first/);
  });

  test("refuses the hosted cloud's project and an unknown cell", () => {
    const run = (args, project) =>
      spawnSync(process.execPath, [trial, ...args], {
        encoding: "utf8",
        // No npx on this PATH: a run that got past the check could call nothing.
        env: { PATH: "", TRIAL_PROJECT: project },
      });
    assert.match(run(["deploy"], "cloud").stderr, /names the hosted cloud/);
    assert.match(run(["join", "xx1"], "").stderr, /cells are eu1, us1, jp1/);
    assert.match(run(["join", "eu1"], "").stderr, /usage/);
  });
});

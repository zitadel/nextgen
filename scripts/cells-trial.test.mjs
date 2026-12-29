// The cells try-out's scripts (deploy/cloud/cells-trial) against stand-ins of
// gcloud, tofu and curl: nothing here reaches Google Cloud.
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { delimiter, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, describe, test } from "vitest";

import { runCapture } from "./dev-process.mjs";

const trial = fileURLToPath(new URL("../deploy/cloud/cells-trial/", import.meta.url));
const TOKEN = "ya29.operator-token";
const tempDirs = [];
afterEach(async () => {
  await Promise.all(tempDirs.splice(0).map((dir) => rm(dir, { recursive: true, force: true })));
});

const outputs = JSON.stringify({
  project: { value: "zitadel-cloud-preview" },
  url: { value: "https://cells.example.com" },
  network: { value: "cells-trial" },
  cells: {
    value: {
      eu1: {
        service: "platform",
        region: "europe-west3",
        role: "platform",
        service_account: "eu1@example.com",
        sql_connection: "preview:europe-west3:eu1",
        subnet: "",
      },
      us1: {
        service: "us1",
        region: "us-east4",
        role: "cell",
        service_account: "us1@example.com",
        sql_connection: "preview:us-east4:us1",
        subnet: "us1",
      },
    },
  },
});

/**
 * Runs a script of the try-out with the stand-ins first on its PATH.
 *
 * @param script - The script's file name.
 * @param args - Its arguments.
 * @param options - `env` for the script, and `gcloud`, the body of a function
 *   of the arguments that answers `{ out, code }` for the calls it knows.
 * @returns The result, every call of a stand-in, and the script's home.
 */
async function run(script, args, { env = {}, gcloud = "return {};" } = {}) {
  const dir = await mkdtemp(join(tmpdir(), "cells-trial-test-"));
  tempDirs.push(dir);
  const bin = join(dir, "bin");
  const calls = join(dir, "calls.jsonl");
  await mkdir(bin);
  await writeFile(calls, "");
  const standIn = (name, body) =>
    writeFile(
      join(bin, name),
      `#!${process.execPath}
const { appendFileSync, readFileSync } = require("node:fs");
const args = process.argv.slice(2);
const call = { name: ${JSON.stringify(name)}, args };
const answer = ((args, line) => { ${body} })(args, args.join(" ")) ?? {};
appendFileSync(${JSON.stringify(calls)}, JSON.stringify(call) + "\\n");
process.stdout.write(answer.out ?? "");
process.exit(answer.code ?? 0);
`,
      { mode: 0o755 },
    );
  await standIn("tofu", `return { out: ${JSON.stringify(outputs)} };`);
  await standIn(
    "gcloud",
    `const file = args.find((arg) => arg.startsWith("--data-file="));
if (file) call.stored = readFileSync(file.slice("--data-file=".length), "utf8");
if (line === "auth print-access-token") return { out: ${JSON.stringify(TOKEN)} };
${gcloud}`,
  );
  await standIn(
    "curl",
    `call.header = readFileSync(args.find((arg) => arg.startsWith("@") && arg !== "@-").slice(1), "utf8");
if (!args.includes("-X")) return { code: 22 };
call.body = readFileSync(0, "utf8");
return { out: JSON.stringify({ name: "op-1", status: "PENDING" }) };`,
  );
  const result = await runCapture("bash", [join(trial, script), ...args], {
    env: {
      ...process.env,
      PROJECT: "",
      DRY_RUN: "",
      ...env,
      HOME: dir,
      PATH: [bin, process.env.PATH].join(delimiter),
    },
  }).catch((error) => error); // a failed run's error holds its output
  const made = (await readFile(calls, "utf8"))
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line));
  const lines = made.map((call) => `${call.name} ${call.args.join(" ")}`);
  return { result, made, lines, home: dir };
}

const deletions = (lines) => lines.filter((line) => line.includes("services delete"));

// What `gcloud run services list` answers for the service its filter names,
// with the label the try-out's templates set, or another's.
const listedWith = (label) =>
  `if (line.startsWith("run services list")) return { out: /metadata\\.name=(\\S+)/.exec(line)[1] + "\\t${label}\\n" };`;
const listed = listedWith("cells");

describe("deploy.sh --delete", () => {
  test("names the services on a dry run and calls no gcloud", async () => {
    const { result, lines } = await run("deploy.sh", ["--delete"], {
      env: { DRY_RUN: "1" },
      gcloud: listed,
    });

    assert.equal(result.code, 0, result.stderr);
    assert.match(result.stdout, /would delete the service platform in europe-west3/);
    assert.match(result.stdout, /would delete the service us1 in us-east4/);
    assert.deepEqual(
      lines.filter((line) => line.startsWith("gcloud")),
      [],
    );
  });

  test("deletes every service it finds", async () => {
    const { result, lines } = await run("deploy.sh", ["--delete"], { gcloud: listed });

    assert.equal(result.code, 0, result.stderr);
    assert.equal(deletions(lines).length, 2);
  });

  test("passes over a service that is gone", async () => {
    const { result, lines } = await run("deploy.sh", ["--delete"]);

    assert.equal(result.code, 0, result.stderr);
    assert.deepEqual(deletions(lines), []);
  });

  test("fails when a deletion fails, after trying the others", async () => {
    const { result, lines } = await run("deploy.sh", ["--delete"], {
      gcloud: `${listed}
if (line.includes("services delete platform")) return { code: 1 };`,
    });

    assert.equal(result.code, 1);
    assert.match(result.stderr, /the service platform in europe-west3 was not deleted/);
    assert.equal(deletions(lines).length, 2);
  });

  test("fails when it cannot tell whether a service is there", async () => {
    const { result, lines } = await run("deploy.sh", ["--delete"], {
      gcloud: `if (line.startsWith("run services list")) return { code: 1 };`,
    });

    assert.equal(result.code, 1);
    assert.match(result.stderr, /could not tell whether the service us1 is in us-east4/);
    assert.deepEqual(deletions(lines), []);
  });

  test("leaves another service of the same name, and fails", async () => {
    const { result, lines } = await run("deploy.sh", ["--delete"], {
      gcloud: `if (line.includes("metadata.name=platform")) return { out: "platform\\t\\n" };
${listed}`,
    });

    assert.equal(result.code, 1);
    assert.match(result.stderr, /the service platform in europe-west3 .* is not the try-out's/);
    assert.deepEqual(
      deletions(lines).map((line) => line.split(" ")[4]),
      ["us1"],
    );
  });

  test("touches no project but the one the try-out is in", async () => {
    const { result, lines } = await run("deploy.sh", ["--delete"], {
      env: { PROJECT: "another-project" },
      gcloud: listed,
    });

    assert.equal(result.code, 1);
    assert.match(result.stderr, /PROJECT is another-project, but the try-out is in/);
    assert.deepEqual(
      lines.filter((line) => line.startsWith("gcloud")),
      [],
    );
  });
});

describe("deploy.sh", () => {
  const env = { IMAGE: "registry.example.com/nextgen-cells:test" };
  const replaced = (lines) => lines.filter((line) => line.includes("services replace"));

  test("deploys where there is no service yet, and replaces its own", async () => {
    for (const gcloud of ["return {};", listed]) {
      const { result, lines } = await run("deploy.sh", ["eu1"], { env, gcloud });

      assert.equal(result.code, 0, result.stderr);
      assert.equal(replaced(lines).length, 1);
    }
  });

  test("replaces nothing when a name is another service's", async () => {
    const { result, lines } = await run("deploy.sh", [], {
      env,
      gcloud: `if (line.includes("metadata.name=us1")) return { out: "us1\\tother\\n" };
${listed}`,
    });

    assert.equal(result.code, 1);
    assert.match(result.stderr, /a service us1 that is not the try-out's/);
    assert.deepEqual(replaced(lines), []);
  });
});

describe("set-secrets.sh", () => {
  const instance = `if (line.startsWith("sql instances describe")) return { out: "p:us-east4:cells-us1" };`;
  const storedIn = (made) =>
    made.filter((call) => call.stored !== undefined).map((call) => call.args[3]);

  test("stores the URL once Cloud SQL set the password", async () => {
    const { result, made, lines } = await run("set-secrets.sh", ["us1"], { gcloud: instance });

    assert.equal(result.code, 0, result.stderr);
    assert.deepEqual(storedIn(made), ["cells-us1-db-url", "cells-us1-config"]);
    const wait = lines.findIndex((line) => line.startsWith("gcloud sql operations wait op-1 "));
    const url = lines.findIndex((line) => line.includes("versions add cells-us1-db-url"));
    assert.ok(wait >= 0 && wait < url, lines.join("\n"));
  });

  test("stores nothing when the operation fails", async () => {
    const { result, made } = await run("set-secrets.sh", ["us1"], {
      gcloud: `${instance}
if (line.startsWith("sql operations wait")) return { code: 1 };`,
    });

    assert.notEqual(result.code, 0);
    assert.deepEqual(storedIn(made), []);
  });

  test("keeps a stored master key", async () => {
    const { result, made } = await run("set-secrets.sh", ["us1"], {
      gcloud: `${instance}
if (line.startsWith("secrets versions list")) return { out: "1" };`,
    });

    assert.equal(result.code, 0, result.stderr);
    assert.match(result.stdout, /master key of us1 kept/);
    assert.deepEqual(storedIn(made), ["cells-us1-db-url"]);
  });

  test("makes no master key when it cannot tell whether one is stored", async () => {
    const { result, made } = await run("set-secrets.sh", ["us1"], {
      gcloud: `${instance}
if (line.startsWith("secrets versions list")) return { code: 1 };`,
    });

    assert.notEqual(result.code, 0);
    assert.deepEqual(storedIn(made), ["cells-us1-db-url"]);
  });

  test("keeps the platform's root account, and its password file, on a retry", async () => {
    const first = await run("set-secrets.sh", ["eu1"], { gcloud: instance });
    assert.equal(first.result.code, 0, first.result.stderr);
    assert.ok(storedIn(first.made).includes("cells-eu1-root-user"));
    assert.ok(existsSync(join(first.home, ".zitadel/cloud/cells-trial/admin.json")));

    const again = await run("set-secrets.sh", ["eu1"], {
      gcloud: `${instance}
if (line.startsWith("secrets versions list")) return { out: "1" };`,
    });
    assert.equal(again.result.code, 0, again.result.stderr);
    assert.deepEqual(storedIn(again.made), ["cells-eu1-db-url"]);
    assert.ok(!existsSync(join(again.home, ".zitadel/cloud/cells-trial/admin.json")));
  });

  test.each([
    ["a cell's secrets", ["us1"]],
    ["a join token", ["us1", "--join-token"]],
  ])("changes nothing for %s in a project the try-out is not in", async (_, args) => {
    const { result, made } = await run("set-secrets.sh", args, {
      env: { PROJECT: "another-preview" },
      gcloud: instance,
    });

    assert.equal(result.code, 1);
    assert.match(result.stderr, /PROJECT is another-preview, but the try-out is in/);
    assert.deepEqual(
      made.filter((call) => call.name !== "tofu"),
      [],
    );
  });

  test("works in the try-out's project alone", async () => {
    const { result, made, lines } = await run("set-secrets.sh", ["us1"], { gcloud: instance });

    assert.equal(result.code, 0, result.stderr);
    const calls = lines.filter(
      (line) => line.startsWith("gcloud ") && !line.startsWith("gcloud auth "),
    );
    assert.ok(calls.length > 0);
    assert.deepEqual(
      calls.filter((line) => !line.includes("--project=zitadel-cloud-preview")),
      [],
    );
    for (const request of made.filter((call) => call.name === "curl")) {
      assert.match(request.args.at(-1), /\/v1\/projects\/zitadel-cloud-preview\//);
    }
  });

  test("puts neither the access token nor the password on a command line", async () => {
    const { result, made, lines } = await run("set-secrets.sh", ["us1"], { gcloud: instance });

    assert.equal(result.code, 0, result.stderr);
    const requests = made.filter((call) => call.name === "curl");
    assert.equal(requests.length, 2);
    for (const request of requests) {
      assert.equal(request.header, `Authorization: Bearer ${TOKEN}\n`);
    }
    const { password } = JSON.parse(requests[1].body);
    assert.equal(password.length, 40);
    assert.ok(!lines.some((line) => line.includes(TOKEN) || line.includes(password)));
  });
});

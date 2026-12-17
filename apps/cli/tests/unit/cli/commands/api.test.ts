import { afterEach, describe, expect, vi } from "vitest";

import { Config } from "@oclif/core";

import Api, { readOperation } from "@/cli/commands/api/index";

import { ZitadelError } from "@/lib/errors";
import { atScreenRecording as it } from "@tests/fixtures";
import { makeProject } from "@tests/helpers/local-project";
import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { type Answer, answering } from "@tests/helpers/keyboard";
import { runCliForTest, stripAnsi } from "@tests/helpers/run-cli";
import { asTerminal } from "@tests/fixtures/terminal";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";
import { aSignIn } from "@tests/helpers/sign-in";

// The prompts of `zitadel api` run without an operation. The specs run the
// built CLI, which bundles its own prompts, so a prompt is answered only by
// running the command class from source, where `input` is the one module that
// asks.

afterEach(() => {
  vi.restoreAllMocks();
});

/**
 * Run `zitadel api` from source in a project written to `dir`, with a person giving
 * `answers` at the prompts it draws, and give back the result and what was asked.
 */
async function asking(dir: string, answers: Answer[], ...argv: string[]) {
  const cwd = await makeProject(dir, { linked: true });
  const config = await Config.load({ root: cliPackageRoot });
  const talk = answering(...answers);
  const result = await asTerminal(() =>
    Api.run(["--cwd", cwd, "--no-telemetry", "--server", "http://localhost:8080", ...argv], config),
  );
  return { result, talk };
}

/**
 * Run `zitadel api` from source in a linked project written to `dir`, with its
 * output kept out of the test log.
 */
async function api(dir: string, ...argv: string[]) {
  return apiIn(await makeProject(dir, { linked: true }), ...argv);
}

/** Run `zitadel api` from source in `cwd`. */
async function apiIn(cwd: string, ...argv: string[]) {
  vi.spyOn(console, "log").mockImplementation(() => undefined);
  const config = await Config.load({ root: cliPackageRoot });
  return Api.run(
    ["--cwd", cwd, "--no-telemetry", "--server", "http://localhost:8080", ...argv],
    config,
  );
}

describe("zitadel api help", () => {
  it("is no operation, in any case and whatever follows", async ({ dir }) => {
    const envelope = await api(dir, "Help", "getVariable");

    expect(envelope).toMatchObject({ status: "ok", data: {} });
  });

  it("opens no telemetry and resolves no server", async ({ dir }) => {
    const toMeta = vi.spyOn(Api.prototype as unknown as { toMeta: () => unknown }, "toMeta");

    await api(dir, "help");

    expect(toMeta).not.toHaveBeenCalled();
  });
});

describe("zitadel api without an operation, at a terminal", () => {
  const choosingRevokeSession = [
    "Sessions",
    "DELETE /projects/{project_id}/sessions/{session_id}",
    "sess_1",
  ];

  it("asks for the part of the API, the operation and its path parameters", async ({ dir }) => {
    const { result } = await asking(dir, choosingRevokeSession, "--dry-run");

    expect(result).toMatchObject({
      status: "ok",
      data: {
        operation: "revokeSession",
        url: `http://localhost:8080/api/v1/projects/proj_01TEST/sessions/sess_1`,
      },
    });
  });

  it("words each of its three questions as a question", async ({ dir }) => {
    const { talk } = await asking(dir, choosingRevokeSession, "--dry-run");

    expect(talk.asked()).toEqual([
      "Which part of the API would you like to use?",
      "Which operation would you like to run?",
      "What is the value of session_id?",
    ]);
  });

  it("asks before a destructive call, naming the project and the server", async ({ dir }) => {
    const { talk } = await asking(dir, [...choosingRevokeSession, false]);

    expect(talk.asked().at(-1)).toBe(
      "Call revokeSession in project proj_01TEST on localhost:8080? Revoke a session.",
    );
  });

  it("names the project the call's path names, not the folder's", async ({ dir }) => {
    const { talk } = await asking(dir, [false], "revokeSession", "proj_other", "sess_1");

    expect(talk.asked().at(-1)).toBe(
      "Call revokeSession in project proj_other on localhost:8080? Revoke a session.",
    );
  });

  it("offers only what the CLI can call", async ({ dir }) => {
    const { talk } = await asking(dir, choosingRevokeSession, "--dry-run");

    const operations = JSON.stringify(talk.options()[1]);
    expect(operations).toContain("GET /projects/{project_id}/sessions/{session_id}");
    expect(operations).not.toContain("GET /projects/{project_id}/sessions/me");
  });
});

describe("zitadel api for an operation that needs no credential", () => {
  it("runs where no project was set up", async ({ dir }) => {
    const envelope = await apiIn(await makeProject(dir), "getLive", "--dry-run");

    expect(envelope).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/livez" },
    });
  });
});

/**
 * Signs the person in at the server every run here names, in the test's own
 * config home.
 *
 * @param dir - The test's directory.
 */
async function signedIn(dir: string): Promise<void> {
  vi.stubEnv("XDG_CONFIG_HOME", dir);
  const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: dir });
  if (configDir === undefined) {
    throw new Error("the test's config home does not resolve");
  }
  await new SignInStore(signInsPath(configDir)).write("http://localhost:8080", aSignIn());
}

describe("zitadel api as the person signed in", () => {
  it("calls an operation of another project as you", async ({ dir }) => {
    await signedIn(dir);

    const envelope = await api(
      dir,
      "getConnection",
      "idp_1",
      "--project",
      "proj_other",
      "--dry-run",
    );

    expect(envelope).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/projects/proj_other/connections/idp_1" },
    });
  });

  it("searches the project --project names, not the newest you can act on", async ({ dir }) => {
    await signedIn(dir);

    const envelope = await api(
      dir,
      "search",
      "--field",
      "query=alice",
      "--project",
      "proj_other",
      "--dry-run",
    );

    expect(envelope).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/platform/search?project_id=proj_other" },
    });
  });

  it("reads the person signed in, wherever the folder is linked", async ({ dir }) => {
    await signedIn(dir);

    const envelope = await api(dir, "getMyPlatformUser", "--dry-run");

    expect(envelope).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/platform/users/me" },
    });
  });

  it("refuses a read where nothing names the project, never reading the platform unasked", async ({
    dir,
  }) => {
    await signedIn(dir);
    const cwd = await makeProject(dir);

    expect(await failed(cwd, "getConnection", "idp_1", "--dry-run")).toMatchObject({
      status: "error",
      code: "E_VALIDATION",
      message:
        "Nothing names the project on http://localhost:8080, and acting as you needs a project you name",
    });
    expect(await apiIn(cwd, "getPlatformConnection", "idp_1", "--dry-run")).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/platform/connections/idp_1" },
    });
  });

  it("changes the platform only through the platform's own operation", async ({ dir }) => {
    await signedIn(dir);
    const cwd = await makeProject(dir);

    expect(await failed(cwd, "deleteVariable", "FOO", "--dry-run")).toMatchObject({
      status: "error",
      code: "E_VALIDATION",
      message:
        "Nothing names the project on http://localhost:8080, and acting as you needs a project you name",
    });
    expect(await apiIn(cwd, "deletePlatformVariable", "FOO", "--dry-run")).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/platform/variables/FOO" },
    });
  });

  it("refuses --project on an operation that reads the person, which names no project", async ({
    dir,
  }) => {
    await signedIn(dir);
    const cwd = await makeProject(dir, { linked: true });

    expect(
      await failed(cwd, "getMyPlatformUser", "--project", "proj_other", "--dry-run"),
    ).toMatchObject({
      status: "error",
      message:
        "getMyPlatformUser reads the person who calls it, not a project, so --project has nothing to name",
    });
  });

  it("points a project's own user read at the platform's, which reads you", async ({ dir }) => {
    await signedIn(dir);
    const cwd = await makeProject(dir, { linked: true });

    expect(await failed(cwd, "getMyUser", "--project", "proj_other", "--dry-run")).toMatchObject({
      status: "error",
      code: "E_VALIDATION",
      hint: expect.stringContaining("api getMyPlatformUser instead"),
    });
  });
});

/** Run `zitadel api` in `cwd` as a script does, and read the envelope it answers with. */
async function failed(cwd: string, ...argv: string[]): Promise<unknown> {
  const { stdout } = await runCliForTest([
    "api",
    ...argv,
    "--cwd",
    cwd,
    "--no-telemetry",
    "--server",
    "http://localhost:8080",
    "--json",
  ]);
  return JSON.parse(stdout) as unknown;
}

describe("zitadel api with the folder's project secret", () => {
  it("searches the secret's own project, which needs no one signed in", async ({ dir }) => {
    const envelope = await api(dir, "search", "--field", "query=alice", "--dry-run");

    expect(envelope).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/platform/search?project_id=proj_01TEST" },
    });
  });

  it("reads the platform's admins only as a person signed in", async ({ dir }) => {
    const cwd = await makeProject(dir, { linked: true });

    expect(await failed(cwd, "listPlatformAdmins", "--dry-run")).toMatchObject({
      status: "error",
      message: expect.stringContaining("listPlatformAdmins is called as you"),
    });
  });
});

describe("zitadel api --project on an operation that needs no credential", () => {
  it("fills the project --project names", async ({ dir }) => {
    const envelope = await api(
      dir,
      "getProjectClaimWindow",
      "--project",
      "proj_other",
      "--dry-run",
    );

    expect(envelope).toMatchObject({
      status: "ok",
      data: { url: "http://localhost:8080/api/v1/projects/proj_other/claim/window" },
    });
  });
});

describe("zitadel api, rendered for a terminal", () => {
  it("answers with the response and one footer, drawing no box", async ({ dir }) => {
    const cwd = await makeProject(dir, { linked: true });

    const res = await asTerminal(() =>
      runCliForTest([
        "api",
        "getLive",
        "--dry-run",
        "--cwd",
        cwd,
        "--no-telemetry",
        "--server",
        "http://localhost:8080",
      ]),
    );

    // A call that answers is drawn like every other answer: the response at
    // the margin and one footer line, with no chain and no box around it.
    // Asserting on the box's wording here would pass however it is drawn.
    const shown = stripAnsi(res.stdout);
    expect(shown).not.toContain("╭");
    expect(shown).toContain("curl -X GET 'http://localhost:8080/api/v1/livez'");
    expect(shown).toContain("Would call getLive");
    expect(shown).toContain("project proj_01TEST");
  });
});

describe("zitadel api for an operation the CLI cannot call", () => {
  it("suggests listing what it can call", () => {
    const error = ((): unknown => {
      try {
        readOperation("getMySession", undefined);
      } catch (thrown) {
        return thrown;
      }
      return undefined;
    })();

    expect(error).toBeInstanceOf(ZitadelError);
    expect((error as ZitadelError).nextCommands).toEqual([{ id: "api:ls" }]);
  });
});

describe("zitadel api, answering a call at a terminal", () => {
  it("draws its summary, with the response under it", async ({ dir, serve }) => {
    const url = await serve((_request, response) => {
      response.setHeader("content-type", "application/json");
      response.end(JSON.stringify({ status: "serving" }));
    });
    const cwd = await makeProject(dir, { linked: true });

    const res = await asTerminal(() =>
      runCliForTest(["api", "getLive", "--cwd", cwd, "--no-telemetry", "--server", url]),
    );

    const shown = stripAnsi(res.stdout);
    expect(shown).toContain("Called getLive");
    expect(shown).toContain("serving");
  });

  it("leaves the --field values out of the run it suggests again", async ({ dir }) => {
    const cwd = await makeProject(dir, { linked: true });

    const res = await asTerminal(() =>
      runCliForTest([
        "api",
        "getLive",
        "--file",
        "-",
        "-F",
        "attributes.password=hunter2",
        "--json",
        "--cwd",
        cwd,
        "--no-telemetry",
      ]),
    );

    expect(res.stdout + res.stderr).not.toContain("hunter2");
  });

  it("suggests the run again with a path when --file - has nothing piped in", async ({ dir }) => {
    const cwd = await makeProject(dir, { linked: true });

    const res = await asTerminal(() =>
      runCliForTest(["api", "getLive", "--file", "-", "--json", "--cwd", cwd, "--no-telemetry"]),
    );

    expect(JSON.parse(res.stdout)).toMatchObject({
      next_commands: [expect.stringContaining("api getLive --file '<path>'")],
    });
  });
});

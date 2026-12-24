import { ApplyRefusal, type CheckOptions, ConfigurationError } from "@zitadel/checks";
import { describe, expect, vi } from "vitest";

import Check, { type DrawnChecks } from "@/cli/commands/check";
import { ZitadelError } from "@/lib/errors";
import type { CheckHost, CheckReport, CheckResult, CheckRun } from "@/lib/checks";
import { it } from "@tests/fixtures";
import { aPasswordLoginIn, CHECKED_SCHEMA } from "@tests/helpers/checked-configuration";
import { write } from "@tests/helpers/git-repo";
import { parseFlag } from "@tests/helpers/inputs";
import { makeProject } from "@tests/helpers/local-project";
import { aFakeServerBinary, DYING_WORDS } from "@tests/helpers/local-server";
import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { parseJson, runCommandForTest } from "@tests/helpers/run-cli";
import { rejectionOf } from "@tests/helpers/thrown-value";
import { Config } from "@oclif/core";

/** The CLI's oclif configuration, which a command is built with. */
const CONFIG = await Config.load({ root: cliPackageRoot });

/** The engine a test answers for. */
type Engine = NonNullable<CheckHost["engine"]>;

/** A local server the checks are told to run on, which no test reaches. */
const SERVER = "http://127.0.0.1:8099";

/** A file every configuration here holds, from the folder being checked. */
const FLOW = ".zitadel/flows/default-login.json";

/** What `--baseline` is told when its value is refused. */
const BASELINE_HINT =
  "Name a folder that holds the .zitadel/ folder from before the change, or a commit as git:<ref>, such as git:HEAD.";

/** A check that passed. */
const SIGNED_UP: CheckResult = {
  id: "signup:password",
  group: "new",
  title: "A new person can sign up with a password",
  status: "passed",
  trail: ["identifier", "password", "signed in"],
  notes: ["claims: email"],
  warnings: [],
};

/** A check that passed, and that a person would still trip over. */
const SIGNED_IN_SLOWLY: CheckResult = {
  id: "signin:password",
  group: "new",
  title: "That person can sign in again",
  status: "passed",
  trail: ["identifier", "password", "signed in"],
  notes: [],
  warnings: ["The password step is asked twice."],
};

/** A check that failed, with a fix the checks know. */
const LOCKED_OUT: CheckResult = {
  id: "existing:password",
  group: "existing",
  title: "A person who signed up before the change can still sign in",
  status: "failed",
  trail: ["identifier", "password", "stuck"],
  reason: "stuck at passkey: nothing offers to register one",
  explanation: "The password step requires a passkey, but no enrollment action is available.",
  suggestedFix: "Enable passkey registration in .zitadel/flows/default-login.json.",
  notes: [],
  warnings: [],
};

/** A check that failed for the reason {@link LOCKED_OUT} did, with the same fix. */
const LOCKED_OUT_TOO: CheckResult = {
  ...LOCKED_OUT,
  id: "profile:password",
  group: "profiles",
  title: "A returning user who holds a password can still sign in",
};

/** A check that could not reach a verdict. */
const NOT_REACHED: CheckResult = {
  id: "signin:google",
  group: "new",
  title: "A new person can sign up with google",
  status: "unverified",
  trail: ["identifier"],
  reason: "the stand-in provider was not reached",
  explanation: "The checks could not reach the provider that stands in for google.",
  notes: [],
  warnings: [],
};

/** A check that failed, and that the run was told may fail. */
const GIVEN_UP: CheckResult = {
  id: "connection-off:github",
  group: "removed",
  title: "A person who signed up with github can still sign in",
  status: "accepted",
  trail: [],
  reason: "the connection is gone",
  explanation: "The change removes the github connection, so nobody can sign in through it.",
  notes: ["accepted by name"],
  warnings: [],
};

/** `check` with its rendering reachable, to drive it without a run. */
class ReachableCheck extends Check {
  /**
   * Draws a run's checks for a terminal.
   *
   * @param run - The run.
   * @param verbose - Whether the run was asked to say everything.
   * @returns The drawing, in its parts.
   */
  draw(run: CheckRun, verbose = false): DrawnChecks {
    return this.renderChecks(run, verbose);
  }
}

/**
 * The command, built without a run.
 *
 * @returns The command, its rendering reachable.
 */
function aCommand(): ReachableCheck {
  return new ReachableCheck([], CONFIG);
}

/**
 * `check` with `engine` answering for the checks, so a run needs no server.
 *
 * @param engine - What answers for the engine.
 * @returns The command class.
 */
function aCheckRunBy(engine: Engine): typeof Check {
  return class extends Check {
    protected override engine(): Engine {
      return engine;
    }
  };
}

/**
 * A report of the given checks, counted and judged the way the engine does.
 *
 * @param results - The checks, in the order they ran.
 * @returns The report.
 */
function aReportOf(...results: CheckResult[]): CheckReport {
  const count = (status: CheckResult["status"]): number => {
    return results.filter((check) => {
      return check.status === status;
    }).length;
  };
  const counts = {
    passed: count("passed"),
    failed: count("failed"),
    unverified: count("unverified"),
    accepted: count("accepted"),
  };
  return {
    verdict: counts.failed > 0 ? "failed" : counts.unverified > 0 ? "unverified" : "passed",
    counts,
    results,
    accepted: results
      .filter((check) => {
        return check.status === "accepted";
      })
      .map((check) => {
        return check.id;
      }),
    login: "flow",
    durationMs: 1200,
  };
}

/**
 * A run of the given checks on a server started for it.
 *
 * @param results - The checks, in the order they ran.
 * @returns The run.
 */
function aRunOf(...results: CheckResult[]): CheckRun {
  return { report: aReportOf(...results), server: SERVER, throwaway: true, warnings: [] };
}

/**
 * An engine that reports the given checks and keeps what each run asked it.
 *
 * @param results - The checks it reports.
 * @returns The engine, and what it was asked, oldest first.
 */
function anEngineReporting(...results: CheckResult[]): {
  engine: Engine;
  asked: CheckOptions[];
} {
  const asked: CheckOptions[] = [];
  return {
    asked,
    engine: async (options) => {
      asked.push(options);
      return aReportOf(...results);
    },
  };
}

/**
 * Writes a configuration into a folder that is no project.
 *
 * @param dir - The folder.
 * @returns The folder.
 */
async function aConfigurationIn(dir: string): Promise<string> {
  await write(dir, { [FLOW]: "{}\n" });
  return dir;
}

/**
 * The ids of the checks a `--json` run printed.
 *
 * @param stdout - What the run printed.
 * @returns The ids, in the order the run printed its checks.
 */
function idsIn(stdout: string): string[] {
  const { data } = parseJson(stdout) as { data: { checks: { id: string }[] } };
  return data.checks.map((check) => {
    return check.id;
  });
}

describe("--baseline", () => {
  it.each([
    ["../before", { folder: "../before" }],
    ["/srv/before", { folder: "/srv/before" }],
    ["gitops/before", { folder: "gitops/before" }],
    ["git", { folder: "git" }],
    ["git:HEAD", { commit: "HEAD" }],
    ["git:main~2", { commit: "main~2" }],
    ["git:release/1.2", { commit: "release/1.2" }],
    [" git:HEAD ", { commit: "HEAD" }],
  ])("reads %j", async (input, baseline) => {
    const read = await parseFlag(Check.flags.baseline, input, "baseline");

    expect(read).toEqual(baseline);
  });

  it.for([
    { input: "", problem: "it was given an empty value" },
    { input: "  ", problem: "it was given an empty value" },
    { input: "git:", problem: "git: names no commit" },
    { input: " git: ", problem: "git: names no commit" },
  ])("refuses $input, saying what a baseline is", async ({ input, problem }) => {
    const error = await rejectionOf(() => {
      return parseFlag(Check.flags.baseline, input, "baseline");
    });

    expect(error).toBeInstanceOf(ZitadelError);
    expect(error).toMatchObject({
      code: "E_VALIDATION",
      message: `--baseline: ${problem}`,
      hint: BASELINE_HINT,
      details: { flag: "--baseline" },
    });
  });
});

describe("check", () => {
  describe("on a server that is not on this machine", () => {
    it("refuses, naming the server and the run without it", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        "https://zitadel.example.com",
        "--json",
      ]);

      expect(result).toFailWith("E_VALIDATION");
      expect(result).toExplainExactly(
        "The checks run only on a server of this machine, and https://zitadel.example.com is not one",
      );
      expect(result).toHintAt("Leave --server out and the checks start one for the run");
      expect(result).toSuggestOnly(`check --cwd ${dir}`);
    });

    it("runs no check", async ({ dir }) => {
      const { engine, asked } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        "https://zitadel.example.com",
        "--json",
      ]);

      expect(asked).toEqual([]);
    });
  });

  describe("in a directory that holds no configuration", () => {
    it("refuses, pointing at the command that writes one", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toFailWith("E_VALIDATION");
      expect(result).toExplainExactly("This directory holds no .zitadel/ folder to check");
      expect(result).toHintAt(
        "Run the checks in the directory of a project, or name it with --cwd.",
      );
      expect(result).toSuggestOnly(`project create --origin '<url>' --cwd ${dir}`);
    });
  });

  describe("with a baseline that cannot be read", () => {
    it("refuses, saying what a baseline is", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--baseline",
        "../nowhere",
        "--json",
      ]);

      expect(result).toFailWith("E_VALIDATION");
      expect(result).toExplain("The baseline cannot be read: ");
      expect(result).toHintAt(
        "Name a folder that holds the .zitadel/ folder from before the change",
      );
    });
  });

  describe("with a file of the configuration the checks cannot read", () => {
    it("refuses, naming the file and what is wrong with it", async ({ dir }) => {
      const engine: Engine = async () => {
        throw new ConfigurationError(FLOW, "not valid JSON (Unexpected end of JSON input)");
      };
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toFailWith("E_VALIDATION");
      expect(result).toExplainExactly(
        `The checks cannot read ${FLOW}: not valid JSON (Unexpected end of JSON input)`,
      );
      expect(result).toHintAt("Fix the file and run the checks again.");
    });
  });

  describe("when the server it starts for the checks does not come up", () => {
    it("refuses, with what the server logged", async ({ dir }) => {
      vi.stubEnv("ZITADEL_SERVER_BINARY", await aFakeServerBinary("dying"));
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--json",
      ]);

      expect(result).toFailWith("E_NETWORK");
      expect(result).toExplain("The checks could not start a server to run on: ");
      expect(result).toHintAt("Start a local server in this directory to see why");
      expect(result).toSuggestOnly(`start --cwd ${dir}`, `check --server local --cwd ${dir}`);
      expect(parseJson(result.stdout)).toMatchObject({
        details: { reason: "server-exited", log_tail: expect.stringContaining(DYING_WORDS) },
      });
    });
  });

  describe("when a check's apply is refused", () => {
    it("words the refusal for the checks, with the hint as the fix", async ({ dir }) => {
      const refusals: unknown[] = [];
      const engine: Engine = async ({ configDir, apply }) => {
        await apply({
          dir: configDir,
          baseUrl: SERVER,
          projectId: "proj_1",
          projectSecret: "zpk_check",
          message: "the change",
        }).catch((error: unknown) => {
          refusals.push(error);
        });
        return aReportOf(SIGNED_UP);
      };
      await aConfigurationIn(dir);

      await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(refusals).toEqual([expect.any(ApplyRefusal)]);
      expect(refusals).toMatchObject([
        {
          message: expect.stringContaining("Configuration validation failed"),
          fix: "Fix the files named above and rerun; no changes were made.",
        },
      ]);
    });
  });

  describe("with --revert and no baseline", () => {
    it("refuses, since there is nothing to go back to", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--revert",
        "--json",
      ]);

      expect(result).toFailWith("E_VALIDATION");
      expect(result).toExplain("--baseline");
    });
  });

  describe("when every check passes", () => {
    it("reports each check, where they ran and what they came to", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP, SIGNED_IN_SLOWLY);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(parseJson(result.stdout)).toMatchObject({
        status: "ok",
        data: {
          title: "2 login checks passed",
          verdict: "passed",
          login: "flow",
          counts: { passed: 2, failed: 0, unverified: 0, accepted: 0 },
          checks: [
            {
              id: "signup:password",
              group: "new",
              title: "A new person can sign up with a password",
              status: "passed",
              trail: ["identifier", "password", "signed in"],
              notes: ["claims: email"],
              warnings: [],
            },
            {
              id: "signin:password",
              group: "new",
              title: "That person can sign in again",
              status: "passed",
              trail: ["identifier", "password", "signed in"],
              notes: [],
              warnings: ["The password step is asked twice."],
            },
          ],
          accepted: [],
          baseline: null,
          server: SERVER,
          throwaway_server: false,
          duration_ms: 1200,
        },
      });
    });

    it("succeeds", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toSucceed();
    });

    it("counts a single check in the singular", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(parseJson(result.stdout)).toMatchObject({ data: { title: "1 login check passed" } });
    });

    it("says in its title what the run accepted", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP, SIGNED_IN_SLOWLY, GIVEN_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--accept",
        "connection-off:github",
        "--json",
      ]);

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          title: "2 login checks passed, 1 accepted",
          accepted: ["connection-off:github"],
        },
      });
    });

    it("suggests comparing with what is committed when it compared with nothing", async ({
      dir,
    }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toSuggestOnly(`check --baseline git:HEAD --server ${SERVER} --cwd ${dir}`);
    });

    it("suggests the deploy too in a project, aimed at the project alone", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await makeProject(dir, { flows: { "default-login": {} } });

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toSuggestOnly(
        `check --baseline git:HEAD --server ${SERVER} --cwd ${dir}`,
        `deploy --message '<what changed>' --cwd ${dir}`,
      );
    });

    it("suggests no other comparison once it compared with a baseline", async ({ dir, other }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);
      await aConfigurationIn(other);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--baseline",
        other,
        "--json",
      ]);

      expect(result).toSuggestOnly();
    });

    it("reports the baseline it compared with", async ({ dir, other }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);
      await aConfigurationIn(other);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--baseline",
        other,
        "--json",
      ]);

      expect(parseJson(result.stdout)).toMatchObject({ data: { baseline: { folder: other } } });
    });
  });

  describe("asked to accept checks and to check the way back", () => {
    it("asks the checks for exactly that", async ({ dir, other }) => {
      const { engine, asked } = anEngineReporting(SIGNED_UP);
      await aConfigurationIn(dir);
      await aConfigurationIn(other);

      await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--baseline",
        other,
        "--revert",
        "--accept",
        "existing:password",
        "--accept",
        "mfa",
        "--json",
      ]);

      expect(asked).toEqual([
        expect.objectContaining({
          configDir: dir,
          baselineDir: other,
          baseUrl: SERVER,
          accept: ["existing:password", "mfa"],
          revert: true,
        }),
      ]);
    });
  });

  describe("when a check fails", () => {
    it("fails as a validation, counting what failed out of all", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP, LOCKED_OUT);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toFailWith("E_VALIDATION");
      expect(result).toExplainExactly("1 of 2 login checks failed");
    });

    it("carries every check in the failure, with what happened and the fix", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP, LOCKED_OUT);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(parseJson(result.stdout)).toMatchObject({
        details: {
          verdict: "failed",
          login: "flow",
          counts: { passed: 1, failed: 1, unverified: 0, accepted: 0 },
          checks: [
            { id: "signup:password", status: "passed" },
            {
              id: "existing:password",
              group: "existing",
              title: "A person who signed up before the change can still sign in",
              status: "failed",
              explanation:
                "The password step requires a passkey, but no enrollment action is available.",
              suggested_fix: "Enable passkey registration in .zitadel/flows/default-login.json.",
              reason: "stuck at passkey: nothing offers to register one",
              trail: ["identifier", "password", "stuck"],
              notes: [],
              warnings: [],
            },
          ],
          accepted: [],
          baseline: null,
          server: SERVER,
          throwaway_server: false,
          duration_ms: 1200,
        },
      });
    });

    it("counts beside it what could not be verified", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP, LOCKED_OUT, NOT_REACHED);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toExplainExactly("1 of 3 login checks failed, 1 not verified");
    });
  });

  describe("when a check could not be verified and none failed", () => {
    it("fails as a validation, saying that it is not known either way", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP, NOT_REACHED);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(result).toFailWith("E_VALIDATION");
      expect(result).toExplainExactly("1 of 2 login checks could not be verified");
    });

    it("tells the failure apart by its verdict", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP, NOT_REACHED);
      await aConfigurationIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        SERVER,
        "--json",
      ]);

      expect(parseJson(result.stdout)).toMatchObject({ details: { verdict: "unverified" } });
    });
  });

  describe("with --list", () => {
    it("lists each check a run would make, with what it asserts", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--list",
        "--json",
      ]);

      expect(parseJson(result.stdout)).toMatchObject({
        status: "ok",
        data: {
          title: "4 login checks listed",
          checks: [
            {
              id: "apply:change",
              group: "apply",
              title: "Apply the change",
              asserts: ["The server takes the configuration, as it would on a deploy."],
              notes: [
                "A refusal ends the run here, and cannot be accepted.",
                "What the deploy warns about is shown under it.",
              ],
            },
            {
              id: "signup:password",
              group: "new",
              title: "A new person can sign up with a password",
              asserts: [
                "They get a session, proven with a password.",
                `The user holds a value for every property ${CHECKED_SCHEMA} requires: email.`,
              ],
              notes: expect.arrayContaining(["Warns when it fails and leaves an account behind."]),
            },
            { id: "signin:password", group: "new", title: "…and sign in again" },
            {
              id: "profile:password",
              group: "profiles",
              title: "Someone who holds only a password can sign in",
            },
          ],
          baseline: null,
          revert: false,
        },
      });
    });

    it("succeeds", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--list",
        "--json",
      ]);

      expect(result).toSucceed();
    });

    it("runs no check", async ({ dir }) => {
      const { engine, asked } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      await runCommandForTest(aCheckRunBy(engine), "check", ["--cwd", dir, "--list", "--json"]);

      expect(asked).toEqual([]);
    });

    it("starts no server, so one that would not come up is no obstacle", async ({ dir }) => {
      vi.stubEnv("ZITADEL_SERVER_BINARY", await aFakeServerBinary("dying"));
      const { engine } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--list",
        "--json",
      ]);

      expect(result).toSucceed();
    });

    it("judges no server either, since it reaches none", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--server",
        "https://zitadel.example.com",
        "--list",
        "--json",
      ]);

      expect(result).toSucceed();
    });

    it("suggests the run it listed", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--list",
        "--json",
      ]);

      expect(result).toSuggestOnly(`check --cwd ${dir}`);
    });

    it("draws a check as its title and id, a dash per assertion, and the rest under them", async ({
      dir,
    }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--list",
      ]);

      expect(result.stdout).toContain(
        [
          "Apply the change (apply:change)",
          "  - The server takes the configuration, as it would on a deploy.",
          "    A refusal ends the run here, and cannot be accepted.",
          "    What the deploy warns about is shown under it.",
          "",
          "A new person can sign up with a password (signup:password)",
          "  - They get a session, proven with a password.",
          `  - The user holds a value for every property ${CHECKED_SCHEMA} requires: email.`,
          "",
        ].join("\n"),
      );
    });

    it("says under the checks how many there are, and that none ran", async ({ dir }) => {
      const { engine } = anEngineReporting(SIGNED_UP);
      await aPasswordLoginIn(dir);

      const result = await runCommandForTest(aCheckRunBy(engine), "check", [
        "--cwd",
        dir,
        "--list",
      ]);

      expect(result.stdout).toContain(
        "\n4 login checks listed\n\nNothing ran: the list is read from the files.",
      );
    });

    describe("with a baseline", () => {
      it("lists the checks of the people from before the change too", async ({ dir, other }) => {
        const { engine } = anEngineReporting(SIGNED_UP);
        await aPasswordLoginIn(dir);
        await aPasswordLoginIn(other);

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--baseline",
          other,
          "--list",
          "--json",
        ]);

        expect(idsIn(result.stdout)).toEqual([
          "apply:before",
          "apply:change",
          "signup:password",
          "signin:password",
          "existing:password",
          "profile:password",
        ]);
      });

      it("reports the baseline it would compare with", async ({ dir, other }) => {
        const { engine } = anEngineReporting(SIGNED_UP);
        await aPasswordLoginIn(dir);
        await aPasswordLoginIn(other);

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--baseline",
          other,
          "--list",
          "--json",
        ]);

        expect(parseJson(result.stdout)).toMatchObject({
          data: { baseline: { folder: other }, revert: false },
        });
      });

      it("lists the checks of the way back with --revert", async ({ dir, other }) => {
        const { engine } = anEngineReporting(SIGNED_UP);
        await aPasswordLoginIn(dir);
        await aPasswordLoginIn(other);

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--baseline",
          other,
          "--revert",
          "--list",
          "--json",
        ]);

        expect(parseJson(result.stdout)).toMatchObject({ data: { revert: true } });
        expect(idsIn(result.stdout)).toEqual(
          expect.arrayContaining([
            "apply:revert",
            "revert:existing:password",
            "revert:profile:password",
            "revert:new:password",
          ]),
        );
      });

      it("suggests the run with the same baseline and way back", async ({ dir, other }) => {
        const { engine } = anEngineReporting(SIGNED_UP);
        await aPasswordLoginIn(dir);
        await aPasswordLoginIn(other);

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--baseline",
          other,
          "--revert",
          "--list",
          "--json",
        ]);

        expect(result).toSuggestOnly(`check --baseline ${other} --revert --cwd ${dir}`);
      });

      it("refuses one that cannot be read, as a run does", async ({ dir }) => {
        const { engine } = anEngineReporting(SIGNED_UP);
        await aPasswordLoginIn(dir);

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--baseline",
          "../nowhere",
          "--list",
          "--json",
        ]);

        expect(result).toFailWith("E_VALIDATION");
        expect(result).toExplain("The baseline cannot be read: ");
      });
    });

    describe("with --accept", () => {
      it("refuses, since a list accepts nothing", async ({ dir }) => {
        const { engine } = anEngineReporting(SIGNED_UP);
        await aPasswordLoginIn(dir);

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--list",
          "--accept",
          "signup:password",
          "--json",
        ]);

        expect(result).toFailWith("E_VALIDATION");
        expect(result).toExplain("--list");
      });
    });

    describe("in a directory that holds no configuration", () => {
      it("refuses, as a run does", async ({ dir }) => {
        const { engine } = anEngineReporting(SIGNED_UP);

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--list",
          "--json",
        ]);

        expect(result).toFailWith("E_VALIDATION");
        expect(result).toExplainExactly("This directory holds no .zitadel/ folder to check");
      });
    });

    describe("with a file of the configuration the checks cannot read", () => {
      it("refuses, naming the file and what is wrong with it", async ({ dir }) => {
        const { engine } = anEngineReporting(SIGNED_UP);
        await write(dir, { [FLOW]: "{" });

        const result = await runCommandForTest(aCheckRunBy(engine), "check", [
          "--cwd",
          dir,
          "--list",
          "--json",
        ]);

        expect(result).toFailWith("E_VALIDATION");
        expect(result).toExplain(`The checks cannot read ${FLOW}: not valid JSON`);
        expect(result).toHintAt("Fix the file and run the checks again.");
      });
    });
  });

  describe("rendered for a terminal", () => {
    it("marks each check by what it came to", () => {
      const run = aRunOf(SIGNED_UP, GIVEN_UP);

      const drawn = aCommand().draw(run);

      expect(drawn.checks).toEqual([
        "✓ A new person can sign up with a password",
        "~ A person who signed up with github can still sign in",
        "  accepted by name",
      ]);
    });

    it("keeps a check that passed to its line", () => {
      const run = aRunOf(SIGNED_UP);

      const drawn = aCommand().draw(run);

      expect(drawn.checks).toEqual(["✓ A new person can sign up with a password"]);
    });

    it("shows under a check that passed what a person would still trip over", () => {
      const run = aRunOf(SIGNED_IN_SLOWLY);

      const drawn = aCommand().draw(run);

      expect(drawn.checks).toEqual([
        "✓ That person can sign in again",
        "  ! The password step is asked twice.",
      ]);
    });

    it("shows under a failed check what happened, the fix, and how to go ahead", () => {
      const run = aRunOf(SIGNED_UP, LOCKED_OUT);

      const drawn = aCommand().draw(run);

      expect(drawn.checks).toEqual([
        "✓ A new person can sign up with a password",
        "✗ A person who signed up before the change can still sign in",
        "",
        "  The password step requires a passkey, but no enrollment action is available.",
        "",
        "  Suggested fix: Enable passkey registration in .zitadel/flows/default-login.json.",
        "  If the change means this, pass --accept existing:password",
      ]);
    });

    it("says of a check that was not verified that it was not, and how to go ahead without it", () => {
      const run = aRunOf(NOT_REACHED);

      const drawn = aCommand().draw(run);

      expect(drawn.checks).toEqual([
        "? A new person can sign up with google",
        "",
        "  Not verified: The checks could not reach the provider that stands in for google.",
        "",
        "  To go ahead without it, pass --accept signin:google",
      ]);
    });

    it.for([
      {
        without: "an explanation",
        check: { ...LOCKED_OUT, explanation: undefined },
        said: "  stuck at passkey: nothing offers to register one",
      },
      {
        without: "an explanation or a reason",
        check: { ...LOCKED_OUT, explanation: undefined, reason: undefined },
        said: "  no reason given",
      },
    ])("falls back on what it has for a check without $without", ({ check, said }) => {
      const run = aRunOf(check);

      const drawn = aCommand().draw(run);

      expect(drawn.checks[2]).toBe(said);
    });

    it.for([
      {
        of: "a configuration the server refused",
        check: { ...LOCKED_OUT, id: "apply:change", group: "apply" },
      },
      {
        of: "an accept that nothing needed",
        check: { ...LOCKED_OUT, id: "accept:mfa", group: "declared" },
      },
    ] satisfies { of: string; check: CheckResult }[])(
      "offers no way to go ahead with $of",
      ({ check }) => {
        const run = aRunOf(check);

        const drawn = aCommand().draw(run);

        expect(drawn.checks).toEqual([
          "✗ A person who signed up before the change can still sign in",
          "",
          "  The password step requires a passkey, but no enrollment action is available.",
          "",
          "  Suggested fix: Enable passkey registration in .zitadel/flows/default-login.json.",
        ]);
      },
    );

    it("ends a check that has nothing under its explanation on the explanation", () => {
      const run = aRunOf(
        { ...LOCKED_OUT, id: "apply:change", group: "apply", suggestedFix: undefined },
        SIGNED_UP,
      );

      const drawn = aCommand().draw(run);

      expect(drawn.checks).toEqual([
        "✗ A person who signed up before the change can still sign in",
        "",
        "  The password step requires a passkey, but no enrollment action is available.",
        "",
        "✓ A new person can sign up with a password",
      ]);
    });

    it("sets a check that did not pass apart from the one after it", () => {
      const run = aRunOf(LOCKED_OUT, SIGNED_UP);

      const drawn = aCommand().draw(run);

      expect(drawn.checks.slice(-3)).toEqual([
        "  If the change means this, pass --accept existing:password",
        "",
        "✓ A new person can sign up with a password",
      ]);
    });

    describe("when several checks did not pass for one reason", () => {
      it("says it once and points the others at it, each with its own way to go ahead", () => {
        const run = aRunOf(LOCKED_OUT, LOCKED_OUT_TOO);

        const drawn = aCommand().draw(run);

        expect(drawn.checks).toEqual([
          "✗ A person who signed up before the change can still sign in",
          "",
          "  The password step requires a passkey, but no enrollment action is available.",
          "",
          "  Suggested fix: Enable passkey registration in .zitadel/flows/default-login.json.",
          "  If the change means this, pass --accept existing:password",
          "",
          "✗ A returning user who holds a password can still sign in",
          "",
          '  For the same reason as "A person who signed up before the change can still sign in" above. The same fix applies.',
          "  If the change means this, pass --accept profile:password",
        ]);
      });

      it("mentions no fix where the first had none", () => {
        const run = aRunOf(
          { ...LOCKED_OUT, suggestedFix: undefined },
          { ...LOCKED_OUT_TOO, suggestedFix: undefined },
        );

        const drawn = aCommand().draw(run);

        expect(drawn.checks.slice(-2)).toEqual([
          '  For the same reason as "A person who signed up before the change can still sign in" above.',
          "  If the change means this, pass --accept profile:password",
        ]);
      });

      it("says of the others that they were not verified, when that is what they came to", () => {
        const run = aRunOf(NOT_REACHED, { ...NOT_REACHED, id: "signin:github", title: "Another" });

        const drawn = aCommand().draw(run);

        expect(drawn.checks.slice(-2)).toEqual([
          '  Not verified, for the same reason as "A new person can sign up with google" above.',
          "  To go ahead without it, pass --accept signin:github",
        ]);
      });

      it("says in full what a check came to differently for the same reason", () => {
        const run = aRunOf(NOT_REACHED, {
          ...LOCKED_OUT,
          explanation: NOT_REACHED.explanation,
          suggestedFix: undefined,
        });

        const drawn = aCommand().draw(run);

        expect(drawn.checks.slice(-3)).toEqual([
          "  The checks could not reach the provider that stands in for google.",
          "",
          "  If the change means this, pass --accept existing:password",
        ]);
      });

      it("says in full what has another fix", () => {
        const run = aRunOf(LOCKED_OUT, { ...LOCKED_OUT_TOO, suggestedFix: "Another fix." });

        const drawn = aCommand().draw(run);

        expect(drawn.checks.slice(-4)).toEqual([
          "  The password step requires a passkey, but no enrollment action is available.",
          "",
          "  Suggested fix: Another fix.",
          "  If the change means this, pass --accept profile:password",
        ]);
      });
    });

    describe("with --verbose", () => {
      it("shows what the person saw and did, and what else is known", () => {
        const run = aRunOf(SIGNED_UP);

        const drawn = aCommand().draw(run, true);

        expect(drawn.checks).toEqual([
          "✓ A new person can sign up with a password",
          "  identifier · password · signed in",
          "  claims: email",
        ]);
      });

      it("says in full what an earlier check already said", () => {
        const run = aRunOf(LOCKED_OUT, LOCKED_OUT_TOO);

        const drawn = aCommand().draw(run, true);

        expect(drawn.checks.slice(-7)).toEqual([
          "✗ A returning user who holds a password can still sign in",
          "  identifier · password · stuck",
          "",
          "  The password step requires a passkey, but no enrollment action is available.",
          "",
          "  Suggested fix: Enable passkey registration in .zitadel/flows/default-login.json.",
          "  If the change means this, pass --accept profile:password",
        ]);
      });
    });

    it.for([
      { checks: [SIGNED_UP, SIGNED_IN_SLOWLY], totals: "2 passed" },
      { checks: [SIGNED_UP, LOCKED_OUT], totals: "1 passed, 1 failed" },
      { checks: [SIGNED_UP, NOT_REACHED], totals: "1 passed, 1 not verified" },
      { checks: [SIGNED_UP, GIVEN_UP], totals: "1 passed, 1 accepted" },
      {
        checks: [SIGNED_UP, LOCKED_OUT, NOT_REACHED, GIVEN_UP],
        totals: "1 passed, 1 failed, 1 not verified, 1 accepted",
      },
      { checks: [LOCKED_OUT], totals: "0 passed, 1 failed" },
    ])("totals the checks as $totals", ({ checks, totals }) => {
      const run = aRunOf(...checks);

      const drawn = aCommand().draw(run);

      expect(drawn.totals).toBe(totals);
    });

    it("says of a server started for the checks that it is gone again", () => {
      const run = aRunOf(SIGNED_UP);

      const drawn = aCommand().draw(run);

      expect(drawn.where).toBe(
        "The checks ran on a local server started for them and stopped again. Your project was not touched.",
      );
    });

    it("says of an app's own login that its pages were walked", () => {
      const run = aRunOf(SIGNED_UP);

      const drawn = aCommand().draw({ ...run, report: { ...run.report, login: "app" } });

      expect(drawn.where).toMatch(/ They walked your app's own pages in a browser\.$/);
    });

    it("says of the sign-in calls that no page was seen, and how to have those checked", () => {
      const run = aRunOf(SIGNED_UP);

      const drawn = aCommand().draw({ ...run, report: { ...run.report, login: "calls" } });

      expect(drawn.where).toContain(" They made the sign-in calls your app's server makes");
      expect(drawn.where).toMatch(/Name the app under "app" in \.zitadel\/checks\.json/);
    });

    it("names a server that was named, and says that the checks' project stays on it", () => {
      const run = { ...aRunOf(SIGNED_UP), throwaway: false };

      const drawn = aCommand().draw(run);

      expect(drawn.where).toBe(
        `The checks ran on ${SERVER}, in a project of their own that stays there. Your project was not touched.`,
      );
    });
  });
});

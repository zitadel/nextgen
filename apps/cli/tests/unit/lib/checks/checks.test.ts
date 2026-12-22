import { existsSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { NetworkError } from "@zitadel/api/runtime/fetch";
import {
  AppError,
  ConfigurationError,
  ApplyRefusal,
  type ApplyRequest,
  type CheckOptions,
  type CheckReport,
} from "@zitadel/checks";
import type { SetupServer } from "msw/node";
import { beforeEach, describe, expect, vi } from "vitest";

import { UnavailableError } from "@/lib/backend/errors";
import { toZitadelError } from "@/lib/errors";
import { ZitadelLibError } from "@/lib/lib-error";
import {
  type Baseline,
  type CheckHost,
  type CheckRequest,
  Checks,
  ChecksError,
  type ListRequest,
} from "@/lib/checks";
import { DiskStore } from "@/lib/zitadel";
import { it } from "@tests/fixtures";
import type { Daemons } from "@tests/fixtures/daemon";
import { aPasswordLoginIn, CHECKED_SCHEMA } from "@tests/helpers/checked-configuration";
import {
  answering,
  answeringPages,
  answeringVariables,
  projectOf,
  refusal,
  type Sent,
  TEST_SERVER,
} from "@tests/helpers/api-answers";
import { aFile, anOidcConnection } from "@tests/helpers/config";
import { GitScratch, isolateGit, write } from "@tests/helpers/git-repo";
import { aFakeServerBinary, DYING_WORDS, FAKE_SERVER_PID_LOG } from "@tests/helpers/local-server";
import { aDeployment, PROJECT_ID, SECRET_VARIABLE } from "@tests/helpers/records";
import { rejectionOf } from "@tests/helpers/thrown-value";

/** The engine a test answers for. */
type Engine = NonNullable<CheckHost["engine"]>;

/** A local server the checks are told to run on, which no test reaches. */
const SERVER = "http://127.0.0.1:8099";

/** The file every configuration here holds, from the folder being checked. */
const FLOW = ".zitadel/flows/default-login.json";

/** A file the engine refuses, from the folder being checked. */
const PROMISES = ".zitadel/checks.json";

/** What the flow file holds in the commit, and in the working tree after a change. */
const COMMITTED = '{"committed":true}\n';
const CHANGED = '{"committed":false}\n';

/** What a run that Ctrl-C interrupts aborts its signal with. */
const CANCELLED = new Error("Cancelled");

/** A failure that is neither the server's nor the configuration's. */
const BROKEN = new Error("the engine broke");

/** A report of a run that checked nothing, which is all a test of where the checks ran needs. */
const REPORT: CheckReport = {
  verdict: "passed",
  counts: { passed: 0, failed: 0, unverified: 0, accepted: 0 },
  results: [],
  accepted: [],
  login: "flow",
  durationMs: 1,
};

/** A run on {@link SERVER} that compares with nothing. */
const ON_THE_SERVER: CheckRequest = { revert: false, accept: [], server: SERVER };

/** A run on a server of its own that compares with nothing. */
const ON_ITS_OWN_SERVER: CheckRequest = { revert: false, accept: [] };

const scratch = new GitScratch();

/**
 * The checks of the configuration in `dir`, run by `engine` in place of the real one.
 *
 * @param dir - The folder being checked.
 * @param engine - What answers for the engine.
 * @param host - What the run differs in from one nobody interrupts and nobody listens to.
 * @returns The checks.
 */
function checksOf(dir: string, engine: Engine, host: Partial<CheckHost> = {}): Checks {
  return Checks.of(dir, {
    cliVersion: "0.0.0-test",
    env: {},
    signal: new AbortController().signal,
    progress: () => {
      return undefined;
    },
    refused: (error) => {
      return { message: toZitadelError(error).message };
    },
    engine,
    ...host,
  });
}

/**
 * An engine that passes every run and keeps what each was asked.
 *
 * @returns The engine, and what it was asked, oldest first.
 */
function anEngine(): { engine: Engine; asked: CheckOptions[] } {
  const asked: CheckOptions[] = [];
  return {
    asked,
    engine: async (options) => {
      asked.push(options);
      return REPORT;
    },
  };
}

/**
 * An engine that fails every run.
 *
 * @param failure - What it fails with.
 * @returns The engine.
 */
function anEngineFailingWith(failure: unknown): Engine {
  return async () => {
    throw failure;
  };
}

/**
 * Writes a configuration into a folder.
 *
 * @param dir - The folder.
 * @returns The folder.
 */
async function aConfigurationIn(dir: string): Promise<string> {
  await write(dir, { [FLOW]: CHANGED });
  return dir;
}

/**
 * A repository whose commit holds the configuration as {@link COMMITTED} and whose working tree
 * holds it as {@link CHANGED}.
 *
 * @returns The repository's folder.
 */
async function aChangedRepository(): Promise<string> {
  const dir = await scratch.committed({ [FLOW]: COMMITTED });
  await write(dir, { [FLOW]: CHANGED });
  return dir;
}

/**
 * Makes the server a run starts the stand-in, ended with the test even if the run leaves it.
 *
 * @param daemon - The test's processes.
 * @returns The file the stand-in appends its process id to once it runs.
 */
async function aServerToStart(daemon: Daemons): Promise<string> {
  const started = daemon.pidLog();
  vi.stubEnv("ZITADEL_SERVER_BINARY", await aFakeServerBinary("plain"));
  vi.stubEnv(FAKE_SERVER_PID_LOG, started);
  return started;
}

/**
 * Whether a server answers at an address.
 *
 * @param url - The server's address.
 * @returns Whether its readiness probe was answered.
 */
async function answers(url: string): Promise<boolean> {
  return fetch(`${url}/readyz`).then(
    (response) => {
      return response.ok;
    },
    () => {
      return false;
    },
  );
}

/**
 * Waits until no server answers at an address any more.
 *
 * @param url - The server's address.
 * @returns Once its readiness probe goes unanswered.
 */
async function gone(url: string): Promise<void> {
  if (await answers(url)) {
    return gone(url);
  }
}

describe("Checks.run", () => {
  describe("in a folder that holds no configuration", () => {
    it("refuses, saying what the directory lacks", async ({ dir }) => {
      const error = await rejectionOf(() => {
        return checksOf(dir, anEngine().engine).run(ON_THE_SERVER);
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-configuration",
        code: "E_VALIDATION",
        message: "This directory holds no .zitadel/ folder to check",
      });
    });
  });

  describe("on a server that was named", () => {
    it("runs the checks on that server", async ({ dir }) => {
      const { engine, asked } = anEngine();

      await checksOf(await aConfigurationIn(dir), engine).run(ON_THE_SERVER);

      expect(asked[0]?.baseUrl).toBe(SERVER);
    });

    it("checks the configuration of its folder", async ({ dir }) => {
      const { engine, asked } = anEngine();

      await checksOf(await aConfigurationIn(dir), engine).run(ON_THE_SERVER);

      expect(asked[0]?.configDir).toBe(dir);
    });

    it("passes on what the run accepts and that it checks the way back", async ({ dir }) => {
      const { engine, asked } = anEngine();

      await checksOf(await aConfigurationIn(dir), engine).run({
        ...ON_THE_SERVER,
        revert: true,
        accept: ["existing:password"],
      });

      expect([asked[0]?.accept, asked[0]?.revert]).toEqual([["existing:password"], true]);
    });

    it("binds the checks to the run's interrupt", async ({ dir }) => {
      const { engine, asked } = anEngine();
      const { signal } = new AbortController();

      await checksOf(await aConfigurationIn(dir), engine, { signal }).run(ON_THE_SERVER);

      expect(asked[0]?.signal).toBe(signal);
    });

    it("compares with nothing when no baseline is named", async ({ dir }) => {
      const { engine, asked } = anEngine();

      await checksOf(await aConfigurationIn(dir), engine).run(ON_THE_SERVER);

      expect(
        asked.map((options) => {
          return "baselineDir" in options;
        }),
      ).toEqual([false]);
    });

    it("answers with the report and the server, which is not its own", async ({ dir }) => {
      const run = await checksOf(await aConfigurationIn(dir), anEngine().engine).run(ON_THE_SERVER);

      expect(run).toEqual({ report: REPORT, server: SERVER, throwaway: false, warnings: [] });
    });

    it("turns a server that did not answer into the failure every command reports", async ({
      dir,
    }) => {
      const unreachable = new NetworkError(SERVER, "unreachable", "got no response");

      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngineFailingWith(unreachable)).run(
          ON_THE_SERVER,
        );
      });

      expect(error).toBeInstanceOf(UnavailableError);
      expect(error).toMatchObject({ message: "got no response", cause: unreachable });
    });

    it("passes on any other failure as it came", async ({ dir }) => {
      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngineFailingWith(BROKEN)).run(
          ON_THE_SERVER,
        );
      });

      expect(error).toBe(BROKEN);
    });
  });

  describe("with a folder as the baseline", () => {
    it("compares with that folder", async ({ dir, other }) => {
      const { engine, asked } = anEngine();
      await aConfigurationIn(other);

      await checksOf(await aConfigurationIn(dir), engine).run({
        ...ON_THE_SERVER,
        baseline: { folder: other },
      });

      expect(asked[0]?.baselineDir).toBe(other);
    });

    it("reads the folder's name from the folder being checked", async ({ dir }) => {
      const { engine, asked } = anEngine();
      await write(dir, { [`before/${FLOW}`]: COMMITTED });

      await checksOf(await aConfigurationIn(dir), engine).run({
        ...ON_THE_SERVER,
        baseline: { folder: "before" },
      });

      expect(asked[0]?.baselineDir).toBe(join(dir, "before"));
    });

    it("refuses a folder that holds no configuration", async ({ dir, other }) => {
      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngine().engine).run({
          ...ON_THE_SERVER,
          baseline: { folder: other },
        });
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-baseline",
        code: "E_VALIDATION",
        message: `The baseline cannot be read: ${other} holds no .zitadel/ folder`,
      });
    });
  });

  describe("with a commit as the baseline", () => {
    beforeEach(() => {
      isolateGit();
    });

    it("compares with the configuration as the commit has it", async () => {
      const read: string[] = [];
      const engine: Engine = async ({ baselineDir = "" }) => {
        read.push(await readFile(join(baselineDir, FLOW), "utf8"));
        return REPORT;
      };

      await checksOf(await aChangedRepository(), engine).run({
        ...ON_THE_SERVER,
        baseline: { commit: "HEAD" },
      });

      expect(read).toEqual([COMMITTED]);
    });

    it("leaves the working tree as it was", async () => {
      const dir = await aChangedRepository();

      await checksOf(dir, anEngine().engine).run({
        ...ON_THE_SERVER,
        baseline: { commit: "HEAD" },
      });

      expect(await readFile(join(dir, FLOW), "utf8")).toBe(CHANGED);
    });

    it("removes what it wrote of the commit once the checks ran", async () => {
      const { engine, asked } = anEngine();

      await checksOf(await aChangedRepository(), engine).run({
        ...ON_THE_SERVER,
        baseline: { commit: "HEAD" },
      });

      expect(
        asked.map((options) => {
          return existsSync(options.baselineDir ?? "");
        }),
      ).toEqual([false]);
    });

    it("refuses a folder that is in no repository", async ({ dir }) => {
      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngine().engine).run({
          ...ON_THE_SERVER,
          baseline: { commit: "HEAD" },
        });
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-baseline",
        message: "The baseline cannot be read: this folder is in no git repository",
      });
    });

    it("refuses a name no commit has", async () => {
      const error = await rejectionOf(async () => {
        return checksOf(await aChangedRepository(), anEngine().engine).run({
          ...ON_THE_SERVER,
          baseline: { commit: "nowhere" },
        });
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-baseline",
        message: "The baseline cannot be read: nowhere names no commit in this repository",
      });
    });

    it("refuses a commit that holds no configuration", async () => {
      const dir = await scratch.committed({ "README.md": "# app\n" });

      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngine().engine).run({
          ...ON_THE_SERVER,
          baseline: { commit: "HEAD" },
        });
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-baseline",
        message: "The baseline cannot be read: HEAD has no folder .zitadel here",
      });
    });
  });

  describe("when the engine cannot read a file of the configuration", () => {
    beforeEach(() => {
      isolateGit();
    });

    it.for<{
      of: string;
      side: "change" | "baseline";
      baseline: (before: string) => Baseline | undefined;
      named: (before: string) => string;
    }>([
      {
        of: "the change by its path in the folder",
        side: "change",
        baseline: () => {
          return undefined;
        },
        named: () => {
          return PROMISES;
        },
      },
      {
        of: "a baseline folder by its path in that folder",
        side: "baseline",
        baseline: (before) => {
          return { folder: before };
        },
        named: (before) => {
          return join(before, PROMISES);
        },
      },
      {
        of: "a baseline commit by its path and the commit",
        side: "baseline",
        baseline: () => {
          return { commit: "HEAD" };
        },
        named: () => {
          return `${PROMISES} at HEAD`;
        },
      },
    ])("refuses, naming a file of $of", async ({ side, baseline, named }, { other }) => {
      const unreadable = new ConfigurationError(PROMISES, "not valid JSON", side);
      await aConfigurationIn(other);

      const error = await rejectionOf(async () => {
        return checksOf(await aChangedRepository(), anEngineFailingWith(unreadable)).run({
          ...ON_THE_SERVER,
          baseline: baseline(other),
        });
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-unreadable",
        code: "E_VALIDATION",
        message: `The checks cannot read ${named(other)}: not valid JSON`,
      });
    });
  });

  describe("with an app that draws its own login", () => {
    it("says why the app did not start, with what it printed", async ({ dir }) => {
      const failure = new AppError("start", "the app did not start: it exited (1)", "no database");

      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngineFailingWith(failure)).run(
          ON_THE_SERVER,
        );
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-app",
        code: "E_VALIDATION",
        message: "The checks could not open your app's login: the app did not start: it exited (1)",
        details: { output: "no database" },
      });
    });

    it("says that there is no browser to walk it with", async ({ dir }) => {
      const failure = new AppError("browser", "Playwright is not installed here");

      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngineFailingWith(failure)).run(
          ON_THE_SERVER,
        );
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-browser",
        code: "E_VALIDATION",
        message: "The checks could not open your app's login: Playwright is not installed here",
      });
    });
  });

  describe("with no server named", () => {
    it("starts a server and runs the checks on it", async ({ dir, daemon }) => {
      await aServerToStart(daemon);
      const answered: boolean[] = [];
      const engine: Engine = async ({ baseUrl }) => {
        answered.push(await answers(baseUrl));
        return REPORT;
      };

      await checksOf(await aConfigurationIn(dir), engine).run(ON_ITS_OWN_SERVER);

      expect(answered).toEqual([true]);
    });

    it("answers with the report and the server, which was its own", async ({ dir, daemon }) => {
      await aServerToStart(daemon);
      const { engine, asked } = anEngine();

      const run = await checksOf(await aConfigurationIn(dir), engine).run(ON_ITS_OWN_SERVER);

      expect(run).toEqual({
        report: REPORT,
        server: asked[0]?.baseUrl,
        throwaway: true,
        warnings: [],
      });
    });

    it("stops the server once the checks ran", async ({ dir, daemon }) => {
      await aServerToStart(daemon);

      const run = await checksOf(await aConfigurationIn(dir), anEngine().engine).run(
        ON_ITS_OWN_SERVER,
      );

      expect(await answers(run.server)).toBe(false);
    });

    it("stops the server when the checks fail to run", async ({ dir, daemon }) => {
      await aServerToStart(daemon);
      const started: string[] = [];
      const engine: Engine = async ({ baseUrl }) => {
        started.push(baseUrl);
        throw BROKEN;
      };

      await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), engine).run(ON_ITS_OWN_SERVER);
      });

      expect(await Promise.all(started.map(answers))).toEqual([false]);
    });

    it("says that it starts a server, and where the checks run", async ({ dir, daemon }) => {
      await aServerToStart(daemon);
      const said: string[] = [];
      const progress = (message: string) => {
        said.push(message);
      };

      const run = await checksOf(await aConfigurationIn(dir), anEngine().engine, {
        progress,
      }).run(ON_ITS_OWN_SERVER);

      expect(said).toEqual([
        "Starting a server for the checks",
        `Running the checks on ${run.server}`,
      ]);
    });

    it("runs the server binary even when the shell names a container image", async ({
      dir,
      daemon,
    }) => {
      const started = await aServerToStart(daemon);

      await checksOf(await aConfigurationIn(dir), anEngine().engine, {
        env: { ZITADEL_LOCAL_IMAGE: "zitadel:test" },
      }).run(ON_ITS_OWN_SERVER);

      expect(existsSync(started)).toBe(true);
    });

    it("refuses when the server does not start, with what it logged", async ({ dir }) => {
      vi.stubEnv("ZITADEL_SERVER_BINARY", await aFakeServerBinary("dying"));

      const error = await rejectionOf(async () => {
        return checksOf(await aConfigurationIn(dir), anEngine().engine).run(ON_ITS_OWN_SERVER);
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-server",
        code: "E_NETWORK",
        message: expect.stringContaining("The checks could not start a server to run on: "),
        details: { reason: "server-exited", log_tail: expect.stringContaining(DYING_WORDS) },
      });
    });

    describe("when the run is interrupted", () => {
      it("fails with the interrupt when it came before the start", async ({ dir, daemon }) => {
        await aServerToStart(daemon);

        const error = await rejectionOf(async () => {
          return checksOf(await aConfigurationIn(dir), anEngine().engine, {
            signal: AbortSignal.abort(CANCELLED),
          }).run(ON_ITS_OWN_SERVER);
        });

        expect(error).toBe(CANCELLED);
      });

      it("starts no server when it came before the start", async ({ dir, daemon }) => {
        const started = await aServerToStart(daemon);

        await rejectionOf(async () => {
          return checksOf(await aConfigurationIn(dir), anEngine().engine, {
            signal: AbortSignal.abort(CANCELLED),
          }).run(ON_ITS_OWN_SERVER);
        });

        expect(existsSync(started)).toBe(false);
      });

      it("stops the server at once, before the checks have unwound", async ({ dir, daemon }) => {
        await aServerToStart(daemon);
        const interrupt = new AbortController();
        const unwound: string[] = [];
        const engine: Engine = async ({ baseUrl }) => {
          interrupt.abort(CANCELLED);
          await gone(baseUrl);
          unwound.push("after the server stopped");
          return REPORT;
        };

        await checksOf(await aConfigurationIn(dir), engine, { signal: interrupt.signal }).run(
          ON_ITS_OWN_SERVER,
        );

        expect(unwound).toEqual(["after the server stopped"]);
      });
    });
  });
});

describe("Checks.list", () => {
  /**
   * The ids of the checks a list holds.
   *
   * @param request - What the list is asked for.
   * @param dir - The folder being checked.
   * @param engine - The engine a run would use, which a list must leave alone.
   * @returns The ids, in the list's order.
   */
  async function listed(
    dir: string,
    request: ListRequest,
    engine: Engine = anEngine().engine,
  ): Promise<string[]> {
    const checks = await checksOf(dir, engine).list(request);
    return checks.map((check) => {
      return check.id;
    });
  }

  it("lists the checks a run of the folder's configuration makes, in its order", async ({
    dir,
  }) => {
    const ids = await listed(await aPasswordLoginIn(dir), { revert: false });

    expect(ids).toEqual(["apply:change", "signup:password", "signin:password", "profile:password"]);
  });

  it("says of each check what it asserts, in the configuration's own names", async ({ dir }) => {
    const checks = await checksOf(await aPasswordLoginIn(dir), anEngine().engine).list({
      revert: false,
    });

    expect(checks[1]).toMatchObject({
      id: "signup:password",
      asserts: [
        "They get a session, proven with a password.",
        `The user holds a value for every property ${CHECKED_SCHEMA} requires: email.`,
      ],
    });
  });

  it("runs nothing", async ({ dir }) => {
    const { engine, asked } = anEngine();

    await listed(await aPasswordLoginIn(dir), { revert: false }, engine);

    expect(asked).toEqual([]);
  });

  it("refuses a folder that holds no configuration", async ({ dir }) => {
    const error = await rejectionOf(() => {
      return listed(dir, { revert: false });
    });

    expect(error).toBeInstanceOf(ChecksError);
    expect(error).toMatchObject({
      reason: "checks-no-configuration",
      message: "This directory holds no .zitadel/ folder to check",
    });
  });

  describe("with a folder as the baseline", () => {
    it("lists the checks of the people from before the change too", async ({ dir, other }) => {
      await aPasswordLoginIn(other);

      const ids = await listed(await aPasswordLoginIn(dir), {
        baseline: { folder: other },
        revert: false,
      });

      expect(ids).toEqual([
        "apply:before",
        "apply:change",
        "signup:password",
        "signin:password",
        "existing:password",
        "profile:password",
      ]);
    });

    it("lists the way back when the run would check it", async ({ dir, other }) => {
      await aPasswordLoginIn(other);

      const ids = await listed(await aPasswordLoginIn(dir), {
        baseline: { folder: other },
        revert: true,
      });

      expect(ids).toEqual(
        expect.arrayContaining([
          "apply:revert",
          "revert:existing:password",
          "revert:profile:password",
          "revert:new:password",
        ]),
      );
    });

    it("refuses a folder that holds no configuration", async ({ dir, other }) => {
      const error = await rejectionOf(async () => {
        return listed(await aPasswordLoginIn(dir), { baseline: { folder: other }, revert: false });
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({
        reason: "checks-no-baseline",
        message: `The baseline cannot be read: ${other} holds no .zitadel/ folder`,
      });
    });
  });

  describe("with a commit as the baseline", () => {
    beforeEach(() => {
      isolateGit();
    });

    it("lists against the configuration as the commit has it", async () => {
      const dir = await scratch.committed({ [FLOW]: "{}\n" });
      await aPasswordLoginIn(dir);

      const ids = await listed(dir, { baseline: { commit: "HEAD" }, revert: false });

      expect(ids).toContain("existing:password");
    });
  });

  describe("with a file it cannot read", () => {
    it("refuses, naming a file of the change by its path in the folder", async ({ dir }) => {
      await write(await aPasswordLoginIn(dir), { [PROMISES]: "{" });

      const error = await rejectionOf(() => {
        return listed(dir, { revert: false });
      });

      expect(error).toBeInstanceOf(ChecksError);
      expect(error).toMatchObject({ reason: "checks-unreadable", code: "E_VALIDATION" });
      expect((error as Error).message).toContain(`The checks cannot read ${PROMISES}: `);
    });

    it("refuses, naming a file of a baseline folder by its path in that folder", async ({
      dir,
      other,
    }) => {
      await write(await aPasswordLoginIn(other), { [PROMISES]: "{" });

      const error = await rejectionOf(async () => {
        return listed(await aPasswordLoginIn(dir), { baseline: { folder: other }, revert: false });
      });

      expect(error).toMatchObject({ reason: "checks-unreadable" });
      expect((error as Error).message).toContain(
        `The checks cannot read ${join(other, PROMISES)}: `,
      );
    });
  });
});

describe("Checks.run, deploying for the checks", () => {
  /** The secret of the project the checks made, which only they hold. */
  const CHECK_SECRET = "secret-of-the-checks";

  /**
   * What the checks ask a deploy for: the folder, on the project they made.
   *
   * @param dir - The folder to deploy.
   * @returns The request.
   */
  function aDeployOf(dir: string): ApplyRequest {
    return {
      dir,
      baseUrl: TEST_SERVER,
      projectId: PROJECT_ID,
      projectSecret: CHECK_SECRET,
      message: "the change",
    };
  }

  /**
   * An engine that deploys the folder being checked and passes.
   *
   * @returns The engine, and what each deploy answered.
   */
  function anEngineDeploying(): { engine: Engine; answered: { warnings: string[] }[] } {
    const answered: { warnings: string[] }[] = [];
    return {
      answered,
      engine: async ({ configDir, apply }) => {
        answered.push(await apply(aDeployOf(configDir)));
        return REPORT;
      },
    };
  }

  /**
   * Writes a configuration a deploy takes and warns about twice: a connection whose subject is
   * the user's email, and which no schema lists.
   *
   * @param dir - The folder.
   * @returns The folder.
   */
  async function aDeployableConfigurationIn(dir: string): Promise<string> {
    await new DiskStore(dir).write(
      aFile("connections", "acme.json", anOidcConnection({ subject_claim: "email" })),
      "create",
    );
    return dir;
  }

  /**
   * Answers what a deploy asks of a project that holds the connection's secret and has no users
   * and nothing live.
   *
   * @param server - The test's MSW server.
   * @returns The release builds that arrived.
   */
  function aProjectToDeployTo(server: SetupServer): readonly Sent<"buildRelease">[] {
    answeringVariables(server, { ACME_CLIENT_SECRET: SECRET_VARIABLE });
    answering(server, "queryConnections", { connections: [] });
    answeringPages(server, "listDeployments", { deployments: [] });
    answeringPages(server, "queryUsers", { users: [] });
    answering(server, "createDeployment", aDeployment());
    return answering(server, "buildRelease", { id: "rel_1" });
  }

  it("deploys to the project the checks made, with its secret", async ({ dir, server }) => {
    const built = aProjectToDeployTo(server);

    await checksOf(await aDeployableConfigurationIn(dir), anEngineDeploying().engine).run(
      ON_THE_SERVER,
    );

    expect(
      built.map(({ url, headers }) => {
        return [projectOf(url), headers.get("authorization")];
      }),
    ).toEqual([[PROJECT_ID, `Bearer ${CHECK_SECRET}`]]);
  });

  it("answers the checks with what the deploy warned about", async ({ dir, server }) => {
    aProjectToDeployTo(server);
    const { engine, answered } = anEngineDeploying();

    await checksOf(await aDeployableConfigurationIn(dir), engine).run(ON_THE_SERVER);

    expect(answered).toEqual([
      {
        warnings: [
          expect.stringContaining("subject_claim is"),
          expect.stringContaining("is listed in sso.providers by no schema"),
        ],
      },
    ]);
  });

  it("fails a deploy the server refuses with what the server said", async ({ dir, server }) => {
    aProjectToDeployTo(server);
    answering(server, "buildRelease", refusal(403, "proj.permission_denied", "not yours"));

    const error = await rejectionOf(async () => {
      return checksOf(await aDeployableConfigurationIn(dir), anEngineDeploying().engine).run(
        ON_THE_SERVER,
      );
    });

    expect(error).toBeInstanceOf(ApplyRefusal);
    expect(error).toMatchObject({ message: "not yours", fix: undefined });
  });

  it("fails a deploy of a configuration that breaks a rule with the fix the run gives for it", async ({
    dir,
    server,
  }) => {
    aProjectToDeployTo(server);
    const refused: unknown[] = [];

    const error = await rejectionOf(async () => {
      return checksOf(await aConfigurationIn(dir), anEngineDeploying().engine, {
        refused: (failure) => {
          refused.push(failure);
          return { message: "The configuration breaks a rule", fix: "Fix the files" };
        },
      }).run(ON_THE_SERVER);
    });

    expect(error).toBeInstanceOf(ApplyRefusal);
    expect(error).toMatchObject({
      message: "The configuration breaks a rule",
      fix: "Fix the files",
    });
    expect(refused).toEqual([expect.any(ZitadelLibError)]);
    expect(refused).toMatchObject([
      { message: expect.stringContaining("Configuration validation failed (5 issues)") },
    ]);
  });

  it("fails a deploy that another deploy beat to the project", async ({ dir, server }) => {
    aProjectToDeployTo(server);
    answering(server, "createDeployment", refusal(409, "dep.conflict"));

    const error = await rejectionOf(async () => {
      return checksOf(await aDeployableConfigurationIn(dir), anEngineDeploying().engine).run(
        ON_THE_SERVER,
      );
    });

    expect(error).toBeInstanceOf(Error);
    expect(error).toMatchObject({ message: "the deploy ended as raced" });
  });
});

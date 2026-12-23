import { rmSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import {
  AppError,
  ApplyRefusal,
  type ApplyRequest,
  type CheckOptions,
  type CheckReport,
  ConfigurationError,
  externalReferencedFiles,
  type ListedCheck,
  listChecks,
  runChecks,
} from "@zitadel/checks";

import { createZitadelClient, translateFailure } from "@/lib/backend";
import { errorMessage } from "@/lib/errors";
import { File, Folder } from "@/lib/folder";
import { Repository, RepositoryError } from "@/lib/git";
import { Publisher } from "@/lib/publish";
import { LocalRuntime, LocalServerError } from "@/lib/server";

import { ChecksError } from "./errors";

/** The folder a project keeps its configuration in, from the project's root. */
const CONFIGURATION = ".zitadel";

/**
 * What a change is compared with: a folder that holds the configuration as it
 * was, or a commit that does.
 */
export type Baseline =
  | Readonly<{
      /** The folder, as the developer named it: absolute, or from the folder being checked. */
      folder: string;
    }>
  | Readonly<{
      /** Any name git resolves to a commit: a branch, a tag, `HEAD~1`, an id. */
      commit: string;
    }>;

/** What one run of the checks is asked for. */
export type CheckRequest = Readonly<{
  /** What the configuration is compared with; without one only the configuration itself is checked. */
  baseline?: Baseline;
  /** Whether the baseline is applied again afterwards, to check the way back. */
  revert: boolean;
  /** The ids of the checks the developer means not to pass. */
  accept: readonly string[];
  /** A server on this machine to run on; a throwaway one is started when there is none. */
  server?: string;
}>;

/** Which checks a list is asked for: the ones a run of the same request would make. */
export type ListRequest = Readonly<{
  /** What the configuration is compared with, as a run takes it. */
  baseline?: Baseline;
  /** Whether the checks of the way back are listed too. */
  revert: boolean;
}>;

/** What one run of the checks found, and where it ran. */
export type CheckRun = Readonly<{
  /** Every check and the run's verdict. */
  report: CheckReport;
  /** The address of the server the checks ran on. */
  server: string;
  /** Whether that server was started for this run and stopped again. */
  throwaway: boolean;
  /** What went wrong beside the checks, such as a throwaway server that would not stop. */
  warnings: readonly string[];
}>;

/** The engine that runs the checks, replaceable so a test can answer for it. */
type Engine = (options: CheckOptions) => Promise<CheckReport>;

/** What the checks need from the run that asks for them. */
export type CheckHost = Readonly<{
  /** The CLI release, which decides the server a throwaway start runs. */
  cliVersion: string;
  /** The run's environment: a throwaway server inherits it, and an apply reads it. */
  env: NodeJS.ProcessEnv;
  /** The run's Ctrl-C. */
  signal: AbortSignal;
  /** Where the run says what it is doing. */
  progress: (message: string) => void;
  /**
   * An apply that was refused, as the run reports it: what the server or a
   * rule said, and what to do about it where the run knows. A check that fails
   * on the apply shows the second as its suggested fix.
   */
  refused: (error: unknown) => Readonly<{ message: string; fix?: string }>;
  /** The engine; `@zitadel/checks` unless a test names another. */
  engine?: Engine;
}>;

/**
 * Outcome checks for one folder's configuration: whether people can still sign
 * up and sign in under it, and whether those who signed up before a change
 * still get in.
 *
 * The checks themselves are `@zitadel/checks`, which the test kit runs too.
 * This class gives them what only the CLI has: a server to run on, how the CLI
 * applies a configuration, and the configuration as a commit has it. Nothing
 * here touches the developer's own project: the engine applies copies to a
 * project it creates for the run.
 */
export class Checks {
  private readonly dir: string;
  private readonly host: CheckHost;

  /** The checks of the configuration in `dir`, for the run `host` describes. */
  private constructor(dir: string, host: CheckHost) {
    this.dir = dir;
    this.host = host;
  }

  /**
   * The checks of the configuration in a folder.
   *
   * @param dir - The folder that holds `.zitadel/`.
   * @param host - What the checks need from the run that asks.
   * @returns The checks, ready to run.
   */
  static of(dir: string, host: CheckHost): Checks {
    return new Checks(dir, host);
  }

  /**
   * Runs the checks and answers with every one of them.
   *
   * A check that fails is a result, not an error: the report carries it. What
   * is thrown is only what kept the checks from running.
   *
   * @param request - What to compare with, what to accept, and where to run.
   * @returns The report, and the server it was made on.
   * @throws {ChecksError} When the folder has no configuration, the baseline cannot be found,
   *   a file of either cannot be read, the throwaway server does not start, or the app that
   *   draws the login cannot be walked.
   * @throws {BackendError} When the server the checks run on does not answer as a Zitadel server.
   */
  async run(request: CheckRequest): Promise<CheckRun> {
    await this.expectConfiguration();
    const engine = this.host.engine ?? runChecks;
    return this.withBaseline(request.baseline, (baselineDir) => {
      return this.onServer(request.server, async (baseUrl) => {
        try {
          return await engine({
            configDir: this.dir,
            ...(baselineDir === undefined ? {} : { baselineDir }),
            baseUrl,
            apply: (applyRequest) => {
              return this.apply(applyRequest);
            },
            signal: this.host.signal,
            accept: [...request.accept],
            revert: request.revert,
          });
        } catch (error) {
          throw unreadable(error, request.baseline) ?? unwalkable(error) ?? translateFailure(error);
        }
      });
    });
  }

  /**
   * Lists the checks a run of the same request would make, each with what it
   * asserts, without running any.
   *
   * The list is read from the files alone: the folder's configuration, and
   * the baseline's where there is one. No server is started or reached, and
   * nothing is applied anywhere.
   *
   * @param request - What a run would compare with, and whether it would check the way back.
   * @returns The checks, in the order a run makes them.
   * @throws {ChecksError} When the folder has no configuration, the baseline cannot be found,
   *   or a file of either cannot be read.
   */
  async list(request: ListRequest): Promise<readonly ListedCheck[]> {
    await this.expectConfiguration();
    return this.withBaseline(request.baseline, async (baselineDir) => {
      try {
        return await listChecks({
          configDir: this.dir,
          ...(baselineDir === undefined ? {} : { baselineDir }),
          revert: request.revert,
        });
      } catch (error) {
        throw unreadable(error, request.baseline) ?? error;
      }
    });
  }

  /**
   * Refuses a folder that holds no configuration.
   *
   * @throws {ChecksError} `checks-no-configuration` when the folder has no `.zitadel/`.
   */
  private async expectConfiguration(): Promise<void> {
    if (!(await holdsConfiguration(this.dir))) {
      throw new ChecksError(
        "checks-no-configuration",
        `This directory holds no ${CONFIGURATION}/ folder to check`,
      );
    }
  }

  /**
   * Runs `work` with the folder that holds the configuration from before the
   * change, or with none when there is nothing to compare with.
   *
   * A commit's configuration is written to a temporary folder for the run and
   * removed afterwards, so the developer's working tree is never switched to
   * another commit to read it.
   *
   * @param baseline - What the change is compared with, if anything.
   * @param work - What to do with the folder.
   * @returns What `work` returns.
   * @throws {ChecksError} `checks-no-baseline` when the folder or the commit has no configuration to read.
   */
  private async withBaseline<T>(
    baseline: Baseline | undefined,
    work: (dir: string | undefined) => Promise<T>,
  ): Promise<T> {
    if (baseline === undefined) {
      return work(undefined);
    }
    if ("folder" in baseline) {
      const dir = resolve(this.dir, baseline.folder);
      if (!(await holdsConfiguration(dir))) {
        throw noBaseline(`${baseline.folder} holds no ${CONFIGURATION}/ folder`);
      }
      return work(dir);
    }
    const { commit } = baseline;
    return temporaryFolder("zitadel-check-baseline-", async (into) => {
      const exported = await this.exported(commit, into);
      return work(exported);
    });
  }

  /**
   * Writes the configuration as `commit` has it under `into`, along with any
   * project files outside `.zitadel/` referenced via `$file`.
   *
   * @param commit - The commit, by any name git knows it by.
   * @param into - The folder to write under.
   * @returns The folder that stands for the one being checked, holding `.zitadel/` as the commit has it.
   * @throws {ChecksError} `checks-no-baseline` when there is no repository, no such commit, or no configuration in it.
   */
  private async exported(commit: string, into: string): Promise<string> {
    try {
      const repository = await Repository.open(this.dir);
      if (repository === null) {
        throw noBaseline("this folder is in no git repository");
      }
      const outcome = await repository.exportAt(commit, CONFIGURATION, into);
      if (!outcome.exported) {
        throw noBaseline(outcome.reason);
      }
      const referenced = await externalReferencedFiles(outcome.dir).catch(() => {
        return [] as string[];
      });
      if (referenced.length > 0) {
        await repository.exportFilesAt(commit, referenced, into);
      }
      return outcome.dir;
    } catch (error) {
      if (error instanceof RepositoryError) {
        throw noBaseline(error.message);
      }
      throw error;
    }
  }

  /**
   * Runs the checks on a server: the one named, or a throwaway one that is
   * started in a temporary folder and stopped again whatever the checks did.
   *
   * A throwaway server keeps the developer's own local server and its data
   * out of it, and takes the project the checks create with it when it goes.
   * It is started sealed, so no setting of theirs can point it at a database
   * outside its folder.
   * It is the server binary this CLI ships, never a container: the provider
   * the checks stand in for listens on this machine's loopback, which a
   * container does not reach, and a check must not need Docker.
   *
   * When the checks fail to run, stopping is still tried and its own failure
   * dropped: the first error is the one to read. When they ran, a server that
   * would not stop is reported beside the report, which is still good.
   *
   * Ctrl-C calls a start off and stops a started server at once, instead of
   * when the step in flight has unwound: the run has about a second left by
   * then, and a server that outlives it sits in a folder nobody will look in.
   *
   * @param server - The server to run on, if one was named.
   * @param checks - Runs the checks on a server's address.
   * @returns The report, and where it was made.
   * @throws {ChecksError} `checks-no-server` when the throwaway server does not start.
   */
  private async onServer(
    server: string | undefined,
    checks: (baseUrl: string) => Promise<CheckReport>,
  ): Promise<CheckRun> {
    if (server !== undefined) {
      return { report: await checks(server), server, throwaway: false, warnings: [] };
    }
    const { signal } = this.host;
    return temporaryFolder("zitadel-check-server-", async (folder) => {
      const runtime = LocalRuntime.forFolder(Folder.of(folder), {
        cliVersion: this.host.cliVersion,
        progress: this.host.progress,
      });
      const stopQuietly = async () => {
        await runtime.stop().catch(() => {
          return undefined;
        });
      };
      const stopAtOnce = () => {
        void stopQuietly();
      };
      signal.addEventListener("abort", stopAtOnce, { once: true });
      try {
        this.host.progress("Starting a server for the checks");
        const started = await runtime
          // Sealed: nothing of the developer's, such as a database named in
          // their shell, reaches it, so the checks write nowhere else.
          .launch({ backend: "binary", shell: this.host.env, signal, sealed: true })
          .catch((error: unknown) => {
            // A start that Ctrl-C stopped did not fail: the run was cancelled.
            signal.throwIfAborted();
            if (error instanceof LocalServerError) {
              throw new ChecksError(
                "checks-no-server",
                `The checks could not start a server to run on: ${error.message}`,
                startFailure(error),
              );
            }
            throw error;
          });
        const url = started.runtime.server_url;
        this.host.progress(`Running the checks on ${url}`);
        const report = await checks(url).catch(async (error: unknown) => {
          await stopQuietly();
          throw error;
        });
        const leftRunning = await runtime.stop().then(
          () => {
            return [];
          },
          (error: unknown) => {
            return [
              `The server started for the checks at ${url} did not stop: ${errorMessage(error)}`,
            ];
          },
        );
        return { report, server: url, throwaway: true, warnings: leftRunning };
      } finally {
        signal.removeEventListener("abort", stopAtOnce);
      }
    });
  }

  /**
   * Makes a folder the configuration of the project the checks run on.
   *
   * The same code a deploy runs, so what the checks walk is what a deploy of
   * the folder would serve. The lockout scan runs too, and what it finds comes
   * back as a warning instead of a question: the project is throwaway, and
   * judging who is locked out is what the checks are for.
   *
   * @param request - The folder, and the project to apply it to.
   * @returns What the deploy warned about.
   * @throws {ApplyRefusal} With the reason and the hint an apply fails with, when the configuration is refused.
   */
  private async apply(request: ApplyRequest): Promise<{ warnings: string[] }> {
    try {
      const client = createZitadelClient({
        baseUrl: request.baseUrl,
        token: request.projectSecret,
        signal: this.host.signal,
      });
      const publisher = new Publisher(client, request.projectId);
      const prepared = await publisher.prepare({
        cwd: request.dir,
        env: this.host.env,
        mode: "deploy",
        dryRun: false,
        compare: true,
        json: true,
      });
      const { publication } = await publisher.deploy({ prepared, message: request.message });
      if (publication.outcome !== "deployed") {
        throw new Error(`the deploy ended as ${publication.outcome}`);
      }
      return {
        warnings: [
          ...prepared.warnings,
          ...prepared.lockouts.map((lockout) => {
            return lockout.message;
          }),
        ],
      };
    } catch (error) {
      const refused = this.host.refused(error);
      throw new ApplyRefusal(refused.message, refused.fix);
    }
  }
}

/**
 * What the engine threw, as the failure of a file the checks cannot read.
 *
 * @param error - What the engine threw.
 * @param baseline - What the run compares with, if anything.
 * @returns The failure to throw, or nothing when the engine threw something else.
 */
function unreadable(error: unknown, baseline: Baseline | undefined): ChecksError | undefined {
  if (!(error instanceof ConfigurationError)) {
    return undefined;
  }
  return new ChecksError(
    "checks-unreadable",
    `The checks cannot read ${fileOf(error, baseline)}: ${error.problem}`,
  );
}

/**
 * What the engine threw, as the failure of an app that cannot be walked.
 *
 * @param error - What the engine threw.
 * @returns The failure to throw, or nothing when the engine threw something else.
 */
function unwalkable(error: unknown): ChecksError | undefined {
  if (!(error instanceof AppError)) {
    return undefined;
  }
  const { kind, message, output } = error;
  const said = `The checks could not open your app's login: ${message}`;
  if (kind === "browser") {
    return new ChecksError("checks-no-browser", said);
  }
  // What it printed is the only trace of why, as the app is gone by now.
  return new ChecksError("checks-no-app", said, { output: output ?? null });
}

/**
 * A file the checks could not read, as the developer knows it: by its path
 * from the folder being checked, and for one of the baseline by the folder or
 * the commit it comes from.
 *
 * @param unreadable - What the checks refused.
 * @param baseline - What the run compares with, if anything.
 * @returns The file's name, for a message.
 */
function fileOf(unreadable: ConfigurationError, baseline: Baseline | undefined): string {
  if (unreadable.side === "change" || baseline === undefined) {
    return unreadable.file;
  }
  if ("folder" in baseline) {
    return join(baseline.folder, unreadable.file);
  }
  return `${unreadable.file} at ${baseline.commit}`;
}

/**
 * The baseline cannot be read.
 *
 * @param problem - Why: the folder or the commit that has no configuration, or what git said.
 * @returns The failure to throw.
 */
function noBaseline(problem: string): ChecksError {
  return new ChecksError("checks-no-baseline", `The baseline cannot be read: ${problem}`);
}

/**
 * What a throwaway server that did not start leaves to say. Its folder goes
 * with it, so the end of its log is the only trace of why, and the paths its
 * own details name lead nowhere.
 *
 * @param failure - What starting it failed with.
 * @returns Which failure it was, and what the server logged or the launch found.
 */
function startFailure(failure: LocalServerError): Readonly<Record<string, unknown>> {
  if (failure.kind === "server-exited" || failure.kind === "server-unready") {
    const { log_tail: logTail } = failure.details;
    return { reason: failure.kind, log_tail: typeof logTail === "string" ? logTail : null };
  }
  return { reason: failure.kind, ...failure.details };
}

/**
 * Whether a folder holds a configuration to check.
 *
 * @param dir - The folder, as the developer named it, so a link to it is followed.
 * @returns Whether `.zitadel` is a folder in it.
 */
async function holdsConfiguration(dir: string): Promise<boolean> {
  const entry = await File.of(join(dir, CONFIGURATION)).stat();
  return entry?.isDirectory === true;
}

/**
 * Runs `work` with a new temporary folder, removed afterwards however the
 * work ends.
 *
 * A failure to remove it is dropped: by then the work is done, and its result
 * must not be lost because a file in the folder was briefly held open.
 *
 * A run that Ctrl-C cuts short ends before the work has unwound this far, so
 * the folder is also removed as the process exits, which is all that still
 * runs then.
 *
 * @param prefix - What the folder's name starts with.
 * @param work - What to do with the folder.
 * @returns What `work` returns.
 */
async function temporaryFolder<T>(prefix: string, work: (dir: string) => Promise<T>): Promise<T> {
  const dir = await mkdtemp(join(tmpdir(), prefix));
  const removeAtExit = () => {
    try {
      rmSync(dir, { recursive: true, force: true });
    } catch {
      // Nothing is left to report it to, and the folder is in the system's temporary space.
    }
  };
  process.once("exit", removeAtExit);
  try {
    return await work(dir);
  } finally {
    process.off("exit", removeAtExit);
    await rm(dir, { recursive: true, force: true }).catch(() => {
      return undefined;
    });
  }
}

import { spawn } from "node:child_process";
import { constants, readFileSync, readdirSync } from "node:fs";
import { open, realpath } from "node:fs/promises";
import { createRequire } from "node:module";
import { basename, dirname, join } from "node:path";
import { StringDecoder } from "node:string_decoder";
import { buffer } from "node:stream/consumers";

import { resolveServerBinary, serverBinaryPath } from "@zitadel/server/binary";
import { execa } from "execa";
import pWaitFor from "p-wait-for";

import { errorMessage } from "@/lib/errors";
import { LocalServerError } from "@/lib/server/local/local-server-error";
import { isErrno } from "@/lib/errno";
import { File, Folder } from "@/lib/folder";
import {
  EMPTY_ENV,
  LOCAL_DEFAULTS,
  type ResolvedEnv,
  envSummary,
} from "@/lib/server/local/env-vars";
import type { BinaryRuntimeMetadata } from "@/lib/server/local/runtime";
import type { LogSink } from "@/lib/server/local/server-log";
import { type Clock, SystemClock } from "@/lib/clock";
import { stopSignal } from "./stop-signal";
import { type Launched, type Launcher, launched } from "./lifecycle";

const SERVER_NPM_PACKAGE = "@zitadel/server";
const COMMAND_ENV = "ZITADEL_SERVER_BINARY";
const COMMAND_VERSION_ENV = "ZITADEL_SERVER_BINARY_VERSION";
const STOP_TIMEOUT_MS = 10_000;
const STOP_KILL_TIMEOUT_MS = 2_000;
/** How often a followed log file is checked for new lines. */
const LOG_POLL_MS = 1_000;
const MIGRATE_FLAG = "--migrate";
/** What the server binary is called, whatever launched it. */
const SERVER_PROGRAM = "nextgen";

/**
 * The reinstall both failures suggest. It is npm whatever the project uses,
 * since the hints that go with it say npm installs @zitadel/server and its
 * platform package.
 */

const require = createRequire(import.meta.url);

export type BinaryLaunchSpec = Readonly<{
  cliVersion: string;
  dataDir: string;
  logPath: string;
  /** Project variables for the child's environment, never its argv. */
  env?: ResolvedEnv;
  /** Bootstrap user document for the local admin, passed as `--user-file`. */
  userFile?: string;
  /**
   * Start a server that reads nothing of the developer's: see {@link sealedServer}.
   * For a throwaway server, whose data must never land anywhere but its own data directory.
   */
  sealed?: boolean;
}>;

export type StopBinaryRuntimeResult = Readonly<{
  pid: number;
  signal?: NodeJS.Signals;
  status: "failed" | "stale" | "stopped";
  target: "process" | "process-group";
}>;

export type ServerLaunch = Readonly<{
  command: string;
  args: string[];
  serverPackage: string;
  serverVersion: string;
}>;

/**
 * Everything about running the server as a local process: which binary, how it
 * is started, whether it is alive, how it is stopped and where it logs. The
 * binary comes from `@zitadel/server`, which owns the list of platforms; the CLI
 * starts it directly, not through that package's wrapper script, so the pid it
 * records is the pid that holds the port.
 *
 * The pid in a record is not proof of anything on its own, and most of this
 * class is about that. Pids are reused (after a reboot the recorded one can be
 * any program), every directory's server runs the same program, and a launcher
 * that was killed can leave the server running without the process the record
 * names. So "is this record's server running" asks three things: some process
 * in the recorded group is alive, it runs the server program, and it serves
 * *this record's* data directory, which is what tells one directory's server
 * from another's. Stopping applies the same test first, so a stale record can
 * never signal an unrelated program.
 */
export class BinaryLauncher implements Launcher<BinaryRuntimeMetadata> {
  private readonly spec: BinaryLaunchSpec;

  constructor(spec: BinaryLaunchSpec) {
    this.spec = spec;
  }

  /**
   * Starts the server as a detached process and returns the record that identifies it.
   *
   * The binary is started directly, not through `@zitadel/server`'s wrapper script:
   * the pid recorded is then the pid that holds the port, so stopping it stops the
   * server and a wrapper that dies cannot leave the server running unrecorded.
   * It is detached (its own process group and session) so it outlives this CLI
   * invocation, and its output goes to the log file, which is how `zitadel logs`
   * reads a server that is no longer running. Project variables reach it through
   * its environment, never its arguments, so they do not show up in `ps`.
   *
   * The child writes to the log's descriptor itself, so the log is opened here and
   * not through a Folder, and a link at its name is never followed: a project that
   * commits `server.log` as a link would have the server's output appended to the
   * linked file.
   *
   * @param target - The port to bind and the URL the server is reached at.
   * @returns The record of the launched server.
   * @throws `ELINK` when the log is a link, `EISDIR` when it is a folder, `ENOTFILE` when it is
   *   not a regular file, such as a named pipe or a device, or has another name (a hard link),
   *   and a {@link LocalServerError} when the server binary cannot be found or started. A log
   *   that is opened is made readable by its owner only (0600), whatever mode it had.
   */
  async launch(target: {
    port: number;
    serverUrl: string;
  }): Promise<Launched<BinaryRuntimeMetadata>> {
    const { spec } = this;
    const command = BinaryLauncher.available(() => {
      return BinaryLauncher.command();
    });
    const env = spec.env ?? EMPTY_ENV;
    await Folder.create(dirname(spec.logPath), { private: true });
    const log = await open(
      spec.logPath,
      constants.O_WRONLY |
        constants.O_APPEND |
        constants.O_CREAT |
        (constants.O_NOFOLLOW ?? 0) |
        (constants.O_NONBLOCK ?? 0),
      0o600,
    ).catch((error: unknown) => {
      if (isErrno(error, "ELOOP")) {
        throw Object.assign(
          new Error(
            `${spec.logPath} is a link, and the CLI does not write the server's log through a link. Remove the link`,
          ),
          { code: "ELINK" },
        );
      }
      if (isErrno(error, "ENXIO")) {
        throw Object.assign(
          new Error(`${spec.logPath} is not a regular file, and the CLI writes only regular files`),
          { code: "ENOTFILE" },
        );
      }
      throw error;
    });
    try {
      const opened = await log.stat();
      if (!opened.isFile()) {
        throw Object.assign(
          new Error(`${spec.logPath} is not a regular file, and the CLI writes only regular files`),
          { code: "ENOTFILE" },
        );
      }
      if (opened.nlink > 1) {
        throw Object.assign(
          new Error(
            `${spec.logPath} has another name (a hard link), and the CLI does not write the server's log to a file with another name. Remove the other name`,
          ),
          { code: "ENOTFILE" },
        );
      }
      await log.chmod(0o600);
    } catch (error) {
      await log.close();
      throw error;
    }
    try {
      const userFileArgs: string[] = [];
      const bootstrapEnv: NodeJS.ProcessEnv = {};
      if (spec.userFile) {
        userFileArgs.push("--user-file", spec.userFile);
        bootstrapEnv.NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT = "true";
      }
      const sealed = spec.sealed === true ? await sealedServer(spec.dataDir) : undefined;
      const args = withMigrateFlag([...command.args, ...userFileArgs, ...(sealed?.args ?? [])]);
      const child = spawn(command.command, args, {
        detached: true,
        // On Windows a detached process otherwise opens a console window.
        windowsHide: true,
        ...(sealed ? { cwd: sealed.cwd } : {}),
        env: {
          ...(sealed?.env ?? process.env),
          // Declared project variables ride the child's environment, never argv.
          // A sealed server gets none of them.
          ...(sealed ? {} : env.values),
          // Loopback only, as Docker publishes its port: the network cannot reach the server.
          NEXTGEN_SERVER_ADDRESS: `127.0.0.1:${String(target.port)}`,
          NEXTGEN_SERVER_DATA_DIR: spec.dataDir,
          // Browser-facing URLs (claim, dashboard) must point at this local
          // server, not the cloud default the server config falls back to.
          NEXTGEN_SERVER_PUBLIC_BASE: target.serverUrl,
          // The platform project and the local admin travel together: the admin
          // is a user of it. The caller decides by passing a user file, and an
          // opted-out start passes none — leaving whatever the environment says
          // (by default nothing, which the server reads as disabled).
          ...bootstrapEnv,
        },
        stdio: ["ignore", log.fd, log.fd],
      });
      const pid = await spawned(child, command.command);
      return launched<BinaryRuntimeMetadata>({
        schema_version: 1,
        backend: "binary",
        pid,
        command: [command.command, ...args].join(" "),
        log_path: spec.logPath,
        server_package: command.serverPackage,
        server_version: command.serverVersion,
        port: target.port,
        server_url: target.serverUrl,
        data_dir: spec.dataDir,
        created_at: new Date().toISOString(),
        cli_version: spec.cliVersion,
        env: envSummary(env),
      });
    } finally {
      await log.close();
    }
  }

  /**
   * Whether the recorded server is alive, checked for identity: see
   * {@link BinaryLauncher.isRecordRunning}.
   */
  isAlive(record: BinaryRuntimeMetadata): Promise<boolean> {
    return BinaryLauncher.isRecordRunning(record);
  }

  /**
   * Whether a server that was just launched is alive. Not checked for identity:
   * `ps` shows a just-spawned process under its parent's name until it has
   * exec'd, and would wrongly read it as someone else's.
   */
  async isLaunchedAlive(server: Launched<BinaryRuntimeMetadata>): Promise<boolean> {
    return BinaryLauncher.isRunning(server.pid);
  }

  /** The pid and log file, which is where to look when a start fails. */
  describe(record: BinaryRuntimeMetadata): Readonly<Record<string, unknown>> {
    return { runtime: "binary", pid: record.pid, log_path: record.log_path };
  }

  /**
   * Stops the recorded server, leaving alone a pid that no longer belongs to it.
   */
  terminate(record: BinaryRuntimeMetadata): Promise<StopBinaryRuntimeResult> {
    return BinaryLauncher.stopRecord(record);
  }

  /**
   * Stops a server this run just spawned. Its pid is ours by construction, so it
   * is signalled without asking `ps`, which cannot tell on a machine with no
   * usable `ps` and would otherwise leave a failed start's server running.
   *
   * @param server - The server `launch` returned.
   * @returns What stopping it did.
   */
  terminateLaunched(server: Launched<BinaryRuntimeMetadata>): Promise<StopBinaryRuntimeResult> {
    return BinaryLauncher.stopPid(server.pid);
  }

  /**
   * The end of the server's log file, for explaining a failed start.
   */
  logTail(record: BinaryRuntimeMetadata, lines: number): Promise<string> {
    return BinaryLauncher.readLogs(record.log_path, lines);
  }

  /**
   * What `start` runs: the `ZITADEL_SERVER_BINARY` override, else the platform
   * binary of the bundled `@zitadel/server`, which must be built.
   */
  static command(env: NodeJS.ProcessEnv = process.env): ServerLaunch {
    const version = BinaryLauncher.version(env);
    return {
      command: env[COMMAND_ENV] || resolveServerBinary(),
      args: [],
      serverPackage: SERVER_NPM_PACKAGE,
      serverVersion: version,
    };
  }

  /**
   * The server version `start` runs from this CLI: the bundled `@zitadel/server`,
   * or what `ZITADEL_SERVER_BINARY_VERSION` names for an override.
   */
  static version(env: NodeJS.ProcessEnv = process.env): string {
    if (env[COMMAND_ENV]) {
      return env[COMMAND_VERSION_ENV]?.trim() || "override";
    }
    const manifest = require(resolveServerPackageManifest()) as { version?: unknown };
    if (typeof manifest.version === "string") {
      return manifest.version;
    } else {
      return "unknown";
    }
  }

  /**
   * The bundled server version, to compare with a running server's
   * `server_version`: a server another CLI release started serves that
   * release's API. `undefined` when the package cannot be read: a comparison
   * has nothing to go on then, and `start` reports the broken install itself
   * when it tries to run the server.
   */
  static bundledVersion(env: NodeJS.ProcessEnv = process.env): string | undefined {
    try {
      return BinaryLauncher.version(env);
    } catch {
      return undefined;
    }
  }

  /** The bundled server version, or a `LocalServerError` of kind `package-missing`. */
  static assertAvailable(): string {
    return BinaryLauncher.available(() => {
      if (!process.env[COMMAND_ENV]) {
        serverBinaryPath();
      }
      return BinaryLauncher.version();
    });
  }

  /** Runs `find`, turning any failure to locate the server into the error that says how to repair the install. */
  private static available<T>(find: () => T): T {
    try {
      return find();
    } catch (error) {
      throw new LocalServerError(
        "package-missing",
        "E_VALIDATION",
        "Zitadel server npm package is not available",
        { package: SERVER_NPM_PACKAGE, message: errorMessage(error) },
      );
    }
  }

  /**
   * Whether the server a record names is alive. The pid must still belong to it:
   * pids are reused, and after a reboot the recorded one can be any program.
   */
  static async isRecordRunning(record: BinaryRuntimeMetadata): Promise<boolean> {
    return BinaryLauncher.isRunning(record.pid) && (await ownsProcess(record)) !== "not-ours";
  }

  /**
   * Whether the server a record names is alive and known to be it. Unlike
   * {@link BinaryLauncher.isRecordRunning}, a pid whose owner cannot be told,
   * because the machine cannot list its processes, does not count: this gates
   * handing out a credential, which must not go to a program that took the port.
   *
   * @param record - The record of the server that was started.
   * @returns Whether the pid is alive and is that server.
   */
  static async isRecordOurs(record: BinaryRuntimeMetadata): Promise<boolean> {
    return BinaryLauncher.isRunning(record.pid) && (await ownsProcess(record)) === "ours";
  }

  /**
   * Stops the server a record names, and leaves alone a pid that has become something else.
   *
   * @param record - The record of the server that was started.
   * @returns What stopping it did: `stale` when the pid is not the server's.
   * @throws {LocalServerError} `processes-unlistable` when the pid is alive but the machine's
   *   processes cannot be listed, so whether it is the server is unknown: it is neither
   *   signalled nor reported stale, which would let `reset` delete the data under it.
   */
  static async stopRecord(record: BinaryRuntimeMetadata): Promise<StopBinaryRuntimeResult> {
    const ownership = await ownsProcess(record);
    if (ownership === "unknown" && BinaryLauncher.isRunning(record.pid)) {
      throw new LocalServerError(
        "processes-unlistable",
        "E_VALIDATION",
        `Process ${record.pid} is running, but the machine's processes cannot be listed to tell whether it is the local server`,
        { pid: record.pid },
      );
    }
    if (ownership !== "ours") {
      return { pid: record.pid, status: "stale", target: "process" };
    }
    return BinaryLauncher.stopPid(record.pid);
  }

  /** Whether the process, or any process left in the group it led, is alive. */
  static isRunning(pid: number): boolean {
    if (BinaryLauncher.isPidRunning(pid)) {
      return true;
    }
    if (process.platform === "win32") {
      return false;
    }
    try {
      process.kill(-pid, 0);
    } catch (error) {
      return isErrno(error, "EPERM");
    }
    return groupHasLiveMember(pid);
  }

  /**
   * Whether a process with this pid exists and has not exited. It says nothing
   * about whose it is: use {@link BinaryLauncher.isRecordRunning} for a
   * recorded server.
   */
  static isPidRunning(pid: number): boolean {
    try {
      process.kill(pid, 0);
    } catch (error) {
      return isErrno(error, "EPERM");
    }
    const state = procState(pid);
    return state === undefined || !exited(state);
  }

  /**
   * Stops a server by the pid it was recorded under. That pid is also the id of
   * the process group the server was started in, and a group outlives its
   * leader: a server whose leader died is still reached by signalling the group,
   * so liveness is the signal's answer, not a check on the leader alone.
   */
  static async stopPid(pid: number): Promise<StopBinaryRuntimeResult> {
    const term = signalRuntime(pid, "SIGTERM");
    if (!term.sent) {
      return { pid, status: "stale", target: term.target };
    }
    if (await waitForExit(pid, STOP_TIMEOUT_MS)) {
      return { pid, status: "stopped", target: term.target, signal: "SIGTERM" };
    }

    if (BinaryLauncher.isRunning(pid)) {
      const kill = signalRuntime(pid, "SIGKILL");
      if (kill.sent && (await waitForExit(pid, STOP_KILL_TIMEOUT_MS))) {
        return { pid, status: "stopped", target: kill.target, signal: "SIGKILL" };
      }
    }
    return { pid, status: "failed", target: term.target, signal: "SIGKILL" };
  }

  /**
   * A server's whole log file, or an empty string if it has none yet. Read from
   * the file, not the process, so a stopped server's log is still there. The log sits beside
   * the local admin's credential, so it is read as a credential is: never through a link,
   * which could name that credential.
   *
   * @param logPath - The log file.
   * @returns The log's text, or an empty string when there is no log yet.
   * @throws `ELINK` when the log is a link, and any other error reading it.
   */
  static async readLog(logPath: string): Promise<string> {
    return (
      (await Folder.of(dirname(logPath)).readIfExists(basename(logPath), { sensitive: true })) ?? ""
    );
  }

  /** The last `tail` lines of a server's log file, or an empty string if it has none yet. */
  static async readLogs(logPath: string, tail: number): Promise<string> {
    const content = await BinaryLauncher.readLog(logPath);
    const lines = content.split(/\r?\n/);
    const hasTrailingNewline = lines.at(-1) === "";
    const body = lines.slice(0, lines.length - Number(hasTrailingNewline));
    const selected = body.slice(-tail).join("\n");
    if (selected.length === 0) {
      return "";
    } else if (hasTrailingNewline) {
      return `${selected}\n`;
    } else {
      return selected;
    }
  }

  /**
   * Hands `sink` the log file as it is, then each part appended to it, until
   * the run's `signal` aborts or the CLI is asked to stop. The file is
   * polled by size: it is appended to by another process, and there is no
   * event to wait on that works on every platform.
   */
  static async followLogs(
    logPath: string,
    sink: LogSink,
    options: { clock?: Clock; signal: AbortSignal },
  ): Promise<void> {
    const clock = options.clock ?? new SystemClock();
    const stop = stopSignal(options.signal);
    try {
      const log = new AppendedLog(logPath);
      sink.existing(await log.next());
      while (!stop.signal.aborted) {
        await clock.wait(LOG_POLL_MS, stop.signal);
        if (!stop.signal.aborted) {
          sink.appended(await log.next());
        }
      }
    } finally {
      stop.dispose();
    }
  }
}

/**
 * A log file another process appends to, read a part at a time: each
 * {@link AppendedLog.next} returns what was written since the one before, the
 * first the whole file. Reading by byte offset, rather than by size after a
 * read, loses nothing written in between. A part ends where the file did when
 * it was read, which can be inside a character, so the decoder keeps a
 * character's first bytes until the rest are read.
 *
 * @remarks
 * This reads with `node:fs`, not `Folder`: `Folder` reads whole files only, and
 * this is the CLI's own log in its data folder, which it only reads.
 */
export class AppendedLog {
  private readonly path: string;
  private readonly decoder = new StringDecoder("utf8");
  private offset = 0;

  constructor(path: string) {
    this.path = path;
  }

  /**
   * Reads what was appended since the last call. The log is opened without following a link
   * at its name, as the server's log is never written through one, and without waiting on a
   * named pipe.
   *
   * @returns The new text, or an empty string when there is none or the file is missing. A file
   *   shorter than what was read of it is another one, as after it was deleted, and is read
   *   from the top.
   * @throws `ELINK` when the log is a link, `ENOTFILE` when it is not a regular file, such as
   *   a named pipe or a device, and any other error reading it.
   */
  async next(): Promise<string> {
    const handle = await open(
      this.path,
      constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0) | (constants.O_NONBLOCK ?? 0),
    ).catch((error: unknown) => {
      if (isErrno(error, "ENOENT")) {
        return undefined;
      }
      if (isErrno(error, "ELOOP")) {
        throw Object.assign(
          new Error(
            `${this.path} is a link, and the CLI does not read the server's log through a link`,
          ),
          { code: "ELINK" },
        );
      }
      throw error;
    });
    if (handle === undefined) {
      this.offset = 0;
      return "";
    }
    try {
      const opened = await handle.stat();
      if (!opened.isFile()) {
        throw Object.assign(
          new Error(`${this.path} is not a regular file, and the CLI reads only regular files`),
          { code: "ENOTFILE" },
        );
      }
      if (opened.size < this.offset) {
        this.offset = 0;
      }
      if (opened.size === this.offset) {
        return "";
      }
      const bytes = await buffer(
        handle.createReadStream({ start: this.offset, end: opened.size - 1, autoClose: false }),
      );
      this.offset += bytes.length;
      return this.decoder.write(bytes);
    } finally {
      await handle.close();
    }
  }
}

/**
 * Whether the recorded pid still belongs to the server that was started. The
 * process, or one left in the group it led, must run the program that was
 * started or the server itself (which is what a launcher that died leaves
 * behind), and must be serving this record's data directory: every directory's
 * server runs the same program, so the data directory in its environment is
 * what tells them apart. The record's data directory is the directory's own
 * (see `readRuntimeMetadata`), so a record cannot choose what it is checked
 * against. A record with no command, or a process whose environment does not
 * name the data directory, is not the server's. A process list or environment
 * that cannot be read (no `ps`, or one that refuses the options) leaves it
 * unknown, which a caller must neither signal nor take as gone. Windows has no
 * process list to check, and the pid is trusted there.
 *
 * @param record - The record of the server that was started.
 * @returns Whether the pid, or its group, is that server, or `unknown`.
 */
async function ownsProcess(record: BinaryRuntimeMetadata): Promise<Ownership> {
  if (process.platform === "win32") {
    return "ours";
  }
  const started = basename(record.command.split(" ")[0] ?? "");
  if (started === "") {
    return "not-ours";
  }
  const programs = [started, SERVER_PROGRAM];
  // `ww`: without it `ps` cuts the command column to `COLUMNS` (which tools
  // such as pnpm export), and the server's long path is cut before its name.
  const listing = await ps(["axww", "-o", "pid=,pgid=,command="]).catch(() => {
    return undefined;
  });
  if (listing === undefined) {
    return servesDataDir(record.pid, record.data_dir);
  }
  const candidates = listing.split(/\r?\n/).flatMap((line) => {
    const match = line.trim().match(/^(\d+)\s+(\d+)\s+(.*)$/);
    const named =
      match !== null &&
      programs.some((program) => {
        return (match[3] ?? "").includes(program);
      });
    const ours =
      match !== null && (Number(match[1]) === record.pid || Number(match[2]) === record.pid);
    if (named && ours) {
      return [Number(match[1])];
    } else {
      return [];
    }
  });
  const served = await Promise.all(
    candidates.map((pid) => {
      return servesDataDir(pid, record.data_dir);
    }),
  );
  if (served.includes("ours")) {
    return "ours";
  }
  return served.includes("unknown") ? "unknown" : "not-ours";
}

/**
 * Whether a process is the recorded server: yes, no, or not known because `ps` failed.
 */
type Ownership = "ours" | "not-ours" | "unknown";

const DATA_DIR_VARIABLE = "NEXTGEN_SERVER_DATA_DIR=";

/**
 * Whether a process's environment names a data directory as the server's. The two are compared
 * as written and with links resolved, as the server may have been started through a path
 * spelled another way than the directory's. Without `ps`, as in a slim container, the
 * environment is read from `/proc` where the system has one (Linux).
 *
 * @param pid - The process.
 * @param dataDir - The data directory it must serve.
 * @returns `ours` when its environment names that directory, `not-ours` when it names none or
 *   another, and `unknown` when its environment cannot be read.
 */
async function servesDataDir(pid: number, dataDir: string): Promise<Ownership> {
  const command = await ps(["eww", "-p", String(pid), "-o", "command="]).catch(() => {
    return undefined;
  });
  if (command === undefined) {
    const environ = await File.of(`/proc/${String(pid)}/environ`)
      .readIfExists()
      .catch(() => {
        return undefined;
      });
    if (environ === undefined) {
      return "unknown";
    }
    const named = environ
      .split("\0")
      .find((entry) => {
        return entry.startsWith(DATA_DIR_VARIABLE);
      })
      ?.slice(DATA_DIR_VARIABLE.length);
    return named !== undefined && (await sameDirectory(named, dataDir)) ? "ours" : "not-ours";
  }
  const at = command.indexOf(DATA_DIR_VARIABLE);
  if (at === -1) {
    return "not-ours";
  }
  const rest = command.slice(at + DATA_DIR_VARIABLE.length);
  if (
    rest.startsWith(dataDir) &&
    (rest.length === dataDir.length || /\s/.test(rest[dataDir.length] ?? ""))
  ) {
    return "ours";
  }
  const served = rest.match(/^(.*?)(?=\s[A-Z_][A-Z0-9_]*=|$)/)?.[1] ?? "";
  return (await sameDirectory(served, dataDir)) ? "ours" : "not-ours";
}

/**
 * Whether two paths name the same directory once links are resolved.
 *
 * @param served - The directory a process names.
 * @param dataDir - The directory it must be.
 * @returns Whether both resolve to the same real path.
 */
async function sameDirectory(served: string, dataDir: string): Promise<boolean> {
  const [servedReal, dataDirReal] = await Promise.all(
    [served, dataDir].map((path) => {
      return realpath(path).catch(() => {
        return undefined;
      });
    }),
  );
  return servedReal !== undefined && servedReal === dataDirReal;
}

/**
 * Runs `ps` and returns its output, rejecting where `ps` is missing or fails.
 */
async function ps(args: string[]): Promise<string> {
  return (await execa("ps", args, { timeout: 3000, maxBuffer: 16 * 1024 * 1024 })).stdout;
}

/**
 * Waits for a spawned server to exist, and detaches it. A binary that cannot be
 * run (missing, not executable) is reported by an `error` event, not thrown: left
 * unhandled it crashes the CLI with a stack trace, so it is awaited here and
 * turned into an error that says what to do.
 */
async function spawned(child: ReturnType<typeof spawn>, command: string): Promise<number> {
  try {
    const pid = await new Promise<number>((resolve, reject) => {
      child.once("error", reject);
      child.once("spawn", () => {
        if (child.pid) {
          resolve(child.pid);
        } else {
          reject(new Error("server process did not expose a pid"));
        }
      });
    });
    // Anything it reports from here on, such as a failed signal, is not the start's to raise.
    child.on("error", () => {
      return undefined;
    });
    child.unref();
    return pid;
  } catch (error) {
    throw new LocalServerError(
      "cannot-launch",
      "E_VALIDATION",
      "The Zitadel server could not be started",
      { command, message: errorMessage(error) },
    );
  }
}

function resolveServerPackageManifest(): string {
  try {
    return require.resolve(`${SERVER_NPM_PACKAGE}/package.json`);
  } catch (error) {
    throw new LocalServerError("package-missing", "E_VALIDATION", `Missing ${SERVER_NPM_PACKAGE}`, {
      message: errorMessage(error),
    });
  }
}

/**
 * A process's state letter from `/proc/<pid>/stat` (`Z` for a zombie), or
 * `undefined` where there is no `/proc`, the process is gone, or its entry
 * cannot be read.
 *
 * A process that has exited stays a zombie until its parent collects it, and a
 * zombie still answers `kill(pid, 0)`. The server and its launcher are not the
 * CLI's children, so they are collected by PID 1, and where PID 1 does not
 * collect orphans (a container started without an init) a stopped server would
 * otherwise look alive for good.
 */
function procState(pid: number): string | undefined {
  const stat = procStat(pid);
  return typeof stat === "object" ? stat.state : undefined;
}

/**
 * Whether a `/proc` state letter is that of a process that has exited: a
 * zombie (`Z`), or one its parent is collecting right now (`X`).
 */
function exited(state: string): boolean {
  return state === "Z" || state === "X";
}

/**
 * The state and process group of a process, read from `/proc/<pid>/stat`:
 * `undefined` where there is no such entry (no `/proc`, or the process is
 * gone), `"unreadable"` where the entry is there but cannot be read, such as
 * another user's process under a `/proc` mounted with `hidepid`.
 */
function procStat(pid: number): { state: string; pgrp: number } | "unreadable" | undefined {
  try {
    const stat = readFileSync(`/proc/${pid}/stat`, "utf8");
    // `pid (comm) state ppid pgrp …`: comm can hold spaces and parentheses, so
    // the fields are counted from the last `)`.
    const [state = "", , pgrp = ""] = stat.slice(stat.lastIndexOf(")") + 2).split(" ");
    if (!/^[A-Za-z]$/.test(state) || !/^\d+$/.test(pgrp)) {
      return "unreadable";
    }
    return { state, pgrp: Number(pgrp) };
  } catch (error) {
    return isErrno(error, "ENOENT") || isErrno(error, "ESRCH") ? undefined : "unreadable";
  }
}

/**
 * Whether a process group that answers a signal has a member that has not
 * exited (see {@link procState}). Only `/proc` showing members of the group,
 * every one of them exited, overrules the signal's answer: where `/proc` cannot
 * be listed, holds an entry that cannot be read and so might be a live member,
 * or shows no member at all (another pid namespace's `/proc`, or one that
 * hides other users' processes), the signal's answer stands.
 */
function groupHasLiveMember(pgid: number): boolean {
  const pids = readOrUndefined(() => {
    return readdirSync("/proc");
  });
  if (pids === undefined) {
    return true;
  }
  const stats = pids
    .filter((entry) => {
      return /^\d+$/.test(entry);
    })
    .map((entry) => {
      return procStat(Number(entry));
    });
  if (stats.includes("unreadable")) {
    return true;
  }
  const members = stats.filter((stat): stat is { state: string; pgrp: number } => {
    return typeof stat === "object" && stat.pgrp === pgid;
  });
  return (
    members.length === 0 ||
    members.some((member) => {
      return !exited(member.state);
    })
  );
}

/** What `read` returns, or `undefined` where it throws. */
function readOrUndefined<T>(read: () => T): T | undefined {
  try {
    return read();
  } catch {
    return undefined;
  }
}

/**
 * Signals one process. `false` when there is no such process, which is an answer, not an error.
 */
function signalProcess(pid: number, signal: NodeJS.Signals): boolean {
  try {
    process.kill(pid, signal);
    return true;
  } catch (error) {
    if (isErrno(error, "ESRCH")) {
      return false;
    }
    throw error;
  }
}

/**
 * Signals the whole process group the server was started in, falling back to the
 * process itself where there is no such group (Windows). The group, not the pid,
 * is what finds a server whose launcher died: a group lives as long as any
 * member does.
 */
function signalRuntime(
  pid: number,
  signal: NodeJS.Signals,
): { sent: boolean; target: "process" | "process-group" } {
  if (process.platform !== "win32") {
    try {
      process.kill(-pid, signal);
      return { sent: true, target: "process-group" };
    } catch (error) {
      if (!isErrno(error, "ESRCH")) {
        throw error;
      }
    }
  }
  return { sent: signalProcess(pid, signal), target: "process" };
}

/**
 * Waits for a stopped server to be gone. It polls: the server is not this
 * process's child, so there is no exit event to wait on.
 *
 * One look that finds it gone is the answer, and it is not looked for again: a
 * zombie collected between the signal and the read of `/proc` leaves a group
 * that answered and has no members, which counts as running.
 */
async function waitForExit(pid: number, timeoutMs: number): Promise<boolean> {
  return pWaitFor<boolean>(
    () => {
      return !BinaryLauncher.isRunning(pid) && pWaitFor.resolveWith(true);
    },
    {
      interval: 200,
      timeout: {
        milliseconds: timeoutMs,
        fallback: () => {
          return !BinaryLauncher.isRunning(pid);
        },
      },
    },
  );
}

/**
 * What a sealed server gets of the shell: where the system keeps programs,
 * homes, temporary files and trusted certificates. These are the names to
 * pass on rather than the ones to hold back, because the server reads more
 * than `NEXTGEN_*`: `TLS_CERT_FILE` and `TLS_KEY_FILE` have it listen on every
 * interface, and `OTEL_*` sends what it does elsewhere.
 */
const SYSTEM_VARIABLES = new Set([
  "PATH",
  "PATHEXT",
  "HOME",
  "USERPROFILE",
  "APPDATA",
  "LOCALAPPDATA",
  "TMPDIR",
  "TEMP",
  "TMP",
  "SYSTEMROOT",
  "SYSTEMDRIVE",
  "WINDIR",
  "TZ",
  "SSL_CERT_FILE",
  "SSL_CERT_DIR",
]);

/** The configuration file a sealed server reads, in its data directory. */
const SEALED_CONFIG = "sealed-server.json";

/**
 * How to start a server that reads nothing of the developer's, so its data
 * can land nowhere but its own data directory and only this machine reaches
 * it. The server reads its configuration from variables and from a
 * `nextgen.yaml` in the folder it starts in, in `./config` or in
 * `/etc/nextgen`: any of them can point it at another database, which it then
 * migrates and writes to, or open another port. So it gets only the shell's
 * {@link SYSTEM_VARIABLES}, starts in its data directory, and reads only a
 * file written for it there. The file pins its
 * database to the SQLite file in that directory, turns its console off, which
 * nobody opens on a throwaway server, and lets it reach this machine's
 * loopback as every local server may (`LOCAL_DEFAULTS`), where the identity
 * provider the checks stand in with listens.
 *
 * @param dataDir - The server's data directory.
 * @returns The arguments to add, the folder to start in and the environment to start with.
 */
async function sealedServer(
  dataDir: string,
): Promise<{ args: string[]; cwd: string; env: NodeJS.ProcessEnv }> {
  const folder = await Folder.create(dataDir, { private: true });
  const config = {
    database: { sqlite: { path: join(dataDir, "zitadel.db") } },
    server: { console_enabled: false },
    httpclient: { allow_list: LOCAL_DEFAULTS.NEXTGEN_HTTPCLIENT_ALLOW_LIST?.split(",") ?? [] },
  };
  await folder.writeText(SEALED_CONFIG, `${JSON.stringify(config, null, 2)}\n`);
  return {
    args: ["--config", join(dataDir, SEALED_CONFIG)],
    cwd: dataDir,
    // Windows spells a name in any case, such as `Path`.
    env: Object.fromEntries(
      Object.entries(process.env).filter(([name]) => {
        return SYSTEM_VARIABLES.has(name.toUpperCase());
      }),
    ),
  };
}

/**
 * The server applies schema migrations only when asked, and a local server must.
 */
function withMigrateFlag(args: string[]): string[] {
  if (args.includes(MIGRATE_FLAG)) {
    return args;
  } else {
    return [...args, MIGRATE_FLAG];
  }
}

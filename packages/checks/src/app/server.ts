import { spawn, type ChildProcess } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";
import { createServer, type AddressInfo } from "node:net";
import { setTimeout as delay } from "node:timers/promises";
import { stripVTControlCharacters } from "node:util";

import type { CheckTarget } from "../login";

/** How long an app may take to answer: long enough to build one first. */
const START_TIMEOUT_MS = 300_000;
/** How long it may take to go once told to. */
const STOP_TIMEOUT_MS = 5_000;
/** How long its output may stay open once it has gone. */
const CLOSE_TIMEOUT_MS = 1_000;
/** How much of what an app prints is kept. */
const KEPT_OUTPUT = 32_768;

/**
 * The app a `checks.json` names could not be walked at all: it did not start,
 * or there is no browser to walk it with. No check says anything then, so the
 * run throws it instead of reporting it.
 */
export class AppError extends Error {
  /** `start`: the app did not come up. `browser`: Playwright or its Chromium is missing. */
  readonly kind: "start" | "browser";
  /** The end of what the app printed, where it printed anything. */
  readonly output: string | undefined;

  constructor(kind: "start" | "browser", message: string, output?: string) {
    super(message);
    this.name = "AppError";
    this.kind = kind;
    this.output = output === "" ? undefined : output;
  }
}

/** The app, running against the throwaway project. */
export interface AppServer {
  /** How much it has printed so far, to ask {@link output} for what came after. */
  printed(): number;
  /** The end of what it printed, or of what it printed since. */
  output(since?: number): string;
  stop(): Promise<void>;
}

/** A port nothing listens on right now. */
export async function freePort(): Promise<number> {
  const server = createServer();
  await new Promise<void>((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, resolve);
  });
  const { port } = server.address() as AddressInfo;
  await new Promise((resolve) => server.close(resolve));
  return port;
}

/** The names frameworks hand to a browser under: `NEXT_PUBLIC_ZITADEL_PROJECT_ID`, … */
const PUBLIC_PREFIXES = ["", "NEXT_PUBLIC_", "NUXT_PUBLIC_", "VITE_", "PUBLIC_"];

/**
 * What an app is told about the throwaway project: the names the SDKs read,
 * with every prefix a framework needs to let its browser code see one, and
 * the port to listen on. The project secret goes under its server-side name
 * alone.
 */
export function appEnvironment(target: CheckTarget): Record<string, string> {
  const env: Record<string, string> = {
    PORT: new URL(target.origin).port,
    ZITADEL_ISSUER: target.origin,
    ZITADEL_PROJECT_SECRET: target.projectSecret,
  };
  for (const prefix of PUBLIC_PREFIXES) {
    env[`${prefix}ZITADEL_URL`] = target.baseUrl;
    env[`${prefix}ZITADEL_PROJECT_ID`] = target.projectId;
    if (target.publishableKey !== undefined) {
      env[`${prefix}ZITADEL_PUBLISHABLE_KEY`] = target.publishableKey;
    }
  }
  return env;
}

/** This process's own variables, as a shell the developer opened would have them. */
function ownEnvironment(): NodeJS.ProcessEnv {
  const { NODE_ENV: mode, ...rest } = process.env;
  // A test runner's mode is not one an app is built in.
  return mode === undefined || mode === "test" ? rest : { ...rest, NODE_ENV: mode };
}

/**
 * Start an app and wait until it answers on the target's origin.
 *
 * @param command - What starts it, for a shell.
 * @param cwd - The folder to start it in.
 * @param target - The project it signs people in to, and the origin it must answer on.
 * @throws {AppError} When it exits, or does not answer in time.
 */
export async function startApp(
  command: string,
  cwd: string,
  target: CheckTarget,
): Promise<AppServer> {
  const { origin, signal } = target;
  signal?.throwIfAborted();
  let output = "";
  let printed = 0;
  const posix = process.platform !== "win32";
  const child = spawn(command, {
    cwd,
    shell: true,
    // A group of its own, so that stopping the shell stops what it started.
    detached: posix,
    windowsHide: true,
    env: { ...ownEnvironment(), ...appEnvironment(target) },
    stdio: ["ignore", "pipe", "pipe"],
  });
  const keep = (chunk: Buffer) => {
    const text = chunk.toString("utf8");
    printed += text.length;
    output = (output + text).slice(-KEPT_OUTPUT);
  };
  child.stdout?.on("data", keep);
  child.stderr?.on("data", keep);
  let failure: Error | undefined;
  child.once("error", (error) => {
    failure = error;
  });
  const gone = new Promise<void>((resolve) => {
    child.once("close", () => resolve());
    child.once("error", () => resolve());
  });
  const kill = (how: NodeJS.Signals) => killTree(child, posix, how);
  // A cancelled run has about a second left, and the app must not outlive it.
  const killNow = () => kill("SIGKILL");
  process.once("exit", killNow);
  signal?.addEventListener("abort", killNow, { once: true });
  const app: AppServer = {
    printed: () => printed,
    output: (since = 0) => tail(printed > since ? output.slice(since - printed) : ""),
    async stop() {
      kill("SIGTERM");
      const until = Date.now() + STOP_TIMEOUT_MS;
      while (isRunning(child, posix) && Date.now() < until) {
        await delay(20);
      }
      if (isRunning(child, posix)) {
        kill("SIGKILL");
      }
      const closed = await Promise.race([
        gone.then(() => true),
        delay(CLOSE_TIMEOUT_MS, false, { ref: false }),
      ]);
      if (!closed) {
        // What left the group is out of reach, and may hold the output open for good.
        child.stdout?.destroy();
        child.stderr?.destroy();
        await gone;
      }
      process.off("exit", killNow);
      signal?.removeEventListener("abort", killNow);
    },
  };

  const deadline = Date.now() + START_TIMEOUT_MS;
  while (Date.now() < deadline) {
    signal?.throwIfAborted();
    if (failure || child.exitCode !== null || child.signalCode !== null) {
      await app.stop();
      throw notStarted(
        failure
          ? `it could not be run: ${failure.message}`
          : `it exited (${child.exitCode ?? child.signalCode}) before it answered on ${origin}`,
        output,
      );
    }
    const answered = await fetch(origin, {
      redirect: "manual",
      signal: AbortSignal.timeout(5_000),
    }).then(
      () => true,
      () => false,
    );
    if (answered) {
      return app;
    }
    await delay(150);
  }
  await app.stop();
  throw notStarted(
    `it did not answer on ${origin} within ${START_TIMEOUT_MS / 60_000} minutes; it has to listen on the port in PORT`,
    output,
  );
}

/** The app did not come up: why, and the line of its output that says most about it. */
function notStarted(why: string, output: string): AppError {
  const lines = plain(output)
    .split("\n")
    .filter((line) => line.trim() !== "");
  const telling = lines.find((line) => /error|not found|cannot|failed/i.test(line)) ?? lines.at(-1);
  return new AppError(
    "start",
    `the app did not start: ${why}${telling ? `. It printed: ${telling.trim().slice(0, 300)}` : ""}`,
    tail(output),
  );
}

/**
 * Whether a command, or anything it started, still runs. A shell goes as soon
 * as it is told to, and what it started can take longer. Windows has no
 * process groups to ask, so there it is about the command alone.
 */
function isRunning(child: ChildProcess, posix: boolean): boolean {
  if (child.pid === undefined) {
    return false;
  }
  return posix
    ? signalGroup(child.pid, 0) && !hasEnded(child.pid)
    : child.exitCode === null && child.signalCode === null;
}

/**
 * Whether everything in a process group has ended, and is only still listed
 * because nothing asked how it went: in many containers the first process,
 * which gets what others leave behind, never does. Only Linux says so.
 */
function hasEnded(group: number): boolean {
  const states = processes().flatMap((id) => {
    try {
      // Its number and its name in parentheses, then its state, parent and group.
      const stat = readFileSync(`/proc/${id}/stat`, "utf8");
      const [state, , of] = stat.slice(stat.lastIndexOf(")") + 2).split(" ");
      return Number(of) === group ? [state] : [];
    } catch {
      return [];
    }
  });
  return states.length > 0 && states.every((state) => state === "Z" || state === "X");
}

/** The process ids there are, where the system lists them as files. */
function processes(): string[] {
  try {
    return readdirSync("/proc").filter((name) => /^\d+$/.test(name));
  } catch {
    return [];
  }
}

/** Stop a command and everything it started. */
function killTree(child: ChildProcess, posix: boolean, how: NodeJS.Signals): void {
  if (child.pid === undefined || !isRunning(child, posix)) {
    return;
  }
  if (posix) {
    signalGroup(child.pid, how);
  } else {
    spawn("taskkill", ["/pid", String(child.pid), "/T", "/F"], { windowsHide: true });
  }
}

/** Signal a process group. Returns whether there was anything left in it. */
function signalGroup(id: number, signal: NodeJS.Signals | 0): boolean {
  try {
    return process.kill(-id, signal);
  } catch {
    return false;
  }
}

/** What an app printed, without the colours. */
const plain = (output: string): string => stripVTControlCharacters(output).trimEnd();

/** The last lines of what an app printed. */
function tail(output: string): string {
  return plain(output).split("\n").slice(-12).join("\n").slice(-1_500);
}

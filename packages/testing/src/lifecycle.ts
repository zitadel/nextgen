import { type ChildProcess, spawn, spawnSync } from "node:child_process";
import { closeSync, openSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { resolveServerBinary } from "@zitadel/server/binary";

import { getFreePort } from "./ports";
import type { LocalZitadelRuntime } from "./types";

/** How many ports a start on an unspecified port tries before giving up. */
const PORT_RACE_ATTEMPTS = 5;

const DEFAULT_TIMEOUT_MS = 120_000;

/** How long a stop waits for the server to exit before it kills it. */
const STOP_GRACE_MS = 10_000;

/** How long a stop waits for Node to reap the server after it exited. */
const REAP_WAIT_MS = 5000;

/** The file in the state dir that names the running server's pid. */
const PID_FILE = "server.pid";

// The line the server logs just before it binds its port. A failed bind ends
// the process right after it, so a child still running a moment after this
// line is the one answering.
const LISTENING_LINE = "server listening for requests";
const BIND_SETTLE_MS = 500;

/**
 * Settings a local server gets unless the environment sets them: the server
 * may fetch from this machine's loopback (ADR 061's development relaxation),
 * so an identity provider on `http://localhost:<port>` works as an issuer.
 */
const LOCAL_DEFAULTS: Readonly<Record<string, string>> = {
  NEXTGEN_HTTPCLIENT_ALLOW_LIST: "localhost,127.0.0.0/8,::1/128",
};

export interface BootServerOptions {
  /**
   * TCP port for the instance. Defaults to an OS-assigned free port; when
   * another process takes it before the server binds, the start is retried on
   * a fresh one. An explicit port is never retried.
   */
  port?: number;
  /**
   * State directory. Defaults to a fresh temp dir that is removed on stop;
   * a caller-provided dir is never removed.
   */
  dir?: string;
  /** The server binary; defaults to ZITADEL_SERVER_BINARY, then the @zitadel/server platform package. */
  serverBinary?: string;
  /** Keep the owned temp dir after stop (debugging). */
  keep?: boolean;
  timeoutMs?: number;
}

export interface BootedServer {
  baseUrl: string;
  runtime: LocalZitadelRuntime;
  stop(): Promise<void>;
}

/**
 * Boot an ephemeral local server: run the server binary with its state in
 * `dir`, on loopback, and wait until it answers `/readyz`. There is no CLI in
 * between; the binary is configured by its `NEXTGEN_*` environment, as any
 * deployment of it is.
 */
export async function bootLocalServer(options: BootServerOptions = {}): Promise<BootedServer> {
  const ownsDir = options.dir === undefined;
  const dir = options.dir ?? (await mkdtemp(join(tmpdir(), "zitadel-testing-")));
  const binary = options.serverBinary || process.env.ZITADEL_SERVER_BINARY || resolveServerBinary();
  const logPath = join(dir, "server.log");
  const timeoutMs = options.timeoutMs ?? DEFAULT_TIMEOUT_MS;

  // The free port is released before the server binds it, so a parallel
  // process can take it in between; the server then exits on the bind.
  const attempts = options.port === undefined ? PORT_RACE_ATTEMPTS : 1;
  for (let attempt = 1; ; attempt += 1) {
    const port = options.port ?? (await getFreePort());
    // localhost, not 127.0.0.1: a passkey needs a host name as its RP ID.
    const baseUrl = `http://localhost:${String(port)}`;
    // The log is appended to across attempts: read only what this one wrote.
    const logStart = logSize(logPath);
    const child = launch(binary, dir, port, baseUrl, logPath);
    const reaped = reapedOf(child);
    const outcome = await ready(child, baseUrl, timeoutMs, () => attemptLog(logPath, logStart));
    if (outcome === "ready" && child.pid !== undefined) {
      const pid = child.pid;
      writeFileSync(join(dir, PID_FILE), String(pid), { mode: 0o600 });
      return booted(baseUrl, { port, pid, dir, logPath }, ownsDir && !options.keep, reaped);
    }
    const log = await attemptLog(logPath, logStart);
    if (outcome === "timeout") {
      await terminate(child.pid);
    }
    if (attempt < attempts && /address already in use/i.test(log)) {
      continue;
    }
    // Keep the dir on failure: server.log inside it is the diagnostic.
    const hint = log.includes(LISTENING_LINE)
      ? ""
      : ` The boot waits for the log line "${LISTENING_LINE}"; a log level above info hides it.`;
    throw new Error(
      `the Zitadel server ${outcome === "timeout" ? `did not become ready in ${String(timeoutMs)}ms.${hint}` : "exited before it was ready."}\n` +
        `log: ${tail(log) || "(empty)"}\n` +
        `state dir kept for inspection: ${dir}`,
    );
  }
}

/**
 * Stop the server `bootLocalServer(options)` booted in `dir`, blocking until it
 * has exited, and remove the dir when the boot owned it. For a signal handler,
 * where the process exits before an awaited stop could finish; everywhere else
 * use `BootedServer.stop`.
 */
export function stopLocalServerSync(dir: string, options: BootServerOptions = {}): void {
  const pid = readPid(dir);
  if (pid !== undefined) {
    signal(pid, "SIGTERM");
    const deadline = Date.now() + STOP_GRACE_MS;
    while (alive(pid) && Date.now() < deadline) {
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 50);
    }
    if (alive(pid)) {
      signal(pid, "SIGKILL");
      const killed = Date.now() + 1000;
      while (alive(pid) && Date.now() < killed) {
        Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 10);
      }
    }
  }
  if (options.dir === undefined && !options.keep) {
    rmSync(dir, { recursive: true, force: true });
  }
}

function launch(
  binary: string,
  dir: string,
  port: number,
  baseUrl: string,
  logPath: string,
): ChildProcess {
  const log = openSync(logPath, "a", 0o600);
  try {
    const child = spawn(binary, ["--migrate"], {
      // Its own process group, so a stop ends the server and nothing else.
      detached: process.platform !== "win32",
      windowsHide: true,
      env: {
        ...LOCAL_DEFAULTS,
        ...process.env,
        // Loopback only: the network cannot reach a test server.
        NEXTGEN_SERVER_ADDRESS: `127.0.0.1:${String(port)}`,
        NEXTGEN_SERVER_DATA_DIR: join(dir, "nextgen-data"),
        NEXTGEN_SERVER_PUBLIC_BASE: baseUrl,
      },
      stdio: ["ignore", log, log],
    });
    child.unref();
    return child;
  } finally {
    closeSync(log);
  }
}

function logSize(logPath: string): number {
  try {
    return statSync(logPath).size;
  } catch {
    return 0;
  }
}

async function attemptLog(logPath: string, start: number): Promise<string> {
  const bytes = await readFile(logPath).catch(() => Buffer.alloc(0));
  return bytes.subarray(start).toString("utf8");
}

async function ready(
  child: ChildProcess,
  baseUrl: string,
  timeoutMs: number,
  log: () => Promise<string>,
): Promise<"ready" | "exited" | "timeout"> {
  let exited = false;
  child.once("exit", () => {
    exited = true;
  });
  child.once("error", () => {
    exited = true;
  });
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (exited) {
      return "exited";
    }
    try {
      const res = await fetch(`${baseUrl}/readyz`, { signal: AbortSignal.timeout(1000) });
      // Another process that took the port answers /readyz too: count it
      // only once this child has reached its bind and is still running after.
      if (res.ok && (await log()).includes(LISTENING_LINE)) {
        await new Promise((resolve) => setTimeout(resolve, BIND_SETTLE_MS));
        return exited ? "exited" : "ready";
      }
    } catch {
      // Not listening yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  return "timeout";
}

function booted(
  baseUrl: string,
  runtime: LocalZitadelRuntime,
  removeDir: boolean,
  reaped: Promise<void>,
): BootedServer {
  const runStop = async (): Promise<void> => {
    await terminate(runtime.pid);
    // terminate counts an exited server that Node has not reaped yet as gone.
    // Wait for the reap too, so that the pid is free once stop resolves: when
    // the event loop was busy as the server exited, a timer can run before
    // the loop polls for the exit.
    if (answers(runtime.pid)) {
      await settled(reaped, REAP_WAIT_MS);
    }
    if (removeDir) {
      await rm(runtime.dir, { recursive: true, force: true });
    }
  };
  // Memoize the in-flight stop so concurrent callers await the same cleanup,
  // and reset on failure so a failed stop can be retried instead of silently
  // leaving the server behind.
  let stopPromise: Promise<void> | undefined;
  const stop = (): Promise<void> => {
    stopPromise ??= runStop().catch((error: unknown) => {
      stopPromise = undefined;
      throw error;
    });
    return stopPromise;
  };
  return { baseUrl, runtime, stop };
}

/** Resolves once Node has reaped the child, after which its pid answers no signal. */
function reapedOf(child: ChildProcess): Promise<void> {
  return new Promise((resolve) => {
    if (child.exitCode !== null || child.signalCode !== null) {
      resolve();
      return;
    }
    child.once("exit", () => resolve());
    child.once("error", () => resolve());
  });
}

/**
 * Waits for the promise, at most `ms`. The timer also keeps the event loop
 * running meanwhile: the child is unref'd, so its exit alone would not.
 */
async function settled(promise: Promise<void>, ms: number): Promise<void> {
  let timer: NodeJS.Timeout | undefined;
  await Promise.race([promise, new Promise((resolve) => (timer = setTimeout(resolve, ms)))]);
  clearTimeout(timer);
}

async function terminate(pid: number | undefined): Promise<void> {
  if (pid === undefined || !alive(pid)) {
    return;
  }
  signal(pid, "SIGTERM");
  const deadline = Date.now() + STOP_GRACE_MS;
  while (alive(pid) && Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  if (alive(pid)) {
    signal(pid, "SIGKILL");
    while (alive(pid)) {
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
  }
}

/** Signals the server's process group where there is one, else the process. */
function signal(pid: number, name: NodeJS.Signals): void {
  try {
    process.kill(process.platform === "win32" ? pid : -pid, name);
  } catch {
    try {
      process.kill(pid, name);
    } catch {
      // Gone already.
    }
  }
}

/**
 * Whether the process runs. A process that exited but that its parent has not
 * reaped yet, a zombie, answers signal 0 too; it counts as gone, since a stop
 * that blocks the event loop keeps Node from reaping its own child.
 */
function alive(pid: number): boolean {
  return answers(pid) && !zombie(pid);
}

/** Whether the pid answers signal 0: a running process, or a zombie. */
function answers(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

function zombie(pid: number): boolean {
  if (process.platform === "linux") {
    try {
      // The state is the field after the parenthesised command name.
      const stat = readFileSync(`/proc/${String(pid)}/stat`, "utf8");
      return stat.slice(stat.lastIndexOf(")") + 2).startsWith("Z");
    } catch {
      return false;
    }
  }
  if (process.platform === "win32") {
    return false;
  }
  const ps = spawnSync("ps", ["-o", "stat=", "-p", String(pid)], { encoding: "utf8" });
  return ps.status === 0 && ps.stdout.trim().startsWith("Z");
}

function readPid(dir: string): number | undefined {
  try {
    const pid = Number.parseInt(readFileSync(join(dir, PID_FILE), "utf8").trim(), 10);
    return Number.isInteger(pid) && pid > 0 ? pid : undefined;
  } catch {
    return undefined;
  }
}

/** The last lines of a log, enough to see why a start failed. */
function tail(text: string, lines = 20): string {
  return text.trim().split("\n").slice(-lines).join("\n");
}

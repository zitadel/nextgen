#!/usr/bin/env node
// Starts a server binary the way a user runs a release — `nextgen --migrate`
// on an empty data dir, nothing else configured — waits until /readyz answers
// 200 and stops it again.
//
//   node scripts/smoke-server.mjs [binary]
//   node scripts/smoke-server.mjs --version <published version>
//
// Without an argument it runs this host's release binary: the bin/ of its
// platform package (apps/server-<platform>), which that package's
// build-binary task writes. With --version it installs that release of
// @zitadel/server from npm, as a customer does, and starts the binary the
// package resolves for this host (`@zitadel/server/binary`, what the CLI
// uses); the server must report that version. An empty --version is the
// same as none. The artifacts workflow (.github/workflows/artifacts.yml) runs
// it on macOS and Linux, without an install: it imports only Node built-ins.
// It does not run on Windows.
import { spawn } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";

import { isDirectRun, runCapture } from "./dev-process.mjs";
import { SERVER_PLATFORM_PACKAGES } from "./release-manifest.mjs";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));

/** This host's release binary, in its platform package's bin/. */
export function hostReleaseBinary(platform = process.platform, arch = process.arch) {
  const entry = SERVER_PLATFORM_PACKAGES.find(
    (candidate) => candidate.packageName === `@zitadel/server-${platform}-${arch}`,
  );
  if (!entry || platform === "win32") {
    throw new Error(`no server release binary to smoke for ${platform}/${arch}`);
  }
  return join(repoRoot, entry.packageDir, "bin", "nextgen");
}

/**
 * Runs `npm <args>` and resolves with its output, within a deadline: npm has
 * none of its own for a registry that takes a request and then sends nothing,
 * and a stalled npm holds the task until the CI job's limit cancels it, which
 * prints none of its output. An attempt that fails or runs out of time is
 * tried again, up to `attempts`; the last one's error carries npm's output.
 */
export async function npmWithDeadline(
  args,
  { cwd, timeoutMs, attempts = 3, retryDelayMs = 5_000 },
) {
  for (let attempt = 1; ; attempt++) {
    try {
      return await npmOnce(args, cwd, timeoutMs);
    } catch (error) {
      if (attempt >= attempts) {
        error.message = `${error.message}\n(attempt ${attempt} of ${attempts})`;
        throw error;
      }
      process.stderr.write(
        `[smoke] npm ${args.join(" ")}: attempt ${attempt} of ${attempts} failed, retrying: ${error.message.split("\n")[0]}\n`,
      );
      await delay(retryDelayMs);
    }
  }
}

function npmOnce(args, cwd, timeoutMs) {
  return new Promise((done, fail) => {
    const child = spawn("npm", args, { cwd, stdio: ["ignore", "pipe", "pipe"] });
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8").on("data", (chunk) => (stdout += chunk));
    child.stderr.setEncoding("utf8").on("data", (chunk) => (stderr += chunk));
    let timedOut = false;
    const timer = setTimeout(() => {
      timedOut = true;
      child.kill("SIGKILL");
    }, timeoutMs);
    child.once("error", (error) => {
      clearTimeout(timer);
      fail(error);
    });
    child.once("close", (code, signal) => {
      clearTimeout(timer);
      if (code === 0 && !timedOut) {
        done({ stdout, stderr });
        return;
      }
      const why = timedOut
        ? `ran longer than ${timeoutMs / 1000}s`
        : `failed with ${signal ? `signal ${signal}` : `exit ${code}`}`;
      const error = new Error(
        `npm ${args.join(" ")} ${why}\nSTDOUT:\n${stdout}\nSTDERR:\n${stderr}`,
      );
      error.stdout = stdout;
      error.stderr = stderr;
      error.timedOut = timedOut;
      fail(error);
    });
  });
}

/**
 * Waits until npm serves `name@version`: a release's platform packages reach
 * the registry minutes after @zitadel/server, and npm installs a missing
 * optional dependency as nothing at all. Only an answer that the version is
 * missing waits; npm failing to answer is no such answer and fails the smoke
 * after npmWithDeadline's attempts, instead of being polled until the deadline.
 */
async function waitForPublished(name, version, cwd, timeoutMs = 15 * 60_000) {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    let published;
    try {
      const { stdout } = await npmWithDeadline(["view", `${name}@${version}`, "version"], {
        cwd,
        timeoutMs: 30_000,
      });
      published = stdout.trim() === version;
    } catch (error) {
      // A package npm has never seen answers E404; a missing version of a
      // known one answers nothing, with exit 0.
      if (!/\bE404\b/.test(error.stderr ?? "")) throw error;
      published = false;
    }
    if (published) return;
    if (Date.now() > deadline) {
      throw new Error(`${name}@${version} is not on npm after ${timeoutMs / 60_000} minutes`);
    }
    await delay(20_000);
  }
}

/**
 * Installs @zitadel/server@<version> from npm into `dir` the way a customer
 * does, and returns the binary that release resolves for this host: its
 * `@zitadel/server/binary` export finds the platform package npm installed
 * as an optional dependency, as the CLI does.
 */
export async function installPublishedServer(version, dir) {
  await waitForPublished("@zitadel/server", version, dir);
  await waitForPublished(`@zitadel/server-${process.platform}-${process.arch}`, version, dir);
  // A few seconds normally; a tarball that stalls holds npm far longer. The
  // limits here and on the lookups add up to under ten minutes at worst, so
  // the smoke fails with its output before a 15-minute CI job is cancelled.
  const installed = await npmWithDeadline(
    ["install", "--prefix", dir, "--no-audit", "--no-fund", `@zitadel/server@${version}`],
    { cwd: dir, timeoutMs: 120_000, attempts: 2 },
  );
  process.stderr.write(installed.stdout + installed.stderr);
  // runCapture throws with the output when the resolution fails.
  const resolved = await runCapture(
    process.execPath,
    [
      "--input-type=module",
      "--eval",
      'console.log((await import("@zitadel/server/binary")).resolveServerBinary())',
    ],
    { cwd: dir },
  );
  return resolved.stdout.trim();
}

async function freePort() {
  const server = createServer();
  await new Promise((done, fail) => server.once("error", fail).listen(0, "127.0.0.1", done));
  const { port } = server.address();
  await new Promise((done) => server.close(done));
  return port;
}

/**
 * Runs `binary` with `args` on `dataDir` and resolves once it has exited,
 * with its exit code and output; kills it after `timeoutMs`. For one-shot
 * commands such as `migrate`.
 */
export async function runServerCommand({ binary, dataDir, args, env = {}, timeoutMs = 120_000 }) {
  const child = spawn(binary, args, {
    env: { ...process.env, NEXTGEN_SERVER_DATA_DIR: dataDir, ...env },
    stdio: ["ignore", "pipe", "pipe"],
  });
  let output = "";
  child.stdout.on("data", (chunk) => (output += chunk));
  child.stderr.on("data", (chunk) => (output += chunk));
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    child.kill("SIGKILL");
  }, timeoutMs);
  const [code, signal] = await new Promise((done, fail) =>
    child.once("error", fail).once("exit", (...exit) => done(exit)),
  ).finally(() => clearTimeout(timer));
  if (timedOut) {
    throw new Error(`${binary} ${args.join(" ")} ran longer than ${timeoutMs / 1000}s:\n${output}`);
  }
  return { code, signal, output };
}

/**
 * Starts `binary --migrate` on `dataDir`, listening on a free loopback port,
 * and resolves once GET /readyz answers 200. `stop()` sends SIGTERM and
 * resolves with the exit.
 */
export async function startServer({ binary, dataDir, env = {}, timeoutMs = 120_000 }) {
  if (!existsSync(binary)) throw new Error(`no server binary at ${binary}`);
  // A downloaded artifact loses its mode bits.
  chmodSync(binary, 0o755);
  const port = await freePort();
  const url = `http://127.0.0.1:${port}`;
  const child = spawn(binary, ["--migrate"], {
    env: {
      ...process.env,
      NEXTGEN_SERVER_ADDRESS: `127.0.0.1:${port}`,
      NEXTGEN_SERVER_PUBLIC_BASE: url,
      NEXTGEN_SERVER_DATA_DIR: dataDir,
      ...env,
    },
    stdio: ["ignore", "pipe", "pipe"],
  });
  let output = "";
  child.stdout.on("data", (chunk) => (output += chunk));
  child.stderr.on("data", (chunk) => (output += chunk));
  let exited = null;
  const exit = new Promise((done) => {
    child.once("error", (error) => {
      exited = { code: null, signal: null, error };
      done(exited);
    });
    child.once("exit", (code, signal) => {
      exited = { code, signal };
      done(exited);
    });
  });

  const stop = async () => {
    if (!exited) {
      child.kill("SIGTERM");
      const timer = setTimeout(() => child.kill("SIGKILL"), 30_000);
      await exit;
      clearTimeout(timer);
    }
    return { ...exited, output };
  };

  const deadline = Date.now() + timeoutMs;
  let status = 0;
  while (Date.now() < deadline && !exited) {
    // One request that hangs must not outlast the deadline.
    status = await fetch(`${url}/readyz`, { signal: AbortSignal.timeout(5_000) })
      .then((response) => response.status)
      .catch(() => 0);
    if (status === 200) return { url, port, stop, output: () => output };
    await delay(500);
  }
  await stop();
  const reason = exited?.error
    ? `could not start: ${exited.error.message}`
    : exited && (exited.code !== null || exited.signal)
      ? `exited (code ${exited.code}, signal ${exited.signal}) before /readyz answered`
      : `/readyz answered ${status} after ${timeoutMs / 1000}s`;
  throw new Error(`${binary} ${reason}:\n${output}`);
}

/**
 * Start, health check, stop: the whole smoke of one binary, or of the
 * published release `version`.
 */
export async function smokeServer({ binary, version } = {}) {
  const work = mkdtempSync(join(tmpdir(), "nextgen-smoke-"));
  const dataDir = join(work, "data");
  try {
    if (version) {
      const install = join(work, "install");
      mkdirSync(install);
      binary = await installPublishedServer(version, install);
    }
    binary ??= hostReleaseBinary();
    const started = Date.now();
    const server = await startServer({ binary, dataDir });
    const readyMs = Date.now() - started;
    const result = await server.stop();
    // A clean shutdown on SIGTERM exits 0.
    if (result.code !== 0) {
      throw new Error(
        `${binary} did not stop cleanly (code ${result.code}, signal ${result.signal}):\n${result.output}`,
      );
    }
    // The server logs its version with every record (text or JSON format).
    if (
      version &&
      !result.output.includes(`version=${version} `) &&
      !result.output.includes(`"version":"${version}"`)
    ) {
      throw new Error(`${binary} did not report version ${version}:\n${result.output}`);
    }
    return { binary, readyMs, exit: result };
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

if (isDirectRun(import.meta.url)) {
  try {
    const { values, positionals } = parseArgs({
      allowPositionals: true,
      options: { version: { type: "string" } },
    });
    const { binary, readyMs, exit } = await smokeServer({
      binary: positionals[0] ? resolve(positionals[0]) : undefined,
      version: values.version || undefined,
    });
    process.stderr.write(
      `[smoke-server] ${binary}: /readyz 200 after ${readyMs} ms; stopped (code ${exit.code}, signal ${exit.signal})\n`,
    );
  } catch (error) {
    console.error(error instanceof Error ? error.message : String(error));
    process.exit(1);
  }
}

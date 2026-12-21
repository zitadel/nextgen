import { execFile, spawn } from "node:child_process";
import { join } from "node:path";
import { promisify } from "node:util";

import { workspaceRoot } from "../../playwright.shared";

/**
 * The cells prototype's Compose stack (deploy/cells/README.md): where it
 * answers, and the `docker compose` calls the lane makes on it.
 */
export const composeFile = join(workspaceRoot, "deploy", "cells", "docker-compose.yaml");

/** The router, the one public origin; the platform (with eu1) and us1 on their own. */
export const stack = {
  router: `http://localhost:${process.env.CELLS_PORT || "8080"}`,
  platform: `http://127.0.0.1:${process.env.CELLS_PLATFORM_PORT || "8081"}`,
  us1: `http://127.0.0.1:${process.env.CELLS_US1_PORT || "8082"}`,
};

const run = promisify(execFile);

/**
 * The Compose project the lane's stack runs as (COMPOSE_PROJECT_NAME): its
 * own, so its database volumes are never those of a stack started by hand.
 */
export const projectName = "nextgen-cells-e2e";

/**
 * Where the lane's stack keeps its bootstrap state (CELLS_DATA_DIR): its own
 * directory, so a run starts empty and never touches the .data of a stack
 * started by hand.
 */
export const dataDir = join(workspaceRoot, "deploy", "cells", ".data-e2e");

/**
 * Empties {@link dataDir}. Through a container, as the files the steps write
 * belong to the user the image runs as, which the host user may not be.
 */
export async function wipeDataDir(): Promise<void> {
  await run(
    "docker",
    [
      "run",
      "--rm",
      "-v",
      `${dataDir}:/data`,
      "node:24-alpine",
      "sh",
      "-c",
      "rm -rf /data/* /data/.[!.]*",
    ],
    { cwd: workspaceRoot, timeout: 120_000 },
  );
}

/** Runs `docker compose -f deploy/cells/docker-compose.yaml <args>` and answers its stdout. */
export async function compose(args: string[], timeoutMs = 120_000): Promise<string> {
  try {
    const { stdout } = await run("docker", ["compose", "-f", composeFile, ...args], {
      cwd: workspaceRoot,
      timeout: timeoutMs,
      maxBuffer: 16 * 1024 * 1024,
    });
    return stdout;
  } catch (error) {
    const { stderr, stdout } = error as { stderr?: string; stdout?: string };
    throw new Error(
      `docker compose ${args.join(" ")} failed: ${(error as Error).message}\n${stdout ?? ""}${stderr ?? ""}`,
    );
  }
}

/** Runs `docker compose … <args>` with its output on the lane's, for the long build. */
export function composeLoud(args: string[]): Promise<void> {
  return new Promise((resolve, reject) => {
    const child = spawn("docker", ["compose", "-f", composeFile, ...args], {
      cwd: workspaceRoot,
      stdio: ["ignore", "inherit", "inherit"],
    });
    child.once("error", reject);
    child.once("close", (code) =>
      code === 0
        ? resolve()
        : reject(new Error(`docker compose ${args.join(" ")} exited with ${code}`)),
    );
  });
}

/** What the bootstrap left in the state directory: the root's login and its PAT. */
export async function rootCredentials(): Promise<{
  email: string;
  password: string;
  pat: string;
}> {
  const read = (path: string) =>
    compose(["run", "--rm", "--no-deps", "--entrypoint", "cat", "bootstrap", path]);
  const login = JSON.parse(await read("/state/root.json")) as {
    email: string;
    password: string;
  };
  const pat = (await read("/state/root.pat")).trim();
  if (!pat.startsWith("zpat_")) {
    throw new Error("the state directory holds no root PAT: did the bootstrap service finish?");
  }
  return { email: login.email, password: login.password, pat };
}

/** Waits until `url` answers 200, or fails after `timeoutMs` naming what it last got. */
export async function waitReady(url: string, timeoutMs = 120_000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  let last = "no answer";
  while (Date.now() < deadline) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(5_000) });
      if (response.status === 200) {
        return;
      }
      last = `HTTP ${response.status}`;
    } catch (error) {
      last = (error as Error).message;
    }
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  throw new Error(`${url} did not answer 200 within ${timeoutMs / 1000}s (last: ${last})`);
}

/** Whether a service's container reports healthy. */
async function healthy(service: string): Promise<boolean> {
  const out = await compose(["ps", "--format", "{{.Health}}", service]);
  return out.trim() === "healthy";
}

/** Stops one server (`platform` or `us1`). */
export async function stopService(service: "platform" | "us1"): Promise<void> {
  await compose(["stop", service]);
}

/** Starts one server again and waits until its healthcheck and the router say it serves. */
export async function startService(
  service: "platform" | "us1",
  timeoutMs = 120_000,
): Promise<void> {
  await compose(["start", service]);
  const deadline = Date.now() + timeoutMs;
  while (!(await healthy(service))) {
    if (Date.now() > deadline) {
      throw new Error(`${service} is not healthy ${timeoutMs / 1000}s after start: see its log`);
    }
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  // The router's readyz is the platform's.
  await waitReady(`${stack.router}/api/v1/readyz`, timeoutMs);
}

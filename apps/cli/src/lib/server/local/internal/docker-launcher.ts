import { execa } from "execa";

import { LocalServerError } from "@/lib/server/local/local-server-error";
import { isErrno } from "@/lib/errno";

import {
  EMPTY_ENV,
  EMPTY_SUMMARY,
  type EnvSummary,
  type ResolvedEnv,
  envSummary,
} from "@/lib/server/local/env-vars";
import {
  CONTAINER_DATA_DIR,
  CONTAINER_HTTP_PORT,
  type ContainerIdentity,
  type DockerRuntimeMetadata,
} from "@/lib/server/local/runtime";
import type { LogSink } from "@/lib/server/local/server-log";
import { stopSignal } from "./stop-signal";
import { type Launched, type Launcher, type StopOutcome, launched } from "./lifecycle";

export type DockerResult = {
  status: number;
  stdout: string;
  stderr: string;
};

/** How long listing the running containers may take before Docker counts as not answering. */
const DISCOVERY_TIMEOUT_MS = 2_000;

/** The label that names the host data folder of a local server container. */
const DATA_DIR_LABEL = "com.zitadel.data-dir";

/** Where the local admin's bootstrap user document is mounted in the container. */
const CONTAINER_ADMIN_USER_FILE = "/var/lib/zitadel/bootstrap/admin-user.json";

export type DockerLaunchSpec = Readonly<{
  cliVersion: string;
  containerName: string;
  image: string;
  dataDir: string;
  identity?: ContainerIdentity;
  /**
   * Project variables, passed as bare `--env NAME` so Docker copies each
   * value from the docker client's environment; no value appears in argv.
   */
  env?: ResolvedEnv;
  /** Host path of the local admin's bootstrap user document. */
  userFile?: string;
}>;

/** The arguments of one `docker run`: the launch spec plus the port it is published on. */
export type DockerRunSpec = DockerLaunchSpec & Readonly<{ port: number }>;

/**
 * Everything about running the server in a container: the `docker run` it
 * starts, whether the container is alive, how it is stopped and removed, and its
 * logs. The container is named for the directory, so whatever holds that name is
 * this directory's. That is why a container needs no identity check of the kind a
 * pid does: another directory's server cannot be running under this name.
 */
export class DockerLauncher implements Launcher<DockerRuntimeMetadata> {
  private readonly spec: DockerLaunchSpec;

  constructor(spec: DockerLaunchSpec) {
    this.spec = spec;
  }

  /**
   * Starts the container on the chosen port and returns the record that identifies it.
   *
   * The container is named for the directory, so a container with that name is
   * this directory's own leftover (a record that was lost, a container that
   * stopped) and is removed first. If `docker run` fails, whatever it may have
   * created is removed too, so a failed start leaves nothing behind.
   */
  async launch(target: {
    port: number;
    serverUrl: string;
  }): Promise<Launched<DockerRuntimeMetadata>> {
    const { spec } = this;
    // A leftover of an earlier start (a record that was lost, a container that
    // stopped) is removed before the name is taken again.
    await DockerLauncher.remove(spec.containerName);
    await ensureImage(spec.image);
    const env = spec.env ?? EMPTY_ENV;
    const result = await requireDocker(
      DockerLauncher.runArgs({ ...spec, port: target.port }, env.injected),
      "Start local Zitadel container",
      env.values,
    ).catch(async (error: unknown) => {
      // A run that failed after the container was created leaves it behind.
      await DockerLauncher.remove(spec.containerName).catch(() => {
        return false;
      });
      throw error;
    });
    return launched(
      DockerLauncher.metadata({
        cwdDataDir: spec.dataDir,
        cliVersion: spec.cliVersion,
        containerName: spec.containerName,
        containerId: result.stdout.trim(),
        image: spec.image,
        port: target.port,
        serverUrl: target.serverUrl,
        env: envSummary(env),
      }),
    );
  }

  /**
   * Whether the container is running. The container name is per directory, so
   * unlike a pid it cannot have been reused by another directory's server.
   */
  async isAlive(record: DockerRuntimeMetadata): Promise<boolean> {
    return (await DockerLauncher.inspect(record.container_name)).running;
  }

  /** A container just started is asked the same question as a recorded one: its name cannot be another's. */
  isLaunchedAlive(server: Launched<DockerRuntimeMetadata>): Promise<boolean> {
    return this.isAlive(server);
  }

  /** The container, which is where to look when a start fails. */
  describe(record: DockerRuntimeMetadata): Readonly<Record<string, unknown>> {
    return { runtime: "docker", container_name: record.container_name };
  }

  /**
   * The end of the container's log, read before a failed start removes the container.
   */
  logTail(record: DockerRuntimeMetadata, lines: number): Promise<string> {
    return DockerLauncher.readLogs(record.container_name, lines);
  }

  /**
   * Stops and removes the container; `stale` when it was already gone.
   */
  async terminate(record: DockerRuntimeMetadata): Promise<StopOutcome> {
    if (await DockerLauncher.remove(record.container_name)) {
      return { status: "stopped" };
    } else {
      return { status: "stale" };
    }
  }

  /**
   * Stops and removes a container this run just started: its name cannot be another's,
   * so it is stopped the same way as a recorded one.
   *
   * @param server - The container `launch` returned.
   * @returns What stopping it did: `stale` when it was already gone.
   */
  terminateLaunched(server: Launched<DockerRuntimeMetadata>): Promise<StopOutcome> {
    return this.terminate(server);
  }

  /**
   * The `docker run` arguments. The container's port is published on loopback
   * only, so a local server is not reachable from the network. Project variables
   * are passed as bare `--env NAME` so Docker copies them from the client's
   * environment and no value appears in the argument list.
   */
  static runArgs(spec: DockerRunSpec, envNames: readonly string[] = []): string[] {
    const args = [
      "run",
      "--detach",
      "--name",
      spec.containerName,
      "--label",
      `${DATA_DIR_LABEL}=${spec.dataDir}`,
      "--publish",
      `127.0.0.1:${spec.port}:${CONTAINER_HTTP_PORT}`,
      "--volume",
      `${spec.dataDir}:${CONTAINER_DATA_DIR}`,
      // Project variables first: Docker takes the last value for a repeated
      // name, so the CLI's own settings below always win.
      ...envNames.flatMap((name) => {
        return ["--env", name];
      }),
      "--env",
      `NEXTGEN_SERVER_ADDRESS=:${CONTAINER_HTTP_PORT}`,
      "--env",
      `NEXTGEN_SERVER_DATA_DIR=${CONTAINER_DATA_DIR}`,
      // Browser-facing URLs (claim, dashboard) must use the host-visible port
      // published above, not the cloud default the server config falls back to.
      "--env",
      `NEXTGEN_SERVER_PUBLIC_BASE=http://127.0.0.1:${spec.port}`,
    ];
    // The platform project and the local admin travel together: the admin is a
    // user of that project. A caller that wants a bare single-project instance
    // (test harnesses) starts without a user file and gets neither.
    if (spec.userFile) {
      args.push(
        "--env",
        "NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=true",
        "--volume",
        `${spec.userFile}:${CONTAINER_ADMIN_USER_FILE}:ro`,
      );
    }

    if (spec.identity) {
      args.push(
        "--volume",
        `${spec.identity.passwdFile}:/etc/passwd:ro`,
        "--volume",
        `${spec.identity.groupFile}:/etc/group:ro`,
        "--user",
        `${spec.identity.uid}:${spec.identity.gid}`,
      );
    }

    args.push(spec.image);
    // The image's CMD is `--migrate`; passing arguments replaces it, so keep it.
    if (spec.userFile) {
      args.push("--migrate", "--user-file", CONTAINER_ADMIN_USER_FILE);
    }
    return args;
  }

  /**
   * Builds the record of a container that was started.
   */
  static metadata(input: {
    cwdDataDir: string;
    cliVersion: string;
    containerName: string;
    containerId: string;
    image: string;
    port: number;
    serverUrl: string;
    env?: EnvSummary;
  }): DockerRuntimeMetadata {
    return {
      schema_version: 1,
      backend: "docker",
      container_name: input.containerName,
      container_id: input.containerId,
      image: input.image,
      port: input.port,
      server_url: input.serverUrl,
      data_dir: input.cwdDataDir,
      created_at: new Date().toISOString(),
      cli_version: input.cliVersion,
      env: envSummary(input.env ?? EMPTY_SUMMARY),
    };
  }

  /**
   * Whether the Docker daemon answers, as `docker version`'s result.
   */
  static available(): Promise<DockerResult> {
    return runDocker(["version", "--format", "{{.Server.Version}}"]);
  }

  /** Where the image can be had from: already here, or at the registry. Throws when neither. */
  static async imageAvailable(image: string): Promise<"local" | "remote"> {
    if (await imageExists(image)) {
      return "local";
    }

    const args = ["manifest", "inspect", image];
    const result = await runDocker(args).catch((error: unknown) => {
      throw dockerError(`Inspect Docker image ${image}`, args, error);
    });
    if (result.status === 0) {
      return "remote";
    }
    throw dockerError(`Inspect Docker image ${image}`, args, result);
  }

  /**
   * What Docker says about a container: whether it exists, is running, and which
   * image it runs. Absent containers are an answer (`exists: false`), not an error.
   */
  static async inspect(containerName: string): Promise<{
    exists: boolean;
    running: boolean;
    id?: string;
    image?: string;
  }> {
    const result = await runDocker([
      "inspect",
      "--format",
      "{{.Id}} {{.State.Running}} {{.Config.Image}}",
      containerName,
    ]);
    if (result.status !== 0) {
      return { exists: false, running: false };
    }
    const [id, running, ...imageParts] = result.stdout.trim().split(/\s+/);
    return { exists: true, running: running === "true", id, image: imageParts.join(" ") };
  }

  /**
   * The data folders of the local server containers that are running, whichever
   * folder started them. Empty where Docker is not installed or does not answer
   * within {@link DISCOVERY_TIMEOUT_MS}: it then runs no container anyone can use.
   */
  static async running(): Promise<string[]> {
    const listed = await runDocker(
      ["ps", "--filter", `label=${DATA_DIR_LABEL}`, "--format", `{{.Label "${DATA_DIR_LABEL}"}}`],
      {},
      DISCOVERY_TIMEOUT_MS,
    ).catch(() => {
      return undefined;
    });
    return listed?.status === 0 ? listed.stdout.split("\n").filter(Boolean) : [];
  }

  /**
   * Stops and removes the container. `false` when there was none to remove,
   * which is also the answer where Docker is not installed: the default runtime
   * runs without it, so `stop`, `reset` and a `start` that moves a directory off
   * a container must not fail for want of a `docker` to ask.
   */
  static async remove(containerName: string): Promise<boolean> {
    const inspect = await DockerLauncher.inspect(containerName).catch((error: unknown) => {
      // No `docker` on PATH: Docker is not installed, so it runs no container.
      if (isErrno(error, "ENOENT")) {
        return undefined;
      }
      throw error;
    });
    if (!inspect?.exists) {
      return false;
    }
    if (inspect.running) {
      await requireDocker(["stop", containerName], `Stop ${containerName}`);
    }
    await requireDocker(["rm", containerName], `Remove ${containerName}`);
    return true;
  }

  /**
   * The last `tail` lines of the container's log, or all of it. `docker logs`
   * replays the container's two streams separately, and the server logs to
   * stderr, so both are returned; reading stdout alone gave an empty log.
   */
  static async readLogs(containerName: string, tail: number | "all"): Promise<string> {
    const result = await requireDocker(
      ["logs", "--tail", String(tail), containerName],
      "Read logs",
    );
    // `docker logs` replays each stream on its own: the server logs to stderr.
    return result.stdout + result.stderr;
  }

  /**
   * Hands `sink` the container's log until interrupted. With a line count,
   * Docker picks the last lines itself and they arrive as appended, with what
   * follows them. With `"all"`, `sink` gets the whole log as it is first, for a
   * caller that picks lines Docker cannot (those at a level). `docker logs
   * --follow` then replays the log before it streams, so the replay is skipped,
   * stream by stream, by the lines read the first time; only whole lines are
   * handed over then, so a line still being written is not handed over twice.
   *
   * @param containerName - The container whose log is followed.
   * @param tail - How many of the last lines Docker picks, or `"all"`.
   * @param sink - Where the log is handed.
   * @param interrupted - The run's Ctrl-C; following stops once it aborts, even
   *   if it aborted before following began.
   */
  static async followLogs(
    containerName: string,
    tail: number | "all",
    sink: LogSink,
    interrupted: AbortSignal,
  ): Promise<void> {
    const replayed = { stdout: 0, stderr: 0 };
    if (tail === "all") {
      const existing = await requireDocker(["logs", "--tail", "all", containerName], "Read logs");
      const stdout = wholeLines(existing.stdout);
      const stderr = wholeLines(existing.stderr);
      sink.existing(stdout + stderr);
      replayed.stdout = stdout.split("\n").length - 1;
      replayed.stderr = stderr.split("\n").length - 1;
    }
    const stop = stopSignal(interrupted);
    try {
      await streamDocker(
        ["logs", "--tail", String(tail), "--follow", containerName],
        replayed,
        sink.appended,
        stop.signal,
      );
    } finally {
      stop.dispose();
    }
  }
}

/**
 * Runs `docker` and collects its output; the exit status is part of the result, not an exception.
 * A `docker` that could not be started at all (none on `PATH`) is thrown, as the
 * error Node reports for it.
 */
async function runDocker(
  args: string[],
  env: Readonly<Record<string, string>> = {},
  timeout?: number,
): Promise<DockerResult> {
  const result = await execa("docker", args, { stdin: "ignore", env, reject: false, timeout });
  if (result.code !== undefined) {
    throw result;
  }
  return { status: result.exitCode ?? 1, stdout: result.stdout, stderr: result.stderr };
}

/**
 * Runs `docker` until it ends or `signal` aborts, handing its whole lines over
 * as they come, each stream past its first `skip` lines. Ctrl-C reaches `docker`
 * as well; either way, a stop is not a failure.
 */
async function streamDocker(
  args: string[],
  skip: { stdout: number; stderr: number },
  write: (text: string) => void,
  signal: AbortSignal,
): Promise<void> {
  const subprocess = execa("docker", args, {
    stdin: "ignore",
    cancelSignal: signal,
    killSignal: "SIGINT",
    reject: false,
  });
  const remaining = { ...skip };
  await Promise.all(
    (["stdout", "stderr"] as const).map(async (stream) => {
      for await (const line of subprocess.iterable({ from: stream, preserveNewlines: true })) {
        // A line still being written is handed over once it is whole.
        if (!line.endsWith("\n")) {
          continue;
        }
        if (remaining[stream] > 0) {
          remaining[stream] -= 1;
        } else {
          write(line);
        }
      }
    }),
  );
  const result = await subprocess;
  if (result.failed && !result.isCanceled) {
    throw new LocalServerError(
      "docker-failed",
      "E_VALIDATION",
      result.exitCode === undefined
        ? `docker ${args.join(" ")} could not be run`
        : `docker ${args.join(" ")} exited with status ${result.exitCode}`,
      { args, message: result.shortMessage },
    );
  }
}

/** `text` up to and with its last line break: its whole lines. */
function wholeLines(text: string): string {
  return text.slice(0, text.lastIndexOf("\n") + 1);
}

/**
 * Runs `docker` and turns a failure into an error that says what was being done and how to check Docker.
 */
async function requireDocker(
  args: string[],
  action: string,
  env: Readonly<Record<string, string>> = {},
): Promise<DockerResult> {
  const result = await runDocker(args, env).catch((error: unknown) => {
    throw dockerError(action, args, error);
  });
  if (result.status !== 0) {
    throw dockerError(action, args, result);
  }
  return result;
}

/**
 * Whether the image is already on this machine.
 */
async function imageExists(image: string): Promise<boolean> {
  const args = ["image", "inspect", image];
  const result = await runDocker(args).catch((error: unknown) => {
    throw dockerError(`Inspect Docker image ${image}`, args, error);
  });
  return result.status === 0;
}

/**
 * Makes sure the image is on this machine, pulling it only if it is not.
 */
async function ensureImage(image: string): Promise<"local" | "pulled"> {
  if (await imageExists(image)) {
    return "local";
  }
  await requireDocker(["pull", "--quiet", image], `Pull Docker image ${image}`);
  return "pulled";
}

/**
 * Wraps a failed `docker` call, keeping its command and stderr for whoever is debugging.
 */
function dockerError(action: string, args: string[], cause: unknown): LocalServerError {
  if (cause && typeof cause === "object" && "stderr" in cause) {
    return new LocalServerError("docker-failed", "E_VALIDATION", `${action} failed`, {
      command: ["docker", ...args],
      stderr: String((cause as { stderr?: unknown }).stderr),
    });
  } else {
    return new LocalServerError("docker-failed", "E_VALIDATION", `${action} failed`, {
      command: ["docker", ...args],
      cause,
    });
  }
}

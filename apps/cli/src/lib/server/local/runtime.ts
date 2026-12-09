import { createHash } from "node:crypto";
import { realpathSync } from "node:fs";
import { lstat } from "node:fs/promises";
import { homedir } from "node:os";
import { isAbsolute, join, normalize, relative, resolve, sep } from "node:path";

import { LocalServerError } from "./local-server-error";

import { errorMessage } from "@/lib/errors";
import { isErrno } from "@/lib/errno";
import { File, Folder } from "@/lib/folder";
import { parseJsonObject } from "@/lib/json";
import { ancestors } from "@/lib/paths";
import { EMPTY_SUMMARY, type EnvSummary, isEnvSummary, LOCAL_DEFAULTS } from "./env-vars";
import { Runtime } from "@/lib/runtime";
import { CliPackage } from "@/lib/upgrade";

const LOCAL_SERVER_IMAGE_NAME = "ghcr.io/zitadel/nextgen";
const DEFAULT_LOCAL_SERVER_IMAGE = `${LOCAL_SERVER_IMAGE_NAME}:latest`;
export const DEFAULT_LOCAL_SERVER_PORT = 8080;
export const DEFAULT_LOCAL_SERVER_URL = "http://127.0.0.1:8080";
export const LOCAL_RUNTIME_DIR = ".zitadel/local";
export const LOCAL_DATA_DIR = ".zitadel/local/nextgen-data";
export const LOCAL_RUNTIME_FILE = ".zitadel/local/runtime.json";
const LOCAL_SERVER_LOG_FILE = ".zitadel/local/server.log";
const LOCAL_CONTAINER_PASSWD_FILE = ".zitadel/local/container-passwd";
const LOCAL_CONTAINER_GROUP_FILE = ".zitadel/local/container-group";
export const CONTAINER_DATA_DIR = "/var/lib/zitadel/nextgen-data";
export const CONTAINER_HTTP_PORT = 8080;

/**
 * The well-known id of a deployment's platform project (`domain.PlatformProjectID`,
 * `internal/domain/project.go`). A CLI-managed local server bootstraps it, which
 * is what gives the developer a team to own their projects with.
 */
export const PLATFORM_PROJECT_ID = "proj_platform";

/**
 * The platform project's browser-safe key, read from the console runtime
 * document, or `undefined` when the server does not host the platform project.
 * The document sits outside the API, so the generated client does not cover
 * it; it publishes the deployment's default project, which the platform
 * bootstrap pins to {@link PLATFORM_PROJECT_ID}. Fail closed: an unreadable,
 * absent or hanging document reads as not hosted.
 */
export async function readPlatformRuntime(
  serverUrl: string,
  timeoutMs = 1500,
  fetcher: typeof fetch = fetch,
): Promise<{ publishable_key: string } | undefined> {
  try {
    const res = await fetcher(new URL("/console/runtime.json", serverUrl), {
      headers: { "user-agent": Runtime.current().userAgent() },
      signal: AbortSignal.timeout(timeoutMs),
    });
    if (!res.ok) {
      // Read to the end rather than left unread: an unread body keeps the abort timer
      // tied to a live stream, and its abort then lands where nothing handles it.
      await res.arrayBuffer();
      return undefined;
    }
    const doc = (await res.json()) as { console_project_id?: unknown; publishable_key?: unknown };
    if (doc.console_project_id === PLATFORM_PROJECT_ID && typeof doc.publishable_key === "string") {
      return { publishable_key: doc.publishable_key };
    } else {
      return undefined;
    }
  } catch {
    return undefined;
  }
}

/** The local runtimes `--runtime` names, and what a runtime record may hold. */
export const RUNTIME_BACKENDS = ["binary", "docker"] as const;

export type RuntimeBackend = (typeof RUNTIME_BACKENDS)[number];

/**
 * Decides which backend (`binary` or `docker`) a command works with. The first
 * rule that applies wins:
 *
 * 1. The backend asked for with `--runtime`.
 * 2. The backend the project's existing server already uses, so a later command
 *    keeps talking to the server that is running instead of switching.
 * 3. Docker, when an image was named, either with `--image` or through the
 *    environment, since an image only means something to Docker.
 * 4. Otherwise the npm-distributed server binary.
 *
 * `start` has no existing server to defer to, so it leaves `existingRuntime` out
 * and skips the second rule. `doctor` passes it.
 *
 * @param input.runtime The raw `--runtime` flag value. Anything other than
 * `"binary"` or `"docker"` (including `undefined`) means "not given".
 * @param input.image The `--image` flag value.
 * @param input.envImage The image named by the environment, if any.
 * @param input.existingRuntime The recorded runtime of the project's server.
 * @returns The backend to use.
 */
export function resolveRuntimeBackend(input: {
  runtime: unknown;
  image: string | undefined;
  envImage: string | undefined;
  existingRuntime?: { backend: RuntimeBackend } | undefined;
}): RuntimeBackend {
  if (input.runtime === "binary" || input.runtime === "docker") {
    return input.runtime;
  }
  if (input.existingRuntime) {
    return input.existingRuntime.backend;
  }
  if (input.image || input.envImage) {
    return "docker";
  }
  return "binary";
}

type RuntimeMetadataBase = {
  schema_version: 1;
  backend: RuntimeBackend;
  port: number;
  server_url: string;
  data_dir: string;
  created_at: string;
  cli_version: string;
  /** Absent on runtime files written before the env summary existed. */
  env?: EnvSummary;
};

export type BinaryRuntimeMetadata = RuntimeMetadataBase & {
  backend: "binary";
  pid: number;
  command: string;
  log_path: string;
  server_package: string;
  server_version: string;
};

export type DockerRuntimeMetadata = RuntimeMetadataBase & {
  backend: "docker";
  container_name: string;
  container_id: string;
  image: string;
};

export type RuntimeMetadata = BinaryRuntimeMetadata | DockerRuntimeMetadata;

type LocalRuntimePaths = {
  runtimeDir: string;
  dataDir: string;
  runtimeFile: string;
  logFile: string;
  containerPasswdFile: string;
  containerGroupFile: string;
};

export type WritablePathProbe = {
  targetPath: string;
  checkedPath: string;
};

export type ContainerIdentity = {
  uid: number;
  gid: number;
  passwdFile: string;
  groupFile: string;
};

export function localRuntimePaths(cwd: string): LocalRuntimePaths {
  return {
    runtimeDir: join(cwd, LOCAL_RUNTIME_DIR),
    dataDir: join(cwd, LOCAL_DATA_DIR),
    runtimeFile: join(cwd, LOCAL_RUNTIME_FILE),
    logFile: join(cwd, LOCAL_SERVER_LOG_FILE),
    containerPasswdFile: join(cwd, LOCAL_CONTAINER_PASSWD_FILE),
    containerGroupFile: join(cwd, LOCAL_CONTAINER_GROUP_FILE),
  };
}

/**
 * The name of the Docker container that serves a project. It is a hash of the project's real
 * path, so every spelling of one folder (a link to it, `/tmp` and `/private/tmp` on macOS) names
 * the same container. A folder that does not exist yet is hashed from its nearest existing
 * ancestor's real path.
 *
 * @param cwd - The project folder, in any spelling.
 * @returns The container name.
 */
export function localContainerName(cwd: string): string {
  const path = resolve(cwd);
  const realPath =
    ancestors(path)
      .map((current) => {
        try {
          return join(realpathSync.native(current), relative(current, path));
        } catch {
          return undefined;
        }
      })
      .find((resolved) => {
        return resolved !== undefined;
      }) ?? path;
  const hash = createHash("sha256").update(realPath).digest("hex").slice(0, 12);
  return `zitadel-server-${hash}`;
}

/**
 * Every name a local server's container for a project may have: the one this CLI gives it, and
 * the one an older CLI gave it, a hash of the path as spelled rather than its real path.
 *
 * @param cwd - The project folder.
 * @returns The container names.
 */
function containerNamesFor(cwd: string): string[] {
  const legacy = createHash("sha256").update(resolve(cwd)).digest("hex").slice(0, 12);
  return [localContainerName(cwd), `zitadel-server-${legacy}`];
}

export function localServerUrl(port: number): string {
  return `http://127.0.0.1:${port}`;
}

export function defaultLocalServerImageForCliVersion(cliVersion: string): string {
  const normalized = cliVersion.trim().replace(/^v/, "");
  if (CliPackage.isTrain(normalized)) {
    return `${LOCAL_SERVER_IMAGE_NAME}:${normalized}`;
  }
  return DEFAULT_LOCAL_SERVER_IMAGE;
}

/**
 * Creates the server's data directory, owner-only, and ignores the runtime directory in git.
 *
 * @param folder - The folder the server runs from.
 * @returns Where the server keeps its state.
 * @throws When the data directory cannot be created.
 */
export async function ensureLocalState(folder: Folder): Promise<LocalRuntimePaths> {
  const paths = localRuntimePaths(folder.rootDir);
  await folder.mkdir(LOCAL_DATA_DIR, { private: true });
  await appendGitignoreEntry(folder, `${LOCAL_RUNTIME_DIR}/`);
  return paths;
}

/**
 * Checks that the server's data directory can be created, by checking that the closest
 * directory above it that exists can be written to.
 *
 * @param cwd - The directory the server runs from.
 * @returns The directory the state goes in and the directory that was checked.
 * @throws When that directory cannot be written, or something that is not a directory is in the way.
 */
export async function assertLocalStateWritable(cwd: string): Promise<WritablePathProbe> {
  const paths = localRuntimePaths(cwd);
  const checkedPath = await nearestExistingDirectory(paths.dataDir);
  await Folder.of(checkedPath).assertWritable(".");
  return { targetPath: paths.dataDir, checkedPath };
}

/**
 * Writes the passwd and group files that give a container the caller's user and group. They
 * are written as shared files, never through a link, so a link a repository planted under their
 * fixed names cannot make the CLI overwrite another file, such as `.env.local`.
 *
 * @param folder - The folder the server runs from.
 * @param user - The user and group ids to give the container.
 * @returns The identity and the files that hold it, or `undefined` for root or an unknown user.
 * @throws When the files cannot be written.
 */
export async function ensureContainerIdentity(
  folder: Folder,
  user: { uid?: number; gid?: number },
): Promise<ContainerIdentity | undefined> {
  if (user.uid === undefined || user.uid <= 0) {
    return undefined;
  }
  const gid = user.gid ?? user.uid;
  const paths = localRuntimePaths(folder.rootDir);
  await folder.mkdir(LOCAL_RUNTIME_DIR, { private: true });
  await folder.writeText(
    LOCAL_CONTAINER_PASSWD_FILE,
    [
      "root:x:0:0:root:/root:/bin/sh",
      "nonroot:x:65532:65532:nonroot:/nonexistent:/usr/sbin/nologin",
      `zitadel-local:x:${String(user.uid)}:${String(gid)}:Zitadel local user:/tmp:/usr/sbin/nologin`,
      "",
    ].join("\n"),
    { shared: true },
  );
  await folder.writeText(
    LOCAL_CONTAINER_GROUP_FILE,
    ["root:x:0:", "nonroot:x:65532:", `zitadel-local:x:${String(gid)}:`, ""].join("\n"),
    { shared: true },
  );
  return {
    uid: user.uid,
    gid,
    passwdFile: paths.containerPasswdFile,
    groupFile: paths.containerGroupFile,
  };
}

/**
 * The nearest directory, from `cwd` upward, that holds `file`, or `undefined`
 * when none does. `zitadel start` keeps its state in the directory it ran in,
 * and an app created inside that directory reads it from there. Only readers
 * walk up: commands that write or remove local state act on `cwd` alone.
 *
 * The walk ends at `stopAt`, the home directory by default, and skips a file
 * another user owns: local state names a server to talk to and a credential to
 * sign in with, so it is only taken from somewhere the developer put it.
 */
export async function findUpward(
  cwd: string,
  file: string,
  stopAt: string = homedir(),
): Promise<string | undefined> {
  for (const dir of ancestors(cwd, stopAt)) {
    if (await isOwnFile(join(dir, file))) {
      return dir;
    }
  }
  return undefined;
}

/**
 * Whether a file exists and belongs to the current user.
 *
 * `File.stat` answers `undefined` both for a missing path and for one it cannot look at. Only a
 * missing path means "not here": local state that exists but cannot be read is still the nearest
 * one, and walking past it would pick a parent's server or credential instead.
 *
 * @param path - The file's absolute path.
 * @returns `true` when the file is there and is the caller's own.
 * @throws A {@link LocalServerError} when the file cannot be looked at for a reason other than being missing.
 */
async function isOwnFile(path: string): Promise<boolean> {
  const entry = await File.of(path).stat();
  if (entry === undefined) {
    await refuseUnreadable(path);
    return false;
  }
  // Windows reports no uid; existence is all there is to check.
  return process.getuid === undefined || entry.uid === process.getuid();
}

/**
 * Refuses a path that exists but cannot be looked at, and lets a missing one pass.
 *
 * @param path - The file's absolute path.
 * @throws A {@link LocalServerError} `record-unreadable` when the path is not simply missing.
 */
async function refuseUnreadable(path: string): Promise<void> {
  try {
    await lstat(path);
  } catch (error) {
    if (isErrno(error, "ENOENT") || isErrno(error, "ENOTDIR")) {
      return;
    }
    throw new LocalServerError("record-unreadable", "E_VALIDATION", `${path} cannot be read`, {
      path,
      cause: errorMessage(error),
    });
  }
}

/**
 * The names a local server answers on: `start` records `localhost`, which is one of these.
 */
const LOCAL_SERVER_HOSTS: ReadonlySet<string> = new Set(["localhost", "127.0.0.1", "[::1]"]);

/**
 * Whether two URLs name the same local server. `localhost`, `127.0.0.1` and `[::1]` are one host
 * here: `start` records `localhost`, and a developer may pass `--server http://127.0.0.1:8080` for
 * the same process. Any other loopback address, such as `127.0.0.2`, is another listener, which a
 * local admin's password must never be sent to.
 *
 * @param a - One URL.
 * @param b - The other URL.
 * @returns Whether both name the same host, protocol and port.
 */
export function sameLocalServer(a: string, b: string): boolean {
  try {
    const [left, right] = [new URL(a), new URL(b)];
    const sameHost =
      left.hostname === right.hostname ||
      (LOCAL_SERVER_HOSTS.has(left.hostname) && LOCAL_SERVER_HOSTS.has(right.hostname));
    return sameHost && left.protocol === right.protocol && left.port === right.port;
  } catch {
    return false;
  }
}

/**
 * How the server at `serverUrl` reaches this machine's loopback, judged by the
 * nearest runtime record: `allowed` when that record's process server got the
 * loopback allow list, `container` when it runs in Docker (its localhost is
 * the container), `unknown` for any other server or an unreadable record.
 */
export async function loopbackReach(
  cwd: string,
  serverUrl: string,
): Promise<"allowed" | "container" | "unknown"> {
  const nearest = await readNearestRuntimeMetadata(cwd).catch(() => {
    return undefined;
  });
  if (!nearest || !sameLocalServer(nearest.runtime.server_url, serverUrl)) {
    return "unknown";
  }
  if (nearest.runtime.backend === "docker") {
    return "container";
  }
  const injectsEveryDefault = Object.keys(LOCAL_DEFAULTS).every((name) => {
    return nearest.runtime.env?.injected.includes(name);
  });
  if (injectsEveryDefault) {
    return "allowed";
  } else {
    return "unknown";
  }
}

/** Runtime metadata of the server started in `cwd` or the nearest parent with one. */
export async function readNearestRuntimeMetadata(
  cwd: string,
): Promise<{ dir: string; runtime: RuntimeMetadata } | undefined> {
  const dir = await findUpward(cwd, LOCAL_RUNTIME_FILE);
  if (!dir) {
    return undefined;
  }
  const runtime = await readRuntimeMetadata(Folder.of(dir));
  if (runtime) {
    return { dir, runtime };
  } else {
    return undefined;
  }
}

/**
 * The runtime record when it can be read, `undefined` when it is missing or
 * malformed. For commands that only want a hint from it (the port a directory
 * had) before they report a malformed record themselves, with the fix.
 */
export async function peekRuntimeMetadata(folder: Folder): Promise<RuntimeMetadata | undefined> {
  try {
    return await readRuntimeMetadata(folder);
  } catch {
    return undefined;
  }
}

/**
 * Reads the record of the server started in a directory.
 *
 * @param folder - The folder the server was started in.
 * @returns The record, or `undefined` when there is none.
 * @throws When the record cannot be read or is malformed.
 */
export async function readRuntimeMetadata(folder: Folder): Promise<RuntimeMetadata | undefined> {
  const raw = await folder.readIfExists(LOCAL_RUNTIME_FILE);
  if (raw === undefined) {
    return undefined;
  }

  const parsed = parseJsonObject(raw, LOCAL_RUNTIME_FILE);
  return normalizeRuntimeMetadata(parsed, folder.rootDir);
}

/**
 * Writes the record of the server started in a folder, owner-only.
 *
 * @param folder - The folder the server was started in.
 * @param metadata - The record to write.
 * @throws When the record cannot be written.
 */
export async function writeRuntimeMetadata(
  folder: Folder,
  metadata: RuntimeMetadata,
): Promise<void> {
  await folder.mkdir(LOCAL_RUNTIME_DIR, { private: true });
  await folder.writeText(LOCAL_RUNTIME_FILE, `${JSON.stringify(metadata, null, 2)}\n`, {
    sensitive: true,
  });
}

/**
 * Removes the record of the server started in a folder, when there is one.
 *
 * @param folder - The folder the server was started in.
 */
export async function removeRuntimeMetadata(folder: Folder): Promise<void> {
  await folder.remove(LOCAL_RUNTIME_FILE, { force: true });
}

/**
 * Removes the server's data directory, when there is one.
 *
 * @param folder - The folder the server was started in.
 */
export async function removeLocalData(folder: Folder): Promise<void> {
  await folder.remove(LOCAL_DATA_DIR, { recursive: true, force: true });
}

/**
 * Whether the server at `serverUrl` is ready: `/readyz` answers once the
 * server's database does, so a server that started but cannot reach its
 * database is not healthy.
 */
export async function checkLocalServerHealth(
  serverUrl: string,
  timeoutMs = 1500,
  fetcher: typeof fetch = fetch,
): Promise<boolean> {
  try {
    const readyUrl = new URL("/readyz", serverUrl);
    const response = await fetcher(readyUrl, {
      headers: { "user-agent": Runtime.current().userAgent() },
      signal: AbortSignal.timeout(timeoutMs),
    });
    // Only the status is wanted; the body is read to the end so the abort timer has
    // no stream left to abort.
    await response.arrayBuffer();
    return response.ok;
  } catch {
    return false;
  }
}

/**
 * The error for a directory with no running server of its own. With a
 * `serverUrl` there is a record whose server is not running, and `directory`
 * is the folder that holds the record (a parent, when `start` ran there);
 * without one there is no record in the directory or a parent. Nothing falls
 * back to another directory's server on its own: a server another folder
 * started is only named, as `running`, so the reader can choose it.
 *
 * @param found - What was found instead of a running server.
 * @param found.serverUrl - The address the record names, when there is a record.
 * @param found.directory - The folder that holds the record.
 * @param found.running - A server another folder started that answers, when there is no record.
 * @returns The error.
 */
export function localServerNotRunning(
  found: Readonly<{
    serverUrl?: string;
    directory?: string;
    running?: Readonly<{ directory: string; server_url: string }>;
  }> = {},
): LocalServerError {
  const { serverUrl, directory, running } = found;
  if (serverUrl) {
    return new LocalServerError(
      "not-responding",
      "E_LOCAL_SERVER_NOT_RUNNING",
      "Local Zitadel server is not running",
      { server_url: serverUrl, directory },
    );
  } else {
    return new LocalServerError(
      "not-running",
      "E_LOCAL_SERVER_NOT_RUNNING",
      "Local Zitadel server is not running",
      {
        server_url: serverUrl,
        ...(running && {
          running_directory: running.directory,
          running_url: running.server_url,
        }),
      },
    );
  }
}

/**
 * Adds a line to the directory's `.gitignore` unless it is already there.
 *
 * @param folder - The folder that holds the `.gitignore`.
 * @param entry - The line to add.
 */
async function appendGitignoreEntry(folder: Folder, entry: string): Promise<void> {
  const existing = (await folder.readIfExists(".gitignore")) ?? "";

  const lines = existing.split(/\r?\n/).map((line) => {
    return line.trim();
  });
  if (lines.includes(entry)) {
    return;
  }
  if (existing.length === 0 || existing.endsWith("\n")) {
    await folder.writeText(".gitignore", `${existing}${entry}\n`);
  } else {
    await folder.writeText(".gitignore", `${existing}\n${entry}\n`);
  }
}

/**
 * A runtime record as the CLI uses it, checked field by field. A binary server's log is
 * the directory's own `.zitadel/local/server.log`, never the path the record holds.
 *
 * Its data directory is the directory's own, or the one the record holds when that is the
 * `.zitadel/local/nextgen-data` of a project folder that no longer exists, as a project that was
 * moved leaves it. The data directory is what a server's identity is checked against before it
 * is stopped, so a record committed to a repository cannot name another project that exists.
 *
 * A container is the one named for the directory, by this CLI or an older one, or for the moved
 * project the data directory names; `stop` and `reset` stop and remove it, so a record cannot
 * name another project's container either. A pid of 1 or less is malformed: signalling the group
 * of pid 1 reaches every process. The server's address is `localhost` on the recorded port, as
 * `start` records it, never the host the record names: the console and `setup` send the local
 * admin's password there.
 *
 * @param input - The record as parsed from the file.
 * @param directory - The directory the record was read from.
 * @returns The record.
 * @throws {LocalServerError} `record-malformed` when a field is missing or has the wrong type,
 *   or a binary record's pid is 1 or less.
 */
async function normalizeRuntimeMetadata(
  input: Record<string, unknown>,
  directory: string,
): Promise<RuntimeMetadata> {
  if (
    input.schema_version !== 1 ||
    typeof input.port !== "number" ||
    !isValidPort(input.port) ||
    typeof input.server_url !== "string" ||
    !isValidServerUrl(input.server_url, input.port) ||
    (input.data_dir !== undefined && typeof input.data_dir !== "string") ||
    typeof input.created_at !== "string" ||
    typeof input.cli_version !== "string"
  ) {
    throw malformedRuntime(input, directory);
  }

  const backend = [input.backend, "docker"].find((value) => {
    return value !== undefined;
  });
  const env = (isEnvSummary(input.env) && input.env) || undefined;
  const ownDataDir = localRuntimePaths(directory).dataDir;
  const suffix = `${sep}${normalize(LOCAL_DATA_DIR)}`;
  const recordedDataDir =
    typeof input.data_dir === "string" ? normalize(input.data_dir) : ownDataDir;
  const movedFrom =
    isAbsolute(recordedDataDir) && recordedDataDir.endsWith(suffix)
      ? recordedDataDir.slice(0, -suffix.length)
      : undefined;
  const moved =
    movedFrom !== undefined &&
    recordedDataDir !== ownDataDir &&
    (await File.of(movedFrom).stat()) === undefined;
  const base = {
    schema_version: 1 as const,
    port: input.port,
    server_url: localServerUrl(input.port),
    data_dir: moved ? recordedDataDir : ownDataDir,
    created_at: input.created_at,
    cli_version: input.cli_version,
    env,
  };

  if (backend === "binary") {
    if (
      typeof input.pid !== "number" ||
      !Number.isInteger(input.pid) ||
      input.pid <= 1 ||
      typeof input.command !== "string" ||
      typeof input.log_path !== "string" ||
      typeof input.server_package !== "string" ||
      typeof input.server_version !== "string"
    ) {
      throw malformedRuntime(input, directory);
    }
    return {
      ...base,
      backend: "binary",
      pid: input.pid,
      command: input.command,
      log_path: localRuntimePaths(directory).logFile,
      server_package: input.server_package,
      server_version: input.server_version,
    };
  }

  if (
    backend !== "docker" ||
    (input.container_name !== undefined && typeof input.container_name !== "string") ||
    typeof input.container_id !== "string" ||
    typeof input.image !== "string"
  ) {
    throw malformedRuntime(input, directory);
  }
  return {
    ...base,
    backend: "docker",
    container_name:
      typeof input.container_name === "string" &&
      [
        ...containerNamesFor(directory),
        ...(moved && movedFrom !== undefined ? containerNamesFor(movedFrom) : []),
      ].includes(input.container_name)
        ? input.container_name
        : localContainerName(directory),
    container_id: input.container_id,
    image: input.image,
  };
}

/**
 * The closest directory at or above a path that exists.
 *
 * @param path - The absolute path to start from.
 * @returns The directory.
 * @throws When the closest entry that exists is not a directory, or no directory exists above the path.
 */
async function nearestExistingDirectory(path: string): Promise<string> {
  for (const current of ancestors(path)) {
    const info = await File.of(current).stat();
    if (info === undefined) {
      continue;
    }
    if (!info.isDirectory) {
      throw new Error(`${current} exists but is not a directory`);
    }
    return current;
  }
  throw new Error(`${path} has no existing directory above it`);
}

export function runtimeSummary(metadata: RuntimeMetadata | undefined): Record<string, unknown> {
  if (!metadata) {
    return { configured: false };
  }
  const base = {
    configured: true,
    backend: metadata.backend,
    port: metadata.port,
    server_url: metadata.server_url,
    data_dir: metadata.data_dir,
    created_at: metadata.created_at,
    env: metadata.env ?? EMPTY_SUMMARY,
  };
  if (metadata.backend === "binary") {
    return {
      ...base,
      pid: metadata.pid,
      command: metadata.command,
      log_path: metadata.log_path,
      server_package: metadata.server_package,
      server_version: metadata.server_version,
    };
  }
  return {
    ...base,
    container_name: metadata.container_name,
    container_id: metadata.container_id,
    image: metadata.image,
  };
}

function isValidPort(value: number): boolean {
  return Number.isInteger(value) && value >= 1 && value <= 65_535;
}

function isValidServerUrl(value: string, port: number): boolean {
  try {
    const url = new URL(value);
    return (
      (url.protocol === "http:" || url.protocol === "https:") &&
      url.hostname.length > 0 &&
      explicitUrlPort(value) === port
    );
  } catch {
    return false;
  }
}

function explicitUrlPort(value: string): number | undefined {
  const match = value.match(/^[a-z][a-z\d+\-.]*:\/\/(?:\[[^\]]+\]|[^/?#:]+):(\d+)(?:[/?#]|$)/i);
  if (!match) {
    return undefined;
  }
  const port = Number(match[1]);
  if (isValidPort(port)) {
    return port;
  } else {
    return undefined;
  }
}

function malformedRuntime(input: Record<string, unknown>, directory: string): LocalServerError {
  return new LocalServerError(
    "record-malformed",
    "E_VALIDATION",
    `${LOCAL_RUNTIME_FILE} is malformed`,
    { ...input, directory },
  );
}

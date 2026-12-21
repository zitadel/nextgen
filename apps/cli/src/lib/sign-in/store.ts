import { dirname, join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

import { isErrno } from "@/lib/errno";
import { sameLocalServer } from "@/lib/host";
import { File, Folder } from "@/lib/folder";

/** A person's sign-in at one server, as `zitadel login` stores it. */
export type StoredSignIn = Readonly<{
  issuer: string;
  client_id: string;
  /** The API the tokens are for: the `resource` and the token's audience. */
  resource: string;
  token_endpoint: string;
  revocation_endpoint?: string;
  access_token: string;
  /** ISO 8601. */
  access_token_expires_at: string;
  refresh_token?: string;
  /** The scopes the person granted on the consent step. */
  scopes: readonly string[];
  user_id: string;
  /** ISO 8601. */
  signed_in_at: string;
}>;

type CredentialsFile = {
  version: 1;
  /** Keyed by server origin. */
  servers: Record<string, StoredSignIn>;
};

/**
 * How old the lock beside the sign-ins may grow before another run takes it
 * over. A run holds it for one refresh, which gives up sooner, so an older
 * lock was left by a run that died holding it.
 */
export const STALE_LOCK_MS = 30_000;

/**
 * The sign-ins of one person on one machine: one file in the CLI's config
 * directory, never in a project tree, so no commit can carry it. The file and
 * its directory are the owner's alone (`0600`, `0700`).
 */
export class SignInStore {
  private readonly path: string;

  constructor(path: string) {
    this.path = path;
  }

  /**
   * Where the sign-ins are kept.
   *
   * @returns The file's path.
   */
  get location(): string {
    return this.path;
  }

  /**
   * The sign-in stored for `server`, if any. A local server answers to
   * `localhost`, `127.0.0.1` and `[::1]` alike, so a sign-in kept under one
   * of them is the sign-in for the others on the same port too, as
   * `LocalRuntime.addressFor` sends the request to the same server whichever
   * is named. Any other server is found by its exact origin.
   *
   * @param server - The server's URL.
   * @returns The sign-in, or undefined.
   */
  async read(server: string): Promise<StoredSignIn | undefined> {
    const { servers } = await this.load();
    return servers[keyOf(servers, server)];
  }

  /**
   * Stores `signIn` for `server`, replacing any earlier one.
   *
   * @param server - The server's URL.
   * @param signIn - What to keep.
   */
  async write(server: string, signIn: StoredSignIn): Promise<void> {
    const file = await this.load();
    file.servers[keyOf(file.servers, server)] = signIn;
    await this.save(file);
  }

  /**
   * Forgets the sign-in for `server`.
   *
   * @param server - The server's URL.
   * @returns What was stored, if anything was.
   */
  async remove(server: string): Promise<StoredSignIn | undefined> {
    const file = await this.load();
    const origin = keyOf(file.servers, server);
    const removed = file.servers[origin];
    if (removed === undefined) {
      return undefined;
    }
    delete file.servers[origin];
    if (Object.keys(file.servers).length === 0) {
      await File.of(this.path).remove({ force: true });
    } else {
      await this.save(file);
    }
    return removed;
  }

  /**
   * Runs `task` as the only run of the CLI that refreshes a sign-in, so no two
   * runs present one refresh token: the server answers a refresh token it
   * already replaced by ending the grant (ADR 082 §7). The lock is a file
   * beside the sign-ins, created exclusively; a run waits for it with a short
   * backoff until `signal` aborts, and takes over one older than
   * {@link STALE_LOCK_MS}.
   *
   * @param task - What to run alone.
   * @param signal - The run's signal.
   * @returns What `task` returns.
   */
  async alone<T>(task: () => Promise<T>, signal: AbortSignal): Promise<T> {
    const lock = `${this.path}.lock`;
    await Folder.create(dirname(this.path), { private: true });
    await this.acquire(lock, 10, signal);
    try {
      return await task();
    } finally {
      await File.of(lock).remove({ force: true });
    }
  }

  private async acquire(lock: string, backoff: number, signal: AbortSignal): Promise<void> {
    if (await createExclusive(lock)) {
      return;
    }
    signal.throwIfAborted();
    if (await isStale(lock)) {
      await clearStale(lock);
    }
    await sleep(backoff, undefined, { signal });
    await this.acquire(lock, Math.min(backoff * 2, 250), signal);
  }

  /**
   * Reads the stored sign-ins. A missing, empty or malformed file holds none.
   *
   * @returns What is stored.
   * @throws When the file cannot be read for any other reason.
   */
  private async load(): Promise<CredentialsFile> {
    try {
      const text = await File.of(this.path).readIfExists({ sensitive: true });
      const parsed = JSON.parse(text ?? "") as CredentialsFile;
      if (parsed?.version === 1 && typeof parsed.servers === "object" && parsed.servers !== null) {
        return parsed;
      }
    } catch (error) {
      if (!isErrno(error, "ENOENT") && !(error instanceof SyntaxError)) {
        throw error;
      }
    }
    return { version: 1, servers: {} };
  }

  /**
   * Writes beside the file and renames into place, so a concurrent reader sees
   * the old file or the new one, and `0600` from the first byte.
   *
   * @param file - What to store.
   * @throws When the folder or the file cannot be written.
   */
  private async save(file: CredentialsFile): Promise<void> {
    const folder = await Folder.create(dirname(this.path), { private: true });
    // Windows keeps no Unix modes, and opening a folder to set one fails there.
    // The folder is under %APPDATA%, which only its user can read already.
    if (process.platform !== "win32") {
      await folder.chmod(".", 0o700);
    }
    await File.of(this.path).writeText(`${JSON.stringify(file, null, 2)}\n`, {
      sensitive: true,
    });
  }
}

/**
 * The file the sign-ins are kept in, in the CLI's config directory.
 *
 * @param configDir - The CLI's config directory.
 * @returns The path.
 */
export function signInsPath(configDir: string): string {
  return join(configDir, "credentials.json");
}

/**
 * Removes a lock its run left behind. Two runs that both found it stale must
 * not both remove it, or the second removes the lock the first took
 * meanwhile, so removing it is exclusive too (a second file, created the same
 * way), and its age is read again once that is held.
 */
async function clearStale(lock: string): Promise<void> {
  const guard = `${lock}.clearing`;
  if (!(await createExclusive(guard))) {
    // A run that died clearing it left its guard, which goes stale the same way.
    if (await isStale(guard)) {
      await File.of(guard).remove({ force: true });
    }
    return;
  }
  try {
    if (await isStale(lock)) {
      await File.of(lock).remove({ force: true });
    }
  } finally {
    await File.of(guard).remove({ force: true });
  }
}

/**
 * Creates `path` unless it exists, which only one run can do: the file is created exclusively.
 *
 * @param path - The file to create.
 * @returns Whether this run created it.
 * @throws When the file cannot be created for a reason other than being there already.
 */
async function createExclusive(path: string): Promise<boolean> {
  try {
    await File.of(path).writeText("", { exclusive: true, sensitive: true });
    return true;
  } catch (error) {
    if (isErrno(error, "EEXIST")) {
      return false;
    }
    throw error;
  }
}

/**
 * Whether `path` is older than {@link STALE_LOCK_MS}; not once it is gone.
 *
 * @param path - The lock or guard file.
 * @returns `true` when the file is there and has not been touched for {@link STALE_LOCK_MS}.
 */
async function isStale(path: string): Promise<boolean> {
  try {
    const entry = await File.of(path).stat();
    return entry !== undefined && Date.now() - entry.mtimeMs > STALE_LOCK_MS;
  } catch {
    return false;
  }
}

/**
 * The key `server`'s sign-in is kept under: its origin, or, for a local
 * server, the spelling of it (`localhost`, `127.0.0.1`, `[::1]`) a sign-in is
 * already kept under, so reading, refreshing and forgetting it all reach the
 * one entry whichever spelling the run names.
 *
 * @param servers - The sign-ins kept, by origin.
 * @param server - The server's URL.
 * @returns The key.
 */
function keyOf(servers: Readonly<Record<string, unknown>>, server: string): string {
  const origin = new URL(server).origin;
  if (Object.hasOwn(servers, origin)) {
    return origin;
  }
  return (
    Object.keys(servers).find((stored) => {
      return sameLocalServer(stored, origin);
    }) ?? origin
  );
}

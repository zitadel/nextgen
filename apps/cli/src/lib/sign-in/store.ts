import { dirname, join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

import { isErrno } from "@/lib/errno";
import { Folder } from "@/lib/folder";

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
   * The sign-in stored for `server`, if any.
   *
   * @param server - The server's URL.
   * @returns The sign-in, or undefined.
   */
  async read(server: string): Promise<StoredSignIn | undefined> {
    return (await this.load()).servers[new URL(server).origin];
  }

  /**
   * Stores `signIn` for `server`, replacing any earlier one.
   *
   * @param server - The server's URL.
   * @param signIn - What to keep.
   */
  async write(server: string, signIn: StoredSignIn): Promise<void> {
    const file = await this.load();
    file.servers[new URL(server).origin] = signIn;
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
    const origin = new URL(server).origin;
    const removed = file.servers[origin];
    if (removed === undefined) {
      return undefined;
    }
    delete file.servers[origin];
    if (Object.keys(file.servers).length === 0) {
      await Folder.file(this.path).remove({ force: true });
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
      await Folder.file(lock).remove({ force: true });
    }
  }

  /**
   * Takes the lock, waiting for it with a growing pause until the run is aborted.
   *
   * @param lock - The lock file.
   * @param backoff - How long to pause before the next try, in milliseconds.
   * @param signal - The run's signal.
   * @throws When the signal aborts while waiting.
   */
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
      const text = await Folder.file(this.path).readIfExists({ credential: true });
      const parsed = JSON.parse(text ?? "") as CredentialsFile;
      if (parsed?.version === 1 && typeof parsed.servers === "object" && parsed.servers !== null) {
        return parsed;
      }
    } catch (error) {
      if (!(error instanceof SyntaxError)) {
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
    await Folder.file(this.path).writeText(`${JSON.stringify(file, null, 2)}\n`, {
      mode: 0o600,
      atomic: true,
      credential: true,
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
      await Folder.file(guard).remove({ force: true });
    }
    return;
  }
  try {
    if (await isStale(lock)) {
      await Folder.file(lock).remove({ force: true });
    }
  } finally {
    await Folder.file(guard).remove({ force: true });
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
    await Folder.file(path).writeText("", { mode: 0o600, exclusive: true, credential: true });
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
    const entry = await Folder.file(path).stat();
    return entry !== undefined && Date.now() - entry.mtimeMs > STALE_LOCK_MS;
  } catch {
    return false;
  }
}

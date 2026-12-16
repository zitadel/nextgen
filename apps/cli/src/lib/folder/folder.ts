import { FolderError } from "./errors";
import { randomUUID } from "node:crypto";
import { constants, type Stats } from "node:fs";
import {
  access,
  chmod,
  copyFile,
  cp,
  link,
  lstat,
  mkdir,
  open,
  readdir,
  readlink,
  realpath,
  rename,
  rm,
  rmdir,
  stat,
} from "node:fs/promises";
import { basename, dirname, isAbsolute, join, relative, resolve, sep } from "node:path";
import { buffer } from "node:stream/consumers";

import { isErrno } from "@/lib/errno";

/** What {@link Folder.stat} reports about an entry. */
export type FolderEntry = Readonly<{
  /**
   * Whether the entry is a folder.
   */
  isDirectory: boolean;
  /**
   * Whether the entry is a regular file.
   */
  isFile: boolean;
  /**
   * Whether the entry is a link. A link that points inside the folder is described by what it
   * points to. A link that points outside the folder is described by the link itself, so it is
   * neither a file nor a folder.
   */
  isLink: boolean;
  /**
   * The permission bits, without the file-type bits.
   */
  mode: number;
  /**
   * When the entry was last modified, in milliseconds since the epoch.
   */
  mtimeMs: number;
  /**
   * The user id that owns the entry.
   */
  uid: number;
}>;

/**
 * The mode a sensitive file is written with: readable and writable by its owner only.
 */
const SENSITIVE_MODE = 0o600;

/**
 * The mode a shared file is written with: readable by other users and by a container.
 */
const SHARED_MODE = 0o644;

/**
 * How a file is written. A sensitive or shared write is replaced atomically, never written
 * through a link, and has the mode its flag names, so it takes no `mode` of its own.
 */
export type WriteOptions = Readonly<{
  /**
   * Whether an existing file is refused with `EEXIST` instead of replaced.
   */
  exclusive?: boolean;
}> &
  (
    | Readonly<{
        /**
         * A secret the CLI writes: mode 0600, replaced atomically, never read or written through
         * a link.
         */
        sensitive: true;
        shared?: never;
        mode?: never;
      }>
    | Readonly<{
        /**
         * A file meant to be read by other users or a container: mode 0644, replaced atomically,
         * never written through a link.
         */
        shared: true;
        sensitive?: never;
        mode?: never;
      }>
    | Readonly<{
        sensitive?: false;
        shared?: false;
        /**
         * The mode of the file this writes, less the umask. A file already there keeps its own
         * mode when none is given.
         */
        mode?: number;
      }>
  );

/**
 * Opens a file for reading without waiting: a named pipe opened for reading otherwise blocks
 * until something writes to it.
 */
const READ_NOW = constants.O_RDONLY | (constants.O_NONBLOCK ?? 0);

/**
 * Opens a file for reading as {@link READ_NOW} does, without following a final link.
 */
const READ_NOW_NO_FOLLOW = READ_NOW | (constants.O_NOFOLLOW ?? 0);

/**
 * How many links in a row a path may lead through before it counts as a loop, as the kernel
 * counts them (`MAXSYMLINKS` on Linux is 40).
 */
const MAX_LINKS = 40;

/**
 * Whether an error means the path is missing. A missing path is not a refusal.
 *
 * @param error - The error a call threw.
 * @returns True when the error says the path does not exist.
 */
function isMissing(error: unknown): boolean {
  return isErrno(error, "ENOENT") || isErrno(error, "ENOTDIR");
}

/**
 * Names a link loop the kernel refused, so no raw `ELOOP` reaches the user.
 *
 * @param path - The path whose links go round in a loop.
 * @param error - The error the kernel gave.
 * @returns A refusal that names the path, when `error` is `ELOOP`, or `error` as it is.
 */
function namedLoop(path: string, error: unknown): unknown {
  if (!isErrno(error, "ELOOP")) {
    return error;
  }
  return Object.assign(
    new Error(
      `${path} leads through links that go round in a loop. Replace one of the links with a real folder or file`,
    ),
    { code: "ELOOP" },
  );
}

/**
 * Reads a regular file whole.
 *
 * @param target - The file's absolute path.
 * @param flags - How to open it: whether a final link is followed.
 * @param maxBytes - The largest file it reads, checked on the file it opened.
 * @returns The file's bytes.
 * @throws `EISDIR` when it is a folder, `ENOTFILE` when it is not a regular file, and `EFBIG`
 *   when it is larger than `maxBytes`.
 */
async function readRegular(
  target: string,
  flags: number,
  maxBytes = Number.POSITIVE_INFINITY,
): Promise<Buffer> {
  // The flags never create the file. The private mode only says so to static analysis, which
  // otherwise takes an open without one as creating a world-readable file.
  const handle = await open(target, flags, 0o600);
  try {
    const stats = await handle.stat();
    refuseNonFile(target, stats, "reads");
    const tooLarge = Object.assign(
      new Error(`${target} is larger than ${String(maxBytes)} bytes`),
      { code: "EFBIG" },
    );
    if (stats.size > maxBytes) {
      throw tooLarge;
    }
    if (maxBytes === Number.POSITIVE_INFINITY) {
      return await handle.readFile();
    }
    // The size is checked again on what is read: a file can grow after `stat`, and one under
    // `/proc` reports a size of 0 whatever it holds.
    const read = await buffer(
      handle.createReadStream({ start: 0, end: maxBytes, autoClose: false }),
    );
    if (read.length > maxBytes) {
      throw tooLarge;
    }
    return read;
  } finally {
    await handle.close();
  }
}

/**
 * Refuses an entry that is not a regular file, before the CLI reads or writes it.
 *
 * @param path - The entry's absolute path, named in the error.
 * @param stats - The entry's stats.
 * @param verb - What the CLI does to it, `reads` or `writes`, named in the error.
 * @throws `EISDIR` when it is a folder, and `ENOTFILE` when it is anything else that is not a
 *   regular file, such as a named pipe or a device.
 */
function refuseNonFile(path: string, stats: Stats, verb: "reads" | "writes"): void {
  if (stats.isDirectory()) {
    throw Object.assign(new Error(`${path} is a folder, not a file`), { code: "EISDIR" });
  }
  if (!stats.isFile()) {
    throw Object.assign(
      new Error(`${path} is not a regular file, and the CLI ${verb} only regular files`),
      { code: "ENOTFILE" },
    );
  }
}

/**
 * A file system confined to one folder. Every path is relative to that folder.
 *
 * Reads (`readIfExists`, `list`, `stat`) answer `undefined` when the path is missing, and
 * `stat` does so for a link loop too. A path that cannot be looked at, such as one in a folder
 * that may not be searched, throws. Every other method throws when the path is missing, except
 * `remove` with `force`.
 *
 * The folder itself may be reached through a link: the caller named it. A path inside the
 * folder is resolved with `realpath`, so every link on it is followed, and the result is
 * refused when it lies outside the folder. `AGENTS.md` linked to `CLAUDE.md` is followed; a
 * link to a file outside the project is not. A link that points to nothing yet is followed
 * as far as it goes, so a write creates what it names, at most {@link MAX_LINKS} links deep.
 *
 * The file-access policy this class and {@link File} implement (OWASP A01:2021 Broken Access
 * Control, Path Traversal). Three link modes cover every caller:
 *
 * - Within the folder, `Folder.of(dir)`: for a path built from data. Links are followed only
 *   while they stay inside the folder.
 * - Follow, {@link File.of}: for the user's own file, named by the user. Every link is
 *   followed, wherever it points.
 * - Reject, the `sensitive` and `shared` options: for a file the CLI writes that holds a secret
 *   or that others read. No link is followed, not even one that stays inside the folder.
 *
 * The rules, each with the weakness it answers:
 *
 * - P1 (CWE-22, CWE-23, CWE-36, CWE-73): a path built from data goes through a `Folder` and is
 *   refused with `EOUTSIDE` when it is absolute or climbs out with `..`, and with `ELINK` when a
 *   link on it leads outside the folder.
 * - P2 (CWE-59, CWE-61, CWE-62, CWE-65): a write never lands outside the project. A file with
 *   another name (a hard link) is not written in place: it is replaced through a temporary file
 *   that keeps its mode, so the other name keeps the old content. A file the CLI may not write
 *   is refused with `EACCES`. Every write replaces the file by a rename of a temporary file, so
 *   a reader never sees half of it. A `sensitive` or `shared` write needs only the folder to be
 *   writable, so a file made read-only in a folder the user owns is replaced: the folder is the
 *   user's, and so is the decision.
 * - P3 (CWE-59): a read of the user's own file follows every link, also one out of the project,
 *   through {@link File.of}.
 * - P4 (CWE-59, CWE-367, CWE-379, CWE-732): a `sensitive` file the CLI writes is never read,
 *   written or given a mode through a link. It is written to a temporary file in the same folder
 *   that has its mode, 0600, before it holds anything, then moved into place in one step. A
 *   `shared` file is written the same way with mode 0644.
 * - P5: a reader that tolerated an unreadable file keeps doing so, and a probe answers "absent"
 *   on `ELOOP` instead of throwing.
 * - P6 (CWE-755): no raw errno reaches the user. A link loop is refused with `ELOOP` and a
 *   message that names the path, and the command maps `ELINK`, `EOUTSIDE`, `EALIAS`, `ELOOP` and `EACCES`
 *   to an error with a hint.
 * - P7 (CWE-276): a private folder, such as `.zitadel`, is created with mode 0700.
 * - P8 (CWE-22): a path is split on a backslash only on Windows, and whether an entry is a link,
 *   a file or a folder is decided by looking at the entry, not by comparing names. On Windows a
 *   path with a name that can stand for another one (CWE-41: trailing dots or spaces, 8.3 short
 *   names, `:` streams) is refused with `EALIAS`. Junctions (CWE-1386) are not handled yet.
 *
 * Out of scope (CWE-363, CWE-367), sensitive files included: another process of the same user that
 * swaps a folder on the path for a link between the check and the open. `O_EXCL` and
 * `O_NOFOLLOW` guard only the last part of a path. Node has no
 * call that opens a path only while it stays inside a folder (`openat2` with
 * `RESOLVE_BENEATH`), and this CLI takes no native dependency, so that race is accepted. What a
 * cloned repository can hold, which is where the risk is, is refused: links out of the project,
 * link loops, hard links, named pipes and devices.
 */
export class Folder {
  /** The folder every path is relative to. */
  readonly rootDir: string;

  /**
   * Confines every path to a folder.
   *
   * @param rootDir - The folder to confine every path to. It must already exist.
   */
  private constructor(rootDir: string) {
    this.rootDir = resolve(rootDir);
  }

  /**
   * A folder that every path is confined to.
   *
   * @param rootDir - The folder to confine every path to. It must already exist.
   * @returns A {@link Folder} for the folder.
   */
  static of(rootDir: string): Folder {
    return new Folder(rootDir);
  }

  /**
   * Creates a folder, and any folder above it that is missing, then confines paths to it.
   *
   * @param dir - The folder to create and confine paths to.
   * @param options - Whether the folder is private to its owner.
   * @returns A {@link Folder} for the folder.
   * @throws When a file is in the way of the folder.
   */
  static async create(dir: string, options: { private?: boolean } = {}): Promise<Folder> {
    await mkdir(resolve(dir), {
      recursive: true,
      mode: options.private === true ? 0o700 : 0o777,
    });
    return new Folder(dir);
  }

  /**
   * Reads a UTF-8 text file.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether the file is sensitive, which is never read through a link.
   * @returns The file's text, or `undefined` when it does not exist.
   * @throws A refusal when the path leaves the folder, `ELINK` for a sensitive file on a link,
   *   `EISDIR` when it is a folder, and `ENOTFILE` when it is anything else that is not a
   *   regular file, such as a named pipe or a device, which could be read from without end.
   */
  async readIfExists(
    path: string,
    options: { sensitive?: boolean } = {},
  ): Promise<string | undefined> {
    return (await this.readBytesIfExists(path, options))?.toString("utf8");
  }

  /**
   * Reads a UTF-8 text file the caller only looks at to decide something, such as a detector.
   * A file it may not read, because it is outside the folder, is not a regular file or cannot
   * be opened, counts as absent, like a missing one. Nothing outside the folder or without an
   * end is read.
   *
   * @param path - A path relative to the folder.
   * @returns The file's text, or `undefined` when it is missing or may not be read.
   */
  async readIfReadable(path: string): Promise<string | undefined> {
    return this.readIfExists(path).catch(() => {
      return undefined;
    });
  }

  /**
   * Reads a file's bytes as they are, for a caller that must put them back unchanged.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether the file is sensitive, which is never read through a link.
   * @returns The file's bytes, or `undefined` when it does not exist.
   * @throws A refusal when the path leaves the folder, `ELINK` for a sensitive file on a link,
   *   `EISDIR` when it is a folder, and `ENOTFILE` when it is anything else that is not a
   *   regular file.
   */
  async readBytesIfExists(
    path: string,
    options: { sensitive?: boolean } = {},
  ): Promise<Buffer | undefined> {
    try {
      if (options.sensitive === true) {
        await this.refuseLinks(path);
      }
      return await readRegular(await this.resolved(path, true), READ_NOW_NO_FOLLOW);
    } catch (error) {
      if (isMissing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Writes a UTF-8 text file, or bytes as they are, creating its folders and the folder itself
   * when they are missing.
   *
   * @remarks The file is written to a sibling temporary file and moved into place, so a reader
   *   never sees half of it, and a file that has another name, a hard link, keeps what it held
   *   under the other name. A file already there keeps its mode unless a mode is asked for, by
   *   `mode`, `sensitive` or `shared`. Without `sensitive` or `shared`, a file the CLI may not
   *   write is refused with `EACCES`. The new file belongs to the user running the CLI.
   * @param path - A path relative to the folder.
   * @param text - What to write: text, written as UTF-8, or bytes, written unchanged.
   * @param options - Whether an existing file is refused, and how the file is written: a
   *   `sensitive` file has mode 0600 and a `shared` file mode 0644, and neither is written
   *   through a link, not even one that stays inside the folder. Without either, `mode` is the
   *   mode of the file, less the umask.
   * @throws `EEXIST` when `exclusive` is set and the file exists, `ELINK` for a sensitive or
   *   shared file on a link, `EACCES` for a file the CLI may not write, and a refusal for a path
   *   that leaves the folder.
   */
  async writeText(
    path: string,
    text: string | Uint8Array,
    options: WriteOptions = {},
  ): Promise<void> {
    await mkdir(this.rootDir, { recursive: true });
    const exact =
      options.sensitive === true
        ? SENSITIVE_MODE
        : options.shared === true
          ? SHARED_MODE
          : undefined;
    if (exact !== undefined) {
      await this.refuseLinks(path);
    }
    if (
      options.exclusive === true &&
      (await Folder.lstatIfExists(await this.resolved(path, false))) !== undefined
    ) {
      throw Object.assign(new Error(`${path} already exists`), { code: "EEXIST" });
    }
    const target = await this.resolved(path, true);
    await mkdir(dirname(target), { recursive: true }).catch((error: unknown) => {
      if (isErrno(error, "EEXIST")) {
        throw Object.assign(new Error(`${dirname(target)} is a file, not a folder`), {
          code: "ENOTDIR",
        });
      }
      throw error;
    });
    const existing = await Folder.statIfExists(target);
    if (existing !== undefined) {
      refuseNonFile(target, existing, "writes");
      if (exact === undefined) {
        await access(target, constants.W_OK);
      }
    }
    const asked = exact ?? options.mode;
    // shortcut: every write replaces the file, so none is ever left half written. The limit: it
    // needs a writable folder, fails on a single mounted file, and under sudo the file becomes
    // root's. This is accepted as too rare to handle.
    const temporary = `${target}.tmp-${randomUUID()}`;
    try {
      const handle = await open(temporary, "wx", asked ?? existing?.mode ?? 0o666);
      try {
        // An exact mode is set before the file holds anything, so it is never readable with a
        // wider one, and it is moved into place with that mode already set.
        if (exact !== undefined) {
          await handle.chmod(exact);
        } else if (existing !== undefined && asked === undefined) {
          await handle.chmod(existing.mode & 0o7777);
        }
        await handle.writeFile(text, "utf8");
      } finally {
        await handle.close();
      }
      if (options.exclusive === true) {
        await Folder.publishExclusive(
          temporary,
          target,
          text,
          exact ?? asked ?? 0o666,
          exact !== undefined,
        );
      } else {
        await rename(temporary, target);
      }
    } finally {
      await rm(temporary, { force: true });
    }
  }

  /**
   * Lists the names in a folder.
   *
   * @param path - A path relative to the folder.
   * @returns The entry names, in no guaranteed order, or `undefined` when the folder does not exist.
   * @throws A refusal when the path leaves the folder, and `ENOTDIR` when a file is where the
   *   folder belongs, so a broken layout is not mistaken for an empty folder.
   */
  async list(path: string): Promise<string[] | undefined> {
    try {
      return await readdir(await this.resolved(path, true));
    } catch (error) {
      if (isErrno(error, "ENOTDIR") && (await this.stat(path))?.isFile === true) {
        throw Object.assign(new Error(`${path} is a file, not a folder`), { code: "ENOTDIR" });
      }
      if (isMissing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Describes what is at a path. A link that points inside the folder is followed, and
   * `isLink` says it was one. A link that points outside the folder is described itself, so
   * it is neither a file nor a folder. A link that points nowhere, or round in a loop, is
   * missing, as `fs.stat` says, and so is a path below a file.
   *
   * @param path - A path relative to the folder.
   * @returns What the entry is, or `undefined` when nothing is there.
   * @throws `EOUTSIDE` when the path leaves the folder, `ELINK` when a folder on the path is
   *   a link that leaves the folder, and the error of a path that cannot be looked at, such as
   *   one in a folder that may not be searched.
   */
  async stat(path: string): Promise<FolderEntry | undefined> {
    try {
      const own = await lstat(await this.resolved(path, false));
      const entry = own.isSymbolicLink() ? await this.linkTarget(path, own) : own;
      if (entry === undefined) {
        return undefined;
      }
      return {
        isDirectory: entry.isDirectory(),
        isFile: entry.isFile(),
        isLink: own.isSymbolicLink(),
        mode: entry.mode & 0o777,
        mtimeMs: entry.mtimeMs,
        uid: entry.uid,
      };
    } catch (error) {
      if (isMissing(error) || isErrno(error, "ELOOP")) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Sets the permission bits of an entry. A link that stays inside the folder is followed.
   * Setting a mode needs no permission to read the entry, only to own it.
   *
   * @param path - A path relative to the folder.
   * @param mode - The permission bits to set.
   * @throws When the entry is missing or leaves the folder.
   */
  async chmod(path: string, mode: number): Promise<void> {
    await chmod(await this.resolved(path, true), mode);
  }

  /**
   * Creates a folder, and any folder above it that is missing, the folder itself included. A
   * folder already there is left alone, with its mode unchanged.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether a new folder is private to its owner.
   * @throws When a file is at the path, or the path leaves the folder.
   */
  async mkdir(path: string, options: { private?: boolean } = {}): Promise<void> {
    await mkdir(this.rootDir, { recursive: true });
    const target = await this.resolved(path, true);
    const existing = await Folder.statIfExists(target);
    if (existing === undefined) {
      await mkdir(target, { recursive: true, mode: options.private === true ? 0o700 : 0o777 });
      return;
    }
    if (!existing.isDirectory()) {
      throw new FolderError("folder-not-a-folder", path, `${path} exists and is not a folder`);
    }
  }

  /**
   * Removes a file or folder. A link is removed itself, never followed.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether to remove a folder's contents, and whether a missing path is ignored.
   * @throws A refusal when the path leaves the folder through a link above its last segment.
   */
  async remove(
    path: string,
    options: { recursive?: boolean; force?: boolean } = {},
  ): Promise<void> {
    const target = await this.resolved(path, false).catch((error: unknown) => {
      if (options.force === true && isMissing(error)) {
        return undefined;
      }
      throw error;
    });
    if (target === undefined) {
      return;
    }
    const entry = await Folder.lstatIfExists(target);
    if (entry?.isDirectory() === true && options.recursive !== true) {
      await rmdir(target);
      return;
    }
    await rm(target, { recursive: options.recursive === true, force: options.force === true });
  }

  /**
   * Moves a file or folder inside the folder. A link is moved itself, never followed. Across
   * two file systems, such as into a folder that is a mount point, it is copied and the
   * original removed.
   *
   * @param from - The current path, relative to the folder.
   * @param to - The new path, relative to the folder.
   * @throws `EEXIST` when something is at `to`, a refusal when either path leaves the folder,
   *   and the copy's error across two file systems, after what it copied is removed.
   * @remarks The check and the move are two steps: something created at `to` in between is
   *   replaced. Callers move to names only they write, so the race is accepted.
   */
  async move(from: string, to: string): Promise<void> {
    const source = await this.resolved(from, false);
    const target = await this.resolved(to, false);
    if ((await Folder.lstatIfExists(target)) !== undefined) {
      throw Object.assign(new Error(`${to} already exists`), { code: "EEXIST" });
    }
    try {
      await rename(source, target);
    } catch (error) {
      if (!isErrno(error, "EXDEV")) {
        throw error;
      }
      await cp(source, target, { recursive: true, force: true, verbatimSymlinks: true }).catch(
        async (copyError: unknown) => {
          await rm(target, { recursive: true, force: true });
          throw copyError;
        },
      );
      await rm(source, { recursive: true, force: true });
    }
  }

  /**
   * Copies a folder tree from another folder into this one, replacing what is at `to`.
   * A link anywhere in the source is an error, so the copy holds only files and folders.
   * The whole source is read and checked before the target is touched.
   *
   * @param source - The folder to copy from.
   * @param from - The folder inside `source` to copy.
   * @param to - The folder inside this one to copy into.
   * @throws When the source holds anything other than files and folders, a link included.
   */
  async copyTreeFrom(source: Folder, from: string, to: string): Promise<void> {
    const start = await source.resolved(from, true);
    const found: Array<{ path: string; isDirectory: boolean }> = [];
    const queue = [start];
    for (const folder of queue) {
      for (const entry of await readdir(folder, { withFileTypes: true })) {
        const path = join(folder, entry.name);
        if (entry.isDirectory()) {
          found.push({ path, isDirectory: true });
          queue.push(path);
        } else if (entry.isFile()) {
          found.push({ path, isDirectory: false });
        } else {
          throw new FolderError(
            "folder-entry-unsupported",
            path,
            `${path} is not a regular file or folder, so it is not copied`,
          );
        }
      }
    }
    await this.remove(to, { recursive: true, force: true });
    await this.mkdir(to);
    for (const entry of found) {
      const destination = join(to, relative(start, entry.path));
      if (entry.isDirectory) {
        await this.mkdir(destination);
      } else {
        await copyFile(entry.path, await this.resolved(destination, false));
      }
    }
  }

  /**
   * Checks that an entry can be written to.
   *
   * @param path - A path relative to the folder.
   * @throws When the entry is missing, cannot be written, or leaves the folder.
   */
  async assertWritable(path: string): Promise<void> {
    await access(await this.resolved(path, true), constants.W_OK);
  }

  /**
   * Checks, writing nothing, that {@link writeText} could write a file: the checks it makes
   * before it writes, and write access to the folder the file goes in, or to the nearest one on
   * its path that exists when the rest is still to be created. A caller about to do something it
   * cannot take back runs this first, so a file it could not write is refused before.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether the file is sensitive, so never written through a link.
   * @throws `ELINK` for a sensitive file with a link on its path or a link that leaves the
   *   folder, `EOUTSIDE` for a path that leaves it, `EISDIR` or `ENOTFILE` for an entry that is no
   *   regular file, `ENOTDIR` for a file where a folder belongs, and `EACCES` for a file or folder
   *   the CLI may not write.
   */
  async checkWritable(path: string, options: { sensitive?: boolean } = {}): Promise<void> {
    if (options.sensitive === true) {
      await this.refuseLinks(path);
    }
    const target = await this.resolved(path, true);
    const existing = await Folder.statIfExists(target);
    if (existing !== undefined) {
      refuseNonFile(target, existing, "writes");
      if (options.sensitive !== true) {
        await access(target, constants.W_OK);
      }
    }
    const { dir, entry } = await Folder.nearestEntry(dirname(target));
    if (entry !== undefined && !entry.isDirectory()) {
      throw Object.assign(new Error(`${dir} is a file, not a folder`), { code: "ENOTDIR" });
    }
    // A write goes to a temporary file beside the target and is moved into place, so the folder
    // must take a new entry even when the file is already there.
    await access(dir, constants.W_OK | constants.X_OK);
  }

  /**
   * The nearest entry that exists at a path or above it.
   *
   * @param dir - An absolute path.
   * @returns That path, or the nearest one above it that exists, and what is there; no entry
   *   only when nothing up to the top of the disk exists.
   */
  private static async nearestEntry(dir: string): Promise<{ dir: string; entry?: Stats }> {
    const entry = await Folder.statIfExists(dir);
    if (entry !== undefined || dirname(dir) === dir) {
      return { dir, ...(entry === undefined ? {} : { entry }) };
    }
    return Folder.nearestEntry(dirname(dir));
  }

  /**
   * What a link at a path points to, or the link itself when it points outside the folder.
   *
   * @param path - A path relative to the folder, whose final segment is a link.
   * @param link - The link's own stats.
   * @returns The stats of what the link points to, `link` when it points outside the folder,
   *   or `undefined` when it points nowhere or round in a loop.
   * @throws When the target cannot be inspected for a reason other than these.
   */
  private async linkTarget(path: string, link: Stats): Promise<Stats | undefined> {
    try {
      return await stat(await this.resolved(path, true));
    } catch (error) {
      if (isErrno(error, "ELINK")) {
        return link;
      }
      if (isMissing(error) || isErrno(error, "ELOOP")) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * The absolute path of an entry with every link on it followed, refused when it lies outside
   * the folder. The part of the path that does not exist yet is kept as it is.
   *
   * @param path - A path relative to the folder.
   * @param followLast - Whether a link at the final segment is followed.
   * @returns The same entry, as an absolute path inside the folder's real path.
   * @throws `EOUTSIDE` when the path is absolute or climbs out with `..`, `ELINK` when a link on
   *   it leads outside the folder, and `ELOOP` when links on it go round in a loop.
   */
  private async resolved(path: string, followLast: boolean): Promise<string> {
    const segments = Folder.segmentsOf(path);
    const top = await realpath(this.rootDir).catch((error: unknown) => {
      throw namedLoop(this.rootDir, error);
    });
    const named = join(top, ...segments);
    const reached = await (followLast || segments.length === 0
      ? Folder.realpathOfMissing(named, 0)
      : Folder.realpathOfMissing(dirname(named), 0).then((parent) => {
          return join(parent, basename(named));
        })
    ).catch((error: unknown) => {
      throw namedLoop(named, error);
    });
    const fromTop = relative(top, reached);
    if (fromTop === ".." || fromTop.startsWith(`..${sep}`) || isAbsolute(fromTop)) {
      throw Object.assign(
        new Error(
          `${named} leads through a link to a place outside the project, and the CLI does not follow it. Replace the link with a real folder or file`,
        ),
        { code: "ELINK" },
      );
    }
    return reached;
  }

  /**
   * The real path of a path that may not exist yet: `realpath` for the part that exists, and the
   * rest kept as it is. A link that points to nothing is followed to where its text names, so
   * a write creates the file the link names.
   *
   * @param path - An absolute path. A `..` in it is resolved after the part before it. A `..`
   *   after a part that does not exist is dropped by text, where the kernel would answer
   *   `ENOENT`: the result is still checked against the folder, so the write stays inside it.
   * @param links - How many links that point to nothing were followed to reach this path.
   * @returns The path with every link on it followed.
   * @throws `ELOOP` when more than {@link MAX_LINKS} links point to nothing in a row, and the error
   *   of a folder on the path that cannot be inspected for a reason other than being missing.
   */
  private static async realpathOfMissing(path: string, links: number): Promise<string> {
    try {
      return await realpath(path);
    } catch (error) {
      if (!isMissing(error) || dirname(path) === path) {
        throw error;
      }
    }
    const here = join(await Folder.realpathOfMissing(dirname(path), links), basename(path));
    const entry = await Folder.lstatIfExists(here);
    if (entry?.isSymbolicLink() !== true) {
      return here;
    }
    if (links >= MAX_LINKS) {
      throw Object.assign(new Error("too many links that point to nothing"), { code: "ELOOP" });
    }
    const text = await readlink(here);
    // Joined as text, not with `resolve`: `resolve` drops `l/..` before `l` is followed, while
    // the kernel follows `l` first, so `a -> l/../x` must name `x` beside where `l` leads.
    const next = isAbsolute(text) ? text : `${dirname(here)}${sep}${text}`;
    return Folder.realpathOfMissing(next, links + 1);
  }

  /**
   * Puts a written temporary file at `target` unless something is there. A hard link does it in
   * one step, so no reader sees the file empty; a file system without hard links gets the file
   * created exclusively and written in place instead. There a reader can see it empty while it is
   * written, and a run killed in between leaves it empty: a caller that cannot accept that treats
   * an empty file as absent. A write that fails removes the file it created.
   *
   * @param temporary - The written temporary file.
   * @param target - Where it goes.
   * @param text - What the temporary file holds.
   * @param mode - The file's mode.
   * @param exact - Whether the file gets exactly `mode`, umask or not, before it holds anything.
   * @throws `EEXIST` when something is at `target`.
   */
  private static async publishExclusive(
    temporary: string,
    target: string,
    text: string | Uint8Array,
    mode: number,
    exact: boolean,
  ): Promise<void> {
    try {
      await link(temporary, target);
    } catch (error) {
      if (isErrno(error, "EEXIST")) {
        throw error;
      }
      const handle = await open(
        target,
        constants.O_CREAT | constants.O_EXCL | constants.O_WRONLY | (constants.O_NOFOLLOW ?? 0),
        mode,
      );
      try {
        if (exact) {
          await handle.chmod(mode);
        }
        await handle.writeFile(text, "utf8");
      } catch (writeError) {
        await handle.close();
        await rm(target, { force: true });
        throw writeError;
      }
      await handle.close();
    }
  }

  /**
   * Whether Windows can open another entry under this name: it ignores trailing dots and spaces,
   * reads what follows a `:` as a stream of the file before it, and gives a long name a short one
   * such as `ZITADE~1`. A check that compares names as text misses all three.
   *
   * @param name - One segment of a path, not `.` or `..`.
   * @returns Whether the name can stand for another one on Windows.
   */
  static isWindowsAlias(name: string): boolean {
    return /[. ]$|:|^(?=[^.]{1,8}(\.|$))[^.~]{1,6}~\d{1,6}(\.[^.]{0,3})?$/.test(name);
  }

  /**
   * The segments of a path relative to the folder, without empty and `.` segments.
   *
   * @param path - A path relative to the folder.
   * @returns Its segments, in order.
   * @throws `EOUTSIDE` when the path is absolute or climbs out with `..`, and on Windows `EALIAS`
   *   when a name on it can stand for another one.
   */
  private static segmentsOf(path: string): string[] {
    const windows = process.platform === "win32";
    const separators = windows ? /[\\/]+/ : /\/+/;
    const segments = path.split(separators).filter((segment) => {
      return segment !== "" && segment !== ".";
    });
    if (segments.includes("..") || isAbsolute(path)) {
      throw Object.assign(new Error(`${path} is outside the folder`), { code: "EOUTSIDE" });
    }
    if (
      windows &&
      segments.some((segment) => {
        return Folder.isWindowsAlias(segment);
      })
    ) {
      throw Object.assign(new Error(`${path} has a name that Windows can read as another file`), {
        code: "EALIAS",
      });
    }
    return segments;
  }

  /**
   * Refuses a path that passes through a link anywhere below the folder, wherever the link points.
   * A sensitive file written through a link inside the project lands in whatever file the link
   * names, such as a page the app serves or a file that is committed.
   *
   * @param path - A path relative to the folder.
   * @throws `ELINK` when an entry on the path is a link, and `EOUTSIDE` when the path leaves the folder.
   */
  private async refuseLinks(path: string): Promise<void> {
    const segments = Folder.segmentsOf(path);
    const top = await realpath(this.rootDir);
    for (const [index] of segments.entries()) {
      const candidate = join(top, ...segments.slice(0, index + 1));
      const stats = await Folder.lstatIfExists(candidate);
      if (stats === undefined) {
        return;
      }
      if (stats.isSymbolicLink()) {
        throw Object.assign(
          new Error(
            `${candidate} is a link, and the CLI does not read or write a sensitive file through a link. Replace the link with a real folder or file`,
          ),
          { code: "ELINK" },
        );
      }
    }
  }

  /**
   * What is at a path, without following a link.
   *
   * @param path - An absolute path.
   * @returns The entry's stats, or `undefined` when nothing is there.
   * @throws When the path cannot be inspected for a reason other than being missing.
   */
  private static async lstatIfExists(path: string): Promise<Stats | undefined> {
    try {
      return await lstat(path);
    } catch (error) {
      if (isMissing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * What is at a path, following a link.
   *
   * @param path - An absolute path.
   * @returns The entry's stats, or `undefined` when nothing is there.
   * @throws When the path cannot be inspected for a reason other than being missing.
   */
  private static async statIfExists(path: string): Promise<Stats | undefined> {
    try {
      return await stat(path);
    } catch (error) {
      if (isMissing(error)) {
        return undefined;
      }
      throw error;
    }
  }
}

/**
 * The user's own file, named by its full path, as {@link File.of} gives it. The path is the
 * user's, so every link on it is followed, wherever it points: the follow mode of the policy on
 * {@link Folder}. A sensitive file is the exception, and is never read, written or given a mode
 * through a link.
 */
export class File {
  /** The folder that holds the file. */
  private readonly folder: Folder;

  /** The file's name inside {@link File.folder}. */
  private readonly name: string;

  /** The file's full path, as the caller named it. */
  private readonly path: string;

  /**
   * Names one file by its full path.
   *
   * @param path - The file's full path.
   */
  private constructor(path: string) {
    this.folder = Folder.of(dirname(path));
    this.name = basename(path);
    this.path = path;
  }

  /**
   * The user's own file at a full path. Every link on the path is followed, wherever it points.
   *
   * @param path - The file's full path.
   * @returns The file.
   */
  static of(path: string): File {
    return new File(path);
  }

  /**
   * Reads the file as UTF-8 text, following every link on its path. A device path such as
   * `/dev/stdin` reads whatever it is open to, as long as that is a regular file.
   *
   * @param options - Whether the file is sensitive, which is never read through a link, or the
   *   largest file to read, checked on the file that was opened.
   * @returns The text, or `undefined` when the file does not exist.
   * @throws `ELINK` for a sensitive file on a link, `EISDIR` when it is a folder, `ENOTFILE`
   *   when it is not a regular file, and `EFBIG` when it is larger than `maxBytes`.
   */
  async readIfExists(
    options: { sensitive: true } | { sensitive?: false; maxBytes?: number } = {},
  ): Promise<string | undefined> {
    if (options.sensitive === true) {
      return this.folder.readIfExists(this.name, { sensitive: true });
    }
    try {
      return (await readRegular(this.path, READ_NOW, options.maxBytes)).toString("utf8");
    } catch (error) {
      if (isMissing(error)) {
        return undefined;
      }
      throw namedLoop(this.path, error);
    }
  }

  /**
   * Writes the file, as {@link Folder.writeText} does. A link on the path is followed, wherever
   * it points, and the file it reaches is written. A sensitive, shared or `exclusive` write
   * never follows a link: it is written in the file's own directory, which refuses one. A link that
   * points to nothing yet is followed only while it stays in the file's own folder, and refused
   * with `ELINK` when it leads out of it: no caller writes through such a link, and creating a
   * file wherever a link names is the one step the follow mode does not take.
   *
   * @param text - What to write.
   * @param options - As {@link Folder.writeText} takes them.
   * @throws When `exclusive` is set and the file exists, or a sensitive, shared or `exclusive`
   *   write meets a link.
   */
  async writeText(text: string, options: WriteOptions = {}): Promise<void> {
    if (options.sensitive === true || options.shared === true || options.exclusive === true) {
      await this.folder.writeText(this.name, text, options);
      return;
    }
    const reached = await realpath(this.path).catch((error: unknown) => {
      if (isMissing(error)) {
        return undefined;
      }
      throw error;
    });
    if (reached === undefined) {
      await this.folder.writeText(this.name, text, options);
      return;
    }
    await Folder.of(dirname(reached)).writeText(basename(reached), text, options);
  }

  /**
   * Describes what the path names, following every link on it, so `isLink` is false. A path
   * whose links go round in a loop names nothing, so it counts as missing.
   *
   * @returns What the entry is, or `undefined` when nothing is there.
   * @throws When the path cannot be looked at for another reason, such as a folder on it that
   *   may not be searched: a caller decides whether that counts as missing.
   */
  async stat(): Promise<FolderEntry | undefined> {
    try {
      const entry = await stat(this.path);
      return {
        isDirectory: entry.isDirectory(),
        isFile: entry.isFile(),
        isLink: false,
        mode: entry.mode & 0o777,
        mtimeMs: entry.mtimeMs,
        uid: entry.uid,
      };
    } catch (error) {
      if (isMissing(error) || isErrno(error, "ELOOP")) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Sets the file's permission bits, following every link on its path, as {@link File.stat}
   * follows it. A sensitive file is never set through a link.
   *
   * @param mode - The permission bits to set.
   * @param options - Whether the file is sensitive, which is refused when it is a link.
   * @throws When the file is missing, and `ELINK` when a sensitive file is a link.
   */
  async chmod(mode: number, options: { sensitive?: boolean } = {}): Promise<void> {
    if (options.sensitive === true) {
      if ((await lstat(this.path)).isSymbolicLink()) {
        throw Object.assign(
          new Error(
            `${this.path} is a link, and the CLI does not set a sensitive file's mode through a link. Replace the link with a real file`,
          ),
          { code: "ELINK" },
        );
      }
    }
    await chmod(this.path, mode);
  }

  /**
   * Removes the file. A link is removed itself, never followed.
   *
   * @param options - Whether a missing file is ignored.
   */
  async remove(options: { force?: boolean } = {}): Promise<void> {
    await this.folder.remove(this.name, options);
  }
}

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

import { isErrno } from "@/lib/errno";

/** What {@link Folder.stat} reports about an entry. A link inside the folder is followed. */
export type FolderEntry = Readonly<{
  /** Whether the entry is a folder. */
  isDirectory: boolean;
  /** Whether the entry is a regular file. */
  isFile: boolean;
  /** Whether the entry is a link. Its other fields then describe what the link points to. */
  isLink: boolean;
  /** The permission bits, without the file-type bits. */
  mode: number;
  /** The size in bytes. */
  size: number;
  /** When the entry was last modified, in milliseconds since the epoch. */
  mtimeMs: number;
  /** The user id that owns the entry. */
  uid: number;
}>;

/**
 * Opens a file to write it in place, creating it, without following a final link, and without
 * waiting: a named pipe opened for writing otherwise blocks until something reads from it. It
 * does not truncate the file: that waits until the open file is known to be the one at the path
 * and to have no other name.
 */
const WRITE_IN_PLACE =
  constants.O_WRONLY |
  constants.O_CREAT |
  (constants.O_NOFOLLOW ?? 0) |
  (constants.O_NONBLOCK ?? 0);

/** The mode a credential is written with when the caller names none. */
const CREDENTIAL_MODE = 0o600;

/** Opens a file for reading without following a final link. */
const READ_NO_FOLLOW = constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0);

/**
 * Opens a file for reading without following a final link, and without waiting: a named
 * pipe opened for reading otherwise blocks until something writes to it.
 */
const READ_NOW = READ_NO_FOLLOW | (constants.O_NONBLOCK ?? 0);

/**
 * A file system confined to one folder. Every path is relative to that folder.
 *
 * Reads (`readIfExists`, `list`, `stat`) answer `undefined` when the path is missing.
 * Every other method throws when the path is missing, except `remove` with `force`.
 *
 * The folder itself may be reached through a link: the caller named it. A link inside
 * the folder is followed when it points inside the folder, as `AGENTS.md` linked to
 * `CLAUDE.md` does. A link that points outside the folder is refused, so nothing the
 * CLI reads or writes can be sent elsewhere by a link in the project.
 *
 * The file-access policy this class and {@link File} implement (OWASP A01:2021 Broken Access
 * Control, Path Traversal):
 *
 * - P1 (CWE-22): a path built from data goes through a `Folder` and is refused with `EOUTSIDE`
 *   when it resolves outside the folder.
 * - P2 (CWE-59, CWE-62, CWE-65, CWE-363): a write never lands outside the project. A link inside
 *   it is followed. A link out of it is refused with `ELINK`. A file with another name (a hard
 *   link) is not written in place: it is replaced through a temporary file, keeping its mode, so
 *   the other name keeps the old content. After a file is opened to be written in place, the open
 *   file is checked against the entry at its path, and `ELINK` is thrown when they differ.
 * - P3 (CWE-59, CWE-363): a read of the user's own file follows every link, also one out of the
 *   project. {@link Folder.file} gives such a file, and its `stat` and `chmod` both follow links.
 *   After a file is opened to be read, the open file is checked against the entry at its path, and
 *   `ELINK` is thrown when they differ.
 * - P4 (CWE-59, CWE-367, CWE-379, CWE-732): a credential is never read or written through a link.
 *   It is written to a temporary file in the same folder, moved into place, then set to mode 0600.
 * - P5: a reader that tolerated an unreadable file keeps doing so, and a probe answers "absent"
 *   on `EACCES`, `ELOOP` or `ELINK` instead of throwing.
 * - P6 (CWE-755): no raw errno reaches the user. The command maps `ELINK`, `EOUTSIDE` and `EACCES`
 *   to an error with a hint that names the path.
 * - P7 (CWE-276): a private folder, such as `.zitadel`, is created with mode 0700.
 * - P8 (CWE-22): a path is split on a backslash only on Windows, and whether an entry is a link,
 *   a file or a folder is decided by looking at the entry, not by comparing names. Windows path
 *   equivalence (CWE-41: trailing dots or spaces, 8.3 short names, `:` streams) and junctions
 *   (CWE-1386) are not handled yet.
 */
export class Folder {
  /** The folder every path is relative to. */
  readonly rootDir: string;

  /**
   * Confines every path to a folder.
   *
   * @param rootDir - The folder to confine every path to. It must already exist.
   */
  constructor(rootDir: string) {
    this.rootDir = resolve(rootDir);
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
   * The file at a full path, confined to the folder that holds it.
   *
   * @param path - The file's full path.
   * @returns The file.
   */
  static file(path: string): File {
    return new File(path);
  }

  /**
   * Reads a UTF-8 text file.
   *
   * @param path - A path relative to the folder.
   * @returns The file's text, or `undefined` when it does not exist.
   * @throws A refusal when the path leaves the folder, `EISDIR` when it is a folder, and
   *   `ENOTFILE` when it is anything else that is not a regular file, such as a named pipe or
   *   a device, which could be read from without end.
   */
  async readIfExists(path: string): Promise<string | undefined> {
    return (await this.readBytesIfExists(path))?.toString("utf8");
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
   * @returns The file's bytes, or `undefined` when it does not exist.
   * @throws A refusal when the path leaves the folder, `EISDIR` when it is a folder, and
   *   `ENOTFILE` when it is anything else that is not a regular file.
   */
  async readBytesIfExists(path: string): Promise<Buffer | undefined> {
    try {
      const target = await this.resolved(path, true);
      const handle = await open(target, READ_NOW);
      try {
        const opened = await handle.stat();
        Folder.refuseNonFile(target, opened, "reads");
        await Folder.refuseSwapped(target, opened);
        return await handle.readFile();
      } finally {
        await handle.close();
      }
    } catch (error) {
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Writes a UTF-8 text file, or bytes as they are, creating its folders and the folder itself when they are missing.
   *
   * @remarks The file is written in place unless `atomic` is set. With `atomic`, it is written to a
   *   sibling temporary file and moved into place, so a reader never sees half of it. A `mode` is
   *   given to a file this creates, less the umask, and never set on one that is already there:
   *   a caller that needs an exact mode sets it with {@link Folder.chmod} afterwards. A file that
   *   has another name, a hard link, is never written in place: it is replaced through a temporary
   *   file that keeps its mode, so the other name keeps what it held.
   * @param path - A path relative to the folder.
   * @param text - What to write: text, written as UTF-8, or bytes, written unchanged.
   * @param options - The mode of a file this creates, whether an existing file is refused,
   *   whether the file is replaced through a temporary file, and whether it is a credential,
   *   which is never written through a link, not even one that stays inside the folder.
   * @throws `EEXIST` when `exclusive` is set and the file exists, `ELINK` for a credential on a
   *   link or when the file opened is no longer the one at the path, and a refusal for a path that
   *   leaves the folder.
   */
  async writeText(
    path: string,
    text: string | Uint8Array,
    options: { mode?: number; exclusive?: boolean; atomic?: boolean; credential?: boolean } = {},
  ): Promise<void> {
    await mkdir(this.rootDir, { recursive: true });
    if (options.credential === true) {
      await this.refuseLinks(path);
    }
    const atomic = options.atomic === true || options.credential === true;
    if (
      options.exclusive === true &&
      (await Folder.lstatIfExists(await this.resolved(path, false))) !== undefined
    ) {
      throw Object.assign(new Error(`${path} already exists`), { code: "EEXIST" });
    }
    const target = await this.resolved(path, true);
    await mkdir(dirname(target), { recursive: true });
    const mode = options.mode ?? (options.credential === true ? CREDENTIAL_MODE : 0o666);
    const inPlace = options.exclusive !== true && !atomic;
    if (inPlace) {
      const present = await Folder.statIfExists(target);
      if (present !== undefined) {
        Folder.refuseNonFile(target, present, "writes");
      }
      if ((present?.nlink ?? 1) <= 1 && (await Folder.writeInPlace(target, text, mode))) {
        return;
      }
    }
    const existing = await Folder.statIfExists(target);
    const temporary = `${target}.tmp-${randomUUID()}`;
    try {
      const handle = await open(
        temporary,
        "wx",
        inPlace
          ? (existing?.mode ?? mode)
          : (options.mode ?? (options.credential === true ? mode : (existing?.mode ?? mode))),
      );
      try {
        await handle.writeFile(text, "utf8");
        if (inPlace && existing !== undefined) {
          await handle.chmod(existing.mode & 0o7777);
        }
      } finally {
        await handle.close();
      }
      if (options.exclusive === true) {
        await Folder.publishExclusive(temporary, target, text, mode);
      } else {
        await rename(temporary, target);
      }
    } finally {
      await rm(temporary, { force: true });
    }
    if (options.credential === true) {
      await chmod(target, mode);
    }
  }

  /**
   * Lists the names in a folder.
   *
   * @param path - A path relative to the folder.
   * @returns The entry names, in no guaranteed order, or `undefined` when the folder does not exist.
   * @throws A refusal when the path leaves the folder.
   */
  async list(path: string): Promise<string[] | undefined> {
    try {
      return await readdir(await this.resolved(path, true));
    } catch (error) {
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Describes what is at a path. A link that points inside the folder is followed, and
   * `isLink` says it was one. A link that points outside the folder is described itself, so
   * it is neither a file nor a folder. A link that points nowhere, or round in a loop, is
   * missing, as `fs.stat` says.
   *
   * @param path - A path relative to the folder.
   * @returns What the entry is, or `undefined` when nothing is there.
   * @throws A refusal when a folder on the path is a link that leaves the folder.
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
        size: entry.size,
        mtimeMs: entry.mtimeMs,
        uid: entry.uid,
      };
    } catch (error) {
      if (Folder.missing(error)) {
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
      throw new Error(`${path} exists and is not a folder`);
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
      if (options.force === true && Folder.missing(error)) {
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
   * @param options - Whether to replace something already at `to`.
   * @throws `EEXIST` when something is at `to` and `overwrite` is not set, a refusal when either
   *   path leaves the folder, and the copy's error across two file systems, after what it copied
   *   is removed.
   * @remarks Without `overwrite`, the check and the move are two steps: something created at `to`
   *   in between is replaced. Callers move to names only they write, so the race is accepted.
   */
  async move(from: string, to: string, options: { overwrite?: boolean } = {}): Promise<void> {
    const source = await this.resolved(from, false);
    const target = await this.resolved(to, false);
    if (options.overwrite !== true && (await Folder.lstatIfExists(target)) !== undefined) {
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
          throw new Error(`${path} is not a regular file or folder, so it is not copied`);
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
      if (Folder.missing(error) || isErrno(error, "ELOOP")) {
        return undefined;
      }
      throw error;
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
   * @throws `EEXIST` when something is at `target`.
   */
  private static async publishExclusive(
    temporary: string,
    target: string,
    text: string | Uint8Array,
    mode: number,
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
   * Writes a file in place, creating it. The file is truncated only once the open file is known
   * to be the one at the path and to have no other name.
   *
   * @param target - The file's absolute path, with every link on it followed.
   * @param text - What to write.
   * @param mode - The mode of a file this creates.
   * @returns True when the file was written, and false, with nothing changed, when it has another
   *   name (a hard link) and so must be replaced instead.
   * @throws `ELINK` when the file opened is no longer the one at the path.
   */
  private static async writeInPlace(
    target: string,
    text: string | Uint8Array,
    mode: number,
  ): Promise<boolean> {
    const handle = await open(target, WRITE_IN_PLACE, mode);
    try {
      const opened = await handle.stat();
      await Folder.refuseSwapped(target, opened);
      if (opened.nlink > 1) {
        return false;
      }
      await handle.truncate(0);
      await handle.writeFile(text, "utf8");
      return true;
    } finally {
      await handle.close();
    }
  }

  /**
   * Refuses an open file that is no longer the entry at its path: a folder on the path was
   * swapped, or the entry replaced, between resolving the path and opening it.
   *
   * @param target - The absolute path the file was opened at.
   * @param opened - The open file's own stats.
   * @throws `ELINK` when nothing is at the path any more, or the entry there is another file.
   */
  private static async refuseSwapped(target: string, opened: Stats): Promise<void> {
    const now = await Folder.lstatIfExists(target);
    if (now === undefined || now.dev !== opened.dev || now.ino !== opened.ino) {
      throw Object.assign(
        new Error(
          `${target} changed while the CLI opened it, so the file it opened may be another one. Run the command again`,
        ),
        { code: "ELINK" },
      );
    }
  }

  /**
   * The segments of a path relative to the folder, without empty and `.` segments.
   *
   * @param path - A path relative to the folder.
   * @returns Its segments, in order.
   * @throws `EOUTSIDE` when the path is absolute or climbs out with `..`.
   */
  private static segmentsOf(path: string): string[] {
    const separators = process.platform === "win32" ? /[\\/]+/ : /\/+/;
    const segments = path.split(separators).filter((segment) => {
      return segment !== "" && segment !== ".";
    });
    if (segments.includes("..") || isAbsolute(path)) {
      throw Object.assign(new Error(`${path} is outside the folder`), { code: "EOUTSIDE" });
    }
    return segments;
  }

  /**
   * Refuses a path that passes through a link anywhere below the folder, wherever the link points.
   * A credential written through a link inside the project lands in whatever file the link names,
   * such as a page the app serves or a file that is committed.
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
            `${candidate} is a link, and the CLI does not write a credential through a link. Replace the link with a real folder or file`,
          ),
          { code: "ELINK" },
        );
      }
    }
  }

  /**
   * Whether an error means the path is missing. A missing path is not a refusal.
   *
   * @param error - The error a call threw.
   * @returns True when the error says the path does not exist.
   */
  private static missing(error: unknown): boolean {
    return (
      typeof error === "object" &&
      error !== null &&
      "code" in error &&
      (error.code === "ENOENT" || error.code === "ENOTDIR")
    );
  }

  /**
   * The absolute path of an entry with every link on it followed, refused when a link
   * points outside the folder. The part of the path that does not exist yet is kept as
   * it is.
   *
   * @param path - A path relative to the folder.
   * @param followLast - Whether a link at the final segment is followed.
   * @returns The same entry, as an absolute path that passes no link below the folder.
   * @throws `EOUTSIDE` when the path is absolute or climbs out with `..`, `ELINK` when a link points outside the folder, and `ENOTDIR` when a file sits where a folder is needed.
   */
  private async resolved(path: string, followLast: boolean): Promise<string> {
    const segments = Folder.segmentsOf(path);
    const top = await realpath(this.rootDir);
    const walked = followLast ? segments : segments.slice(0, -1);
    const kept = followLast ? [] : segments.slice(-1);
    const reached: string[] = [];
    for (const [index, segment] of walked.entries()) {
      const candidate = join(top, ...reached, segment);
      const stats = await Folder.lstatIfExists(candidate);
      if (stats === undefined) {
        return join(top, ...reached, ...walked.slice(index), ...kept);
      }
      if (stats.isSymbolicLink()) {
        const destination = await Folder.linkDestination(candidate);
        const fromTop = relative(top, destination.path);
        if (fromTop === ".." || fromTop.startsWith(`..${sep}`) || isAbsolute(fromTop)) {
          throw Object.assign(
            new Error(
              `${candidate} is a link to a place outside the project, and the CLI does not follow it. Replace the link with a real folder or file`,
            ),
            { code: "ELINK" },
          );
        }
        if (destination.missing) {
          return this.resolved(join(fromTop, ...walked.slice(index + 1), ...kept), followLast);
        }
        reached.splice(0, reached.length, ...fromTop.split(sep).filter(Boolean));
      } else if (stats.isFile() && index < segments.length - 1) {
        throw Object.assign(new Error(`${candidate} is a file, not a folder`), { code: "ENOTDIR" });
      } else {
        reached.push(segment);
      }
    }
    return join(top, ...reached, ...kept);
  }

  /**
   * Where a link points: its real path, or, when nothing is there, the path its text names,
   * with the folders above it that exist resolved, so it can be checked and created.
   *
   * @param link - An absolute path whose final segment is a link.
   * @returns Where the link points, and whether anything is there.
   * @throws When the link cannot be read, or loops.
   */
  private static async linkDestination(link: string): Promise<{ path: string; missing: boolean }> {
    try {
      return { path: await realpath(link), missing: false };
    } catch (error) {
      if (!Folder.missing(error)) {
        throw error;
      }
    }
    const named = resolve(dirname(link), await readlink(link));
    return { path: await Folder.realpathOfNearest(named), missing: true };
  }

  /**
   * The real path of a path that may not exist: the nearest folder above it that exists is
   * resolved, and the missing rest is kept as it is.
   *
   * @param path - An absolute path.
   * @returns The same path with every link above its missing part followed.
   * @throws When a folder on the path cannot be inspected for a reason other than being missing.
   */
  private static async realpathOfNearest(path: string): Promise<string> {
    try {
      return await realpath(path);
    } catch (error) {
      if (!Folder.missing(error) || dirname(path) === path) {
        throw error;
      }
    }
    return join(await Folder.realpathOfNearest(dirname(path)), basename(path));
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
  private static refuseNonFile(path: string, stats: Stats, verb: "reads" | "writes"): void {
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
      if (Folder.missing(error)) {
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
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }
}

/**
 * One file, named by its full path, as {@link Folder.file} gives it. Every call goes through a {@link Folder} on the
 * file's own directory, so it gets the same rules: a link that stays in that directory is
 * followed, and one that points outside it is refused.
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
  constructor(path: string) {
    this.folder = new Folder(dirname(path));
    this.name = basename(path);
    this.path = path;
  }

  /**
   * Reads the file as UTF-8 text. The path is the caller's own, so every link on it is
   * followed, wherever it points, as the folder a {@link Folder} is made for is.
   *
   * @returns The text, or `undefined` when the file does not exist.
   * @throws `EISDIR` when it is a folder, and `ENOTFILE` when it is not a regular file.
   */
  async readIfExists(): Promise<string | undefined> {
    return new Folder(this.path).readIfExists(".");
  }

  /**
   * Writes the file, as {@link Folder.writeText} does. The path is the caller's own, so a link
   * on it is followed, wherever it points, and the file it reaches is written. A credential or
   * an `exclusive` write never follows a link: it is written in the file's own directory, which
   * refuses one.
   *
   * @param text - What to write.
   * @param options - As {@link Folder.writeText} takes them.
   * @throws When `exclusive` is set and the file exists, or a credential or `exclusive` write
   *   meets a link.
   */
  async writeText(
    text: string,
    options: { mode?: number; exclusive?: boolean; atomic?: boolean; credential?: boolean } = {},
  ): Promise<void> {
    if (options.credential === true || options.exclusive === true) {
      await this.folder.writeText(this.name, text, options);
      return;
    }
    const reached = await realpath(this.path).catch(() => {
      return undefined;
    });
    if (reached === undefined) {
      await this.folder.writeText(this.name, text, options);
      return;
    }
    await new Folder(dirname(reached)).writeText(basename(reached), text, options);
  }

  /**
   * Describes what the path names. The path is the caller's own, so every link on it is
   * followed, wherever it points, and `isLink` is false.
   *
   * @returns What the entry is, or `undefined` when nothing is there.
   */
  async stat(): Promise<FolderEntry | undefined> {
    return new Folder(this.path).stat(".");
  }

  /**
   * Sets the file's permission bits. The path is the caller's own, so every link on it is
   * followed, wherever it points, as {@link File.stat} follows it. A credential is never set
   * through a link.
   *
   * @param mode - The permission bits to set.
   * @param options - Whether the file is a credential, which is refused when it is a link.
   * @throws When the file is missing, and `ELINK` when a credential is a link.
   */
  async chmod(mode: number, options: { credential?: boolean } = {}): Promise<void> {
    if (options.credential === true) {
      if ((await lstat(this.path)).isSymbolicLink()) {
        throw Object.assign(
          new Error(
            `${this.path} is a link, and the CLI does not set a credential's mode through a link. Replace the link with a real file`,
          ),
          { code: "ELINK" },
        );
      }
      await chmod(this.path, mode);
      return;
    }
    await chmod(await realpath(this.path), mode);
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

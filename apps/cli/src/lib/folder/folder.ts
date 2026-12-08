import { randomUUID } from "node:crypto";
import { constants } from "node:fs";
import { lstat, mkdir, open, realpath } from "node:fs/promises";
import { isAbsolute, join, relative, resolve, sep } from "node:path";

import { FsSafeError, root as openRoot, type Root } from "@openclaw/fs-safe";

/** What {@link Folder.stat} reports about an entry, without following a link. */
export type FolderEntry = Readonly<{
  isDirectory: boolean;
  isFile: boolean;
  /** Whether the entry is a link. Its other fields then describe the link itself. */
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

/** How {@link Folder.run} resolves a path before it calls the library. */
type RunOptions = Readonly<{
  /** Whether a link at the final segment is followed. Defaults to true. */
  followLast?: boolean;
  /** A second path to resolve. A link at its final segment is not followed. */
  also?: string;
}>;

/**
 * A file system confined to one folder. Every path is relative to that folder.
 *
 * Reads (`readIfExists`, `list`, `stat`) answer `undefined` when the path is missing.
 * Every other method throws when the path is missing, except `remove` with `force`.
 *
 * A link is followed when it points inside the folder, as `AGENTS.md` linked to
 * `CLAUDE.md` does. A link that points outside the folder is refused, so nothing the
 * CLI reads or writes can be sent elsewhere by a link in the project.
 */
export class Folder {
  /** The folder every path is relative to. */
  readonly rootDir: string;

  /**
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
   * Reads a UTF-8 text file.
   *
   * @param path - A path relative to the folder.
   * @returns The file's text, or `undefined` when it does not exist.
   * @throws A refusal when the path leaves the folder or passes a link.
   */
  async readIfExists(path: string): Promise<string | undefined> {
    try {
      return await this.run(path, (root, real) => root.readText(real));
    } catch (error) {
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Writes a UTF-8 text file, creating its folders. The file is written to a sibling
   * temporary file and moved into place, so a reader never sees half of it.
   *
   * @param path - A path relative to the folder.
   * @param text - What to write.
   * @param options - The file's mode, and whether an existing file is refused. Without a mode, an existing file keeps its mode, and a new one gets the default for the umask.
   * @throws When `exclusive` is set and the file exists, or on a refusal for a link or a path that leaves the folder.
   */
  async writeText(
    path: string,
    text: string,
    options: { mode?: number; exclusive?: boolean } = {},
  ): Promise<void> {
    const target = await this.inside(path, true);
    const existing = await this.stat(target);
    const mode = options.mode ?? existing?.mode ?? 0o666 & ~process.umask();
    const temporary = `${target}.tmp-${randomUUID()}`;
    try {
      await this.run(temporary, (root, real) => root.write(real, text, { mkdir: true, mode }));
      await this.move(temporary, target, { overwrite: options.exclusive !== true });
    } catch (error) {
      await this.remove(temporary, { force: true });
      throw error;
    }
  }

  /**
   * Lists the names in a folder.
   *
   * @param path - A path relative to the folder.
   * @returns The entry names, in no guaranteed order, or `undefined` when the folder does not exist.
   * @throws A refusal when the path leaves the folder or passes a link.
   */
  async list(path: string): Promise<string[] | undefined> {
    try {
      return await this.run(path, (root, real) => root.list(real));
    } catch (error) {
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Describes what is at a path, without following a link.
   *
   * @param path - A path relative to the folder.
   * @returns What the entry is, or `undefined` when nothing is there.
   * @throws A refusal when the path leaves the folder through a link above its last segment.
   */
  async stat(path: string): Promise<FolderEntry | undefined> {
    try {
      const entry = await this.run(
        path,
        async (_root, real) => {
          return lstat(join(this.rootDir, real));
        },
        { followLast: false },
      );
      return {
        isDirectory: entry.isDirectory(),
        isFile: entry.isFile(),
        isLink: entry.isSymbolicLink(),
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
   * Sets the permission bits of an entry. The entry is opened without following a final
   * link, so a link swapped in after the check is refused rather than followed.
   *
   * @param path - A path relative to the folder.
   * @param mode - The permission bits to set.
   * @throws When the entry is missing or leaves the folder.
   */
  async chmod(path: string, mode: number): Promise<void> {
    await this.run(path, async (_root, real) => {
      const handle = await open(
        join(this.rootDir, real),
        constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0) | (constants.O_NONBLOCK ?? 0),
      );
      try {
        await handle.chmod(mode);
      } finally {
        await handle.close();
      }
    });
  }

  /**
   * Creates a folder, and any folder above it that is missing. A folder already there is
   * left alone, with its mode unchanged.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether a new folder is private to its owner.
   * @throws When a file is at the path, or the path leaves the folder or passes a link.
   */
  async mkdir(path: string, options: { private?: boolean } = {}): Promise<void> {
    const target = await this.inside(path, true);
    const existing = await this.stat(target);
    if (existing === undefined) {
      await this.run(target, (root, real) => root.mkdir(real, options));
      return;
    }
    if (!existing.isDirectory) {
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
    await this.run(path, (root, real) => root.remove(real, options), { followLast: false });
  }

  /**
   * Moves a file or folder inside the folder.
   *
   * @param from - The current path, relative to the folder.
   * @param to - The new path, relative to the folder.
   * @param options - Whether to replace something already at `to`.
   * @throws A refusal when either path leaves the folder through a link above its last segment.
   */
  async move(from: string, to: string, options: { overwrite?: boolean } = {}): Promise<void> {
    await this.run(from, (root, real, realTo) => root.move(real, realTo, options), {
      followLast: false,
      also: to,
    });
  }

  /**
   * Copies a folder tree from another folder into this one, replacing what is at `to`.
   * A link anywhere in the source is an error, so the copy holds only files and folders.
   * The whole source is read and checked before the target is touched.
   *
   * @param source - The folder to copy from.
   * @param from - The folder inside `source` to copy.
   * @param to - The folder inside this one to copy into.
   * @throws When the source holds a link.
   */
  async copyTreeFrom(source: Folder, from: string, to: string): Promise<void> {
    const start = await source.inside(from, true);
    const origin = await openRoot(source.rootDir);
    const found: Array<{ path: string; isDirectory: boolean }> = [];
    const queue = [start];
    for (const folder of queue) {
      for await (const entry of origin.entries(folder)) {
        const path = join(folder, entry.name);
        if (entry.isDirectory) {
          found.push({ path, isDirectory: true });
          queue.push(path);
        } else if (entry.isFile) {
          found.push({ path, isDirectory: false });
        } else {
          throw new Error(`${path} is a link, and linked files are not copied`);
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
        await this.run(destination, (root, real) => {
          return root.copyIn(real, { root: origin, relativePath: entry.path }, { mkdir: true });
        });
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
    if (error instanceof FsSafeError) {
      return error.code === "not-found";
    }
    return (
      typeof error === "object" &&
      error !== null &&
      "code" in error &&
      (error.code === "ENOENT" || error.code === "ENOTDIR")
    );
  }

  /**
   * The path with every link on it followed, relative to the folder, refused when a
   * link points outside the folder. The part of the path that does not exist yet is
   * kept as it is.
   *
   * @param path - A path relative to the folder.
   * @param followLast - Whether a link at the final segment is followed.
   * @returns The same entry, as a path relative to the folder that passes no link.
   * @throws When the path is absolute or climbs out with `..`, the folder is a link, a link points outside the folder, or a file sits where a folder is needed.
   */
  private async inside(path: string, followLast: boolean): Promise<string> {
    const segments = path.split(/[\\/]+/).filter((segment) => {
      return segment !== "" && segment !== ".";
    });
    if (segments.includes("..") || isAbsolute(path)) {
      throw new FsSafeError("outside-workspace", `${path} is outside the folder`);
    }
    if ((await lstat(this.rootDir)).isSymbolicLink()) {
      throw Folder.refusal(this.rootDir, "folder");
    }
    const top = await realpath(this.rootDir);
    const walked = followLast ? segments : segments.slice(0, -1);
    const kept = followLast ? [] : segments.slice(-1);
    const reached: string[] = [];
    for (const [index, segment] of walked.entries()) {
      const candidate = join(top, ...reached, segment);
      const stats = await Folder.lstatIfExists(candidate);
      if (stats === undefined) {
        return join(...reached, ...walked.slice(index), ...kept) || ".";
      }
      if (stats.isSymbolicLink()) {
        const target = await realpath(candidate);
        if (target !== top && !target.startsWith(`${top}${sep}`)) {
          throw Folder.refusal(candidate, "outside");
        }
        reached.splice(0, reached.length, ...relative(top, target).split(sep).filter(Boolean));
      } else if (stats.isFile() && index < segments.length - 1) {
        throw Object.assign(new Error(`${candidate} is a file, not a folder`), { code: "ENOTDIR" });
      } else {
        reached.push(segment);
      }
    }
    return join(...reached, ...kept) || ".";
  }

  /**
   * The error for a link the folder does not follow.
   *
   * @param path - The link.
   * @param where - Why it is not followed: it is the folder itself, or it leads outside the folder.
   * @returns An error whose `code` is `ELINK`, whatever the wording.
   */
  private static refusal(path: string, where: "folder" | "outside"): Error {
    const why =
      where === "folder" ? "the folder the CLI works in" : "a link to a place outside the project";
    return Object.assign(
      new Error(
        `${path} is ${why}, and the CLI does not follow symbolic links there. Replace the link with a real folder or file`,
      ),
      { code: "ELINK" },
    );
  }

  /**
   * What is at a path, without following a link.
   *
   * @param path - An absolute path.
   * @returns The entry's stats, or `undefined` when nothing is there.
   * @throws When the path cannot be inspected for a reason other than being missing.
   */
  private static async lstatIfExists(path: string) {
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
   * The one path every method takes: follow the links on the path, refuse one that
   * leaves the folder, then call the library with the resolved path. Each method calls
   * this and nothing else touches the disk.
   *
   * @param path - A path relative to the folder.
   * @param action - The library call to make, given the resolved path and the resolved `also`.
   * @param options - Whether a final link is followed, and a second path to resolve.
   * @returns What the action returns.
   * @throws A refusal for a link or a path that leaves the folder, and any failure of the action.
   */
  private async run<T>(
    path: string,
    action: (root: Root, real: string, realAlso: string) => Promise<T>,
    options: RunOptions = {},
  ): Promise<T> {
    const real = await this.inside(path, options.followLast ?? true);
    const realAlso = options.also === undefined ? "" : await this.inside(options.also, false);
    return action(await openRoot(this.rootDir), real, realAlso);
  }
}

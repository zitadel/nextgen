import { randomUUID } from "node:crypto";
import { realpath } from "node:fs/promises";
import { basename, dirname, join } from "node:path";

import { ZitadelError } from "@/lib/errors";
import { Folder } from "@/lib/folder";

/**
 * Where a scaffold into a project that already holds files runs. The scaffolders
 * need an empty directory, so one runs in an empty directory beside the project
 * and its result is moved in. Nothing the project already holds is moved unless
 * the scaffold made an entry of the same name, so files a running server holds
 * open stay where they are. What the scaffold replaces is backed up, so an undo
 * can put it back.
 */
export class ScaffoldWorkspace {
  /**
   * Makes the workspace beside the project. The project folder is resolved first, so a project
   * folder that is a link to somewhere else gets its workspace beside the folder it reaches.
   *
   * @param folder - The project folder.
   * @param names - What the project holds. With nothing, the scaffold runs in the project itself.
   * @returns The workspace, or `undefined` when the project is empty.
   */
  static async open(
    folder: Folder,
    names: ReadonlyArray<string>,
  ): Promise<ScaffoldWorkspace | undefined> {
    if (names.length === 0) {
      return undefined;
    }
    const project = await realpath(folder.rootDir);
    const dir = join(
      dirname(project),
      `.${basename(project).slice(0, 100)}.scaffold-workspace-${randomUUID()}`,
    );
    const work = join(dir, "work", basename(project));
    await Folder.of(dirname(project)).mkdir(join(basename(dir), "work", basename(project)), {
      private: true,
    });
    return new ScaffoldWorkspace(dir, work, basename(project));
  }

  /** The empty folder the scaffold runs in, named as the project is. */
  readonly work: Folder;

  /**
   * The folder beside the project that holds the workspace, the only root this class uses.
   */
  private readonly parent: Folder;

  /**
   * The workspace's own folder name, inside the parent.
   */
  private readonly name: string;

  /**
   * The project folder's own name, inside the parent, once any link to it is resolved.
   */
  private readonly project: string;

  /**
   * @param dir - The folder that holds the work directory and the backup.
   * @param work - The empty directory the scaffold runs in.
   * @param project - The project folder's own name, inside the parent.
   */
  private constructor(dir: string, work: string, project: string) {
    this.work = Folder.of(work);
    this.parent = Folder.of(dirname(dir));
    this.name = basename(dir);
    this.project = project;
  }

  /**
   * Moves what the scaffold created into the project. What the project already
   * holds under the same name is backed up first. For `.gitignore` the backed-up
   * rules are merged in, so ignores the existing setup relied on, notably
   * `.zitadel/local/`, which keeps the local admin credential out of git, are
   * not dropped. A `.git` the project holds is never replaced. Any other
   * collision keeps the scaffold's version, which is what `--force` is for. An entry counts as
   * the same when the file system says so, so on a volume that ignores case `readme.md` is
   * replaced by the scaffold's `README.md` and backed up under its own name.
   *
   * @throws `E_NOT_FOUND` when the scaffold removed the folder it ran in.
   */
  async moveInto(): Promise<void> {
    const made = await this.parent.list(join(this.name, "work", this.project));
    if (made === undefined) {
      throw new ZitadelError(
        "E_NOT_FOUND",
        `The scaffold removed the folder it ran in: ${this.work.rootDir}`,
      );
    }
    await this.parent.mkdir(this.backup, { private: true });
    const held = (await this.parent.list(this.project)) ?? [];
    for (const name of made) {
      const dest = join(this.project, name);
      const existing = held.includes(name)
        ? name
        : (await this.parent.stat(dest)) === undefined
          ? undefined
          : (held.find((entry) => {
              return entry.toLowerCase() === name.toLowerCase();
            }) ?? name);
      const replaces = existing !== undefined;
      if (replaces && name === ".git") {
        continue;
      }
      if (existing !== undefined) {
        await this.parent.move(join(this.project, existing), join(this.backup, existing));
      }
      await this.parent.move(join(this.name, "work", this.project, name), dest);
      if (replaces && name === ".gitignore") {
        await this.mergeGitignore(dest);
      }
    }
  }

  /**
   * The names the scaffold replaced in the project.
   *
   * @returns The backed-up entry names.
   */
  async replaced(): Promise<string[]> {
    return (await this.parent.list(this.backup)) ?? [];
  }

  /**
   * Puts back what the scaffold replaced.
   *
   * @returns Once every backed-up entry is back in the project.
   */
  async restoreInto(): Promise<void> {
    for (const name of await this.replaced()) {
      await this.parent.remove(join(this.project, name), { recursive: true, force: true });
      await this.parent.move(join(this.backup, name), join(this.project, name));
    }
  }

  /**
   * Lets go of the workspace and the backup.
   *
   * @returns Once both are removed.
   */
  async drop(): Promise<void> {
    await this.parent.remove(this.name, { recursive: true, force: true });
  }

  /**
   * Where what the scaffold replaces is kept, relative to the parent folder.
   *
   * @returns The backup directory, which exists once something is moved in.
   */
  private get backup(): string {
    return join(this.name, "backup");
  }

  /**
   * Appends any lines from the backed-up `.gitignore` that the scaffold's own one lacks. Only a
   * regular file is merged: a link moved into the backup points somewhere new from there, so a
   * relative one shipped in a repository could read a file beside the project into the commit.
   *
   * @param dest - The scaffold's `.gitignore` in the project, relative to the parent folder, which is written.
   */
  private async mergeGitignore(dest: string): Promise<void> {
    const backup = join(this.backup, ".gitignore");
    const entry = await this.parent.stat(backup);
    if (entry?.isFile !== true || entry.isLink) {
      return;
    }
    const [from = "", into = ""] = await Promise.all([
      this.parent.readIfExists(backup),
      this.parent.readIfExists(dest),
    ]);
    const present = new Set(
      into.split("\n").map((line) => {
        return line.trim();
      }),
    );
    const missing = from.split("\n").filter((line) => {
      return line.trim() && !present.has(line.trim());
    });
    if (missing.length === 0) {
      return;
    }
    await this.parent.writeText(
      dest,
      `${into}${into.endsWith("\n") ? "" : "\n"}${missing.join("\n")}\n`,
    );
  }
}

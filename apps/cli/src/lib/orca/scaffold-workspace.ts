import { randomUUID } from "node:crypto";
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
   * Makes the workspace beside the project.
   *
   * @param cwd - The project directory.
   * @param names - What the project holds. With nothing, the scaffold runs in the project itself.
   * @returns The workspace, or `undefined` when the project is empty.
   */
  static async open(
    cwd: string,
    names: ReadonlyArray<string>,
  ): Promise<ScaffoldWorkspace | undefined> {
    if (names.length === 0) {
      return undefined;
    }
    const dir = join(
      dirname(cwd),
      `.${basename(cwd).slice(0, 100)}.scaffold-workspace-${randomUUID()}`,
    );
    const work = join(dir, "work", basename(cwd));
    await new Folder(dirname(cwd)).mkdir(join(basename(dir), "work", basename(cwd)), {
      private: true,
    });
    return new ScaffoldWorkspace(dir, work);
  }

  /** The empty directory the scaffold runs in, named as the project is. */
  readonly work: string;

  /** The folder beside the project that holds the workspace, the only root this class uses. */
  private readonly parent: Folder;

  /** The workspace's own folder name, inside the parent. */
  private readonly name: string;

  /**
   * @param dir - The folder that holds the work directory and the backup.
   * @param work - The empty directory the scaffold runs in.
   */
  private constructor(dir: string, work: string) {
    this.work = work;
    this.parent = new Folder(dirname(dir));
    this.name = basename(dir);
  }

  /**
   * Moves what the scaffold created into the project. What the project already
   * holds under the same name is backed up first. For `.gitignore` the backed-up
   * rules are merged in, so ignores the existing setup relied on, notably
   * `.zitadel/local/`, which keeps the local admin credential out of git, are
   * not dropped. A `.git` the project holds is never replaced. Any other
   * collision keeps the scaffold's version, which is what `--force` is for.
   *
   * @param cwd - The project directory.
   * @throws `E_NOT_FOUND` when the scaffold removed the folder it ran in.
   */
  async moveInto(cwd: string): Promise<void> {
    const project = basename(cwd);
    const made = await this.parent.list(join(this.name, "work", project));
    if (made === undefined) {
      throw new ZitadelError(
        "E_NOT_FOUND",
        `The scaffold removed the folder it ran in: ${this.work}`,
      );
    }
    await this.parent.mkdir(join(this.name, "backup"), { private: true });
    const held = new Set((await this.parent.list(project)) ?? []);
    for (const name of made) {
      const dest = join(project, name);
      const replaces = held.has(name);
      if (replaces && name === ".git") {
        continue;
      }
      if (replaces) {
        await this.parent.move(dest, join(this.name, "backup", name));
      }
      await this.parent.move(join(this.name, "work", project, name), dest);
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
    return (await this.parent.list(join(this.name, "backup"))) ?? [];
  }

  /**
   * Puts back what the scaffold replaced.
   *
   * @param cwd - The project directory.
   */
  async restoreInto(cwd: string): Promise<void> {
    const project = basename(cwd);
    for (const name of await this.replaced()) {
      await this.parent.remove(join(project, name), { recursive: true, force: true });
      await this.parent.move(join(this.name, "backup", name), join(project, name));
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
   * Appends any lines from the backed-up `.gitignore` that the scaffold's own one lacks. Only a
   * regular file is merged: a link moved into the backup points somewhere new from there, so a
   * relative one shipped in a repository could read a file beside the project into the commit.
   *
   * @param dest - The scaffold's `.gitignore` in the project, relative to the parent folder, which is written.
   */
  private async mergeGitignore(dest: string): Promise<void> {
    const backup = join(this.name, "backup", ".gitignore");
    const entry = await this.parent.stat(backup);
    if (entry?.isFile !== true || entry.isLink) {
      return;
    }
    const from = (await this.parent.readIfExists(backup)) ?? "";
    const into = (await this.parent.readIfExists(dest)) ?? "";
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

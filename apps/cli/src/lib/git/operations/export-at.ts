import { resolve } from "node:path";

import { NamesACommit } from "@/lib/git/checks/names-a-commit";
import type { Git } from "@/lib/git/git";
import type { Check, Operation } from "@/lib/git/operation";
import { StagingArea } from "@/lib/git/staging-area";
import type { ExportOutcome } from "@/lib/git/types";

/**
 * Writes the folder `path` as `commit` has it into another folder.
 *
 * For a caller that compares what the developer has now with what was
 * committed and needs both on disk at once. Nothing of the developer's is
 * touched: the folder is read into a temporary staging area and written out
 * from there, so their files and what they have staged stay as they are, which
 * a `git stash` or a second checkout would not promise.
 *
 * The copy keeps the folder's place in the repository: opened on `apps/web`,
 * `.zitadel` lands in `<into>/apps/web/.zitadel`. That is where git writes
 * it, and it is what lets `.gitattributes` apply to the copy as it does to the
 * checkout. The outcome names the folder that stands for the directory, so a
 * caller never builds that path itself.
 */
export class ExportAt implements Operation<ExportOutcome> {
  private readonly commit: string;
  private readonly path: string;
  private readonly into: string;
  private readonly prefix: string;

  /**
   * Exports `path` as `commit` has it into `into`.
   *
   * @param commit - Any name git resolves to a commit: a branch, a tag, `HEAD~1`, an id.
   * @param path - A folder under the directory, named from it, such as `.zitadel`.
   * @param into - An absolute path to an existing folder to write under.
   * @param prefix - Where the directory sits in the repository, e.g. `apps/web/`, or `""` at its root.
   */
  constructor(commit: string, path: string, into: string, prefix: string) {
    this.commit = commit;
    this.path = path;
    this.into = into;
    this.prefix = prefix;
  }

  /** The name is a commit here. */
  checks(): Check[] {
    return [new NamesACommit(this.commit)];
  }

  /** Nothing written, for `problem`. */
  refused(problem: string): ExportOutcome {
    return { exported: false, reason: problem };
  }

  /**
   * Finds the folder's tree in the commit and writes it out.
   *
   * `ls-tree -d` prints the folder's own entry and nothing for a path the
   * commit lacks or has as a file, so one call tells "a folder" from both.
   * Only a `tree` entry is taken: a submodule at that path prints as a
   * `commit` and has no files of this repository to write.
   */
  async run(git: Git): Promise<ExportOutcome> {
    const listed = await git.run(["ls-tree", "-d", this.commit, "--", this.path]);
    const entry = /^040000 tree ([0-9a-f]+)\t/.exec(listed.stdout);
    if (entry === null) {
      return { exported: false, reason: `${this.commit} has no folder ${this.path} here` };
    }
    const tree = String(entry[1]);
    return StagingArea.temporary(git, async (staging) => {
      await staging.startFromTree(tree, `${this.prefix}${this.path}/`);
      await staging.writeOut(this.into);
      return { exported: true, dir: resolve(this.into, this.prefix) };
    });
  }
}

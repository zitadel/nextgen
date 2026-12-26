import { NamesACommit } from "@/lib/git/checks/names-a-commit";
import type { Git } from "@/lib/git/git";
import type { Check, Operation } from "@/lib/git/operation";
import { StagingArea } from "@/lib/git/staging-area";

/**
 * Writes specific `paths` as `commit` has them into another folder, leaving
 * the working tree and the developer's index untouched.
 *
 * Complements {@link ExportAt} when a folder exported from `commit` references
 * sibling files elsewhere in the directory (such as a template outside
 * `.zitadel/`). Paths that `commit` does not hold are skipped so the caller's
 * own validation reports the missing reference.
 */
export class ExportFilesAt implements Operation<boolean> {
  private readonly commit: string;
  private readonly paths: readonly string[];
  private readonly into: string;

  /**
   * Exports `paths` as `commit` has them into `into`.
   *
   * @param commit - Any name git resolves to a commit.
   * @param paths - Paths relative to the directory git opened on.
   * @param into - An absolute path to an existing folder to write under.
   */
  constructor(commit: string, paths: readonly string[], into: string) {
    this.commit = commit;
    this.paths = paths;
    this.into = into;
  }

  /** The name is a commit here. */
  checks(): Check[] {
    return [new NamesACommit(this.commit)];
  }

  /** Nothing written when the commit check refused. */
  refused(): boolean {
    return false;
  }

  /** Reads `commit` into a temporary staging area and checks out `paths` under `into`. */
  async run(git: Git): Promise<boolean> {
    if (this.paths.length === 0) {
      return true;
    }
    return StagingArea.temporary(git, async (staging) => {
      await staging.startFromCommit(this.commit);
      await staging.writePathsOut(this.into, this.paths);
      return true;
    });
  }
}

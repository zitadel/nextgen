import type { Git } from "@/lib/git/git";
import type { Check } from "@/lib/git/operation";

/**
 * No merge, rebase, cherry-pick, revert or bisect is under way, so a commit lands where meant.
 *
 * Mid-merge, a commit would conclude the merge with the developer's
 * half-resolved work; mid-rebase or cherry-pick, it would be woven into a
 * history being rewritten; mid-bisect, it would land on whichever commit is
 * being tested.
 */
export class NoOperationUnderWay implements Check {
  /**
   * "a merge is in progress" and the like, or null.
   *
   * Each operation keeps a marker file in the git directory while it is under
   * way. `--git-path` finds each one for this worktree, which in a linked
   * worktree is not under `.git/`.
   *
   * @param git - The git to ask.
   * @returns What is under way, as a sentence, or `null` when nothing is.
   * @throws {RepositoryError} When git cannot say where the markers are.
   */
  async problem(git: Git): Promise<string | null> {
    const operations = [
      { marker: "MERGE_HEAD", name: "a merge" },
      { marker: "rebase-merge", name: "a rebase" },
      { marker: "rebase-apply", name: "a rebase" },
      { marker: "CHERRY_PICK_HEAD", name: "a cherry-pick" },
      { marker: "REVERT_HEAD", name: "a revert" },
      { marker: "BISECT_LOG", name: "a bisect" },
    ];
    const args = operations.flatMap((operation) => {
      return ["--git-path", operation.marker];
    });
    const paths = (await git.run(["rev-parse", ...args])).text().split("\n");
    for (const [index, operation] of operations.entries()) {
      if (await git.exists(paths[index] ?? "")) {
        return `${operation.name} is in progress`;
      }
    }
    return null;
  }
}

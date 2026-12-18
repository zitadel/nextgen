import type { Git } from "@/lib/git/git";
import type { Check } from "@/lib/git/operation";

/**
 * `name` names a commit in this repository: a branch, a tag, `HEAD`, `HEAD~2` or an id.
 *
 * Checked before anything is read from that commit, so a mistyped branch, or
 * one a shallow clone never fetched, answers in words for the developer
 * rather than with git's `fatal:` about an object it could not read.
 */
export class NamesACommit implements Check {
  private readonly name: string;

  /** Checks `name`. */
  constructor(name: string) {
    this.name = name;
  }

  /**
   * Why the name cannot be used, or null.
   *
   * A name that is empty or starts with `-` is never handed to git, which
   * would read it as an option. Git exits 1 for a name it does not know and
   * 128 for one it cannot parse; both mean the same to the developer.
   */
  async problem(git: Git): Promise<string | null> {
    if (this.name === "" || this.name.startsWith("-")) {
      return `"${this.name}" is not the name of a commit`;
    }
    const result = await git.run(
      ["rev-parse", "--verify", "--quiet", `${this.name}^{commit}`],
      [1, 128],
    );
    if (result.succeeded()) {
      return null;
    }
    return `${this.name} names no commit in this repository`;
  }
}

import { realpath } from "node:fs/promises";

import { File, Folder } from "@/lib/folder";
import { GitDidNotStartError, RepositoryError } from "./errors";
import { Git } from "./git";
import type { Operation } from "./operation";
import { CommitAll } from "./operations/commit-all";
import { CurrentCommit } from "./operations/current-commit";
import { CurrentSubject } from "./operations/current-subject";
import { DiffFilesSince } from "./operations/diff-files-since";
import { DiffSince } from "./operations/diff-since";
import { ExportAt } from "./operations/export-at";
import { ExportFilesAt } from "./operations/export-files-at";
import { IsDirty } from "./operations/is-dirty";
import { ReadyToCommit } from "./operations/ready-to-commit";
import { UncommittedFiles } from "./operations/uncommitted-files";
import type {
  CommitOptions,
  CommitOutcome,
  DiffedFile,
  DiffOptions,
  ExportOutcome,
  UncommittedFile,
} from "./types";

/**
 * The git repository a directory is in, seen from that directory.
 *
 * In a monorepo the repository may start several levels up; everything here
 * is limited to the directory and names paths relative to it, except
 * {@link isDirty}, which looks at the whole repository. When git fails, a
 * method throws a `RepositoryError` carrying git's own message.
 *
 * Each method is one {@link Operation}: its checks run first, and the first
 * one that fails decides the answer through the operation's `refused`.
 */
export class Repository {
  private readonly git: Git;
  /** Where the directory sits in the repository, e.g. `apps/web/`, or `""` at its root. */
  private readonly prefix: string;

  /** Creates the handle; use {@link Repository.open} or {@link Repository.create}. */
  private constructor(dir: string, prefix: string) {
    this.git = new Git(dir);
    this.prefix = prefix;
  }

  /**
   * The repository `dir` is in, or null when it is in none, does not exist, or there is no git.
   *
   * Only those three mean "no repository". Any other failure, such as a
   * refusal over ownership or a broken `HOME`, is thrown: answering "none"
   * would let a caller `git init` a second repository inside the first, or
   * skip a check that the tree is clean.
   *
   * `dir` is resolved to its real path first: git answers paths such as
   * `--git-path MERGE_HEAD` relative to where it really runs, so through a
   * symlink they would point somewhere else. git is asked in English here,
   * since "not a git repository" is recognised by its wording.
   *
   * @param dir - The directory to look in.
   * @returns The repository, or `null` when there is none.
   * @throws {RepositoryError} When git refuses for a reason other than there being no repository.
   */
  static async open(dir: string): Promise<Repository | null> {
    if ((await File.of(dir).stat()) === undefined) {
      return null;
    }
    const real = await realpath(dir);
    const result = await new Git(real)
      .with({ LC_ALL: "C" })
      .run(["rev-parse", "--show-prefix"], [128])
      .catch((error: unknown) => {
        if (error instanceof GitDidNotStartError) {
          return null;
        }
        throw error;
      });
    if (result === null) {
      return null;
    }
    if (/^fatal: not a git repository/m.test(result.stderr)) {
      return null;
    }
    if (!result.succeeded()) {
      throw new RepositoryError(result.reason());
    }
    return new Repository(real, result.text());
  }

  /**
   * What `question` answers about the repository `dir` is in, or `otherwise` when there is none or git cannot answer.
   *
   * For a caller that records what git can tell and must never fail because
   * of it, such as one that notes a commit when there is one: every failure,
   * a missing git included, becomes `otherwise`. A caller that needs to know
   * why git failed uses {@link open} and the methods directly.
   */
  static async answer<T>(
    dir: string,
    question: (repository: Repository) => Promise<T>,
    otherwise: T,
  ): Promise<T> {
    try {
      const repository = await Repository.open(dir);
      if (repository === null) {
        return otherwise;
      }
      return await question(repository);
    } catch {
      return otherwise;
    }
  }

  /**
   * A new repository in `dir`; when git cannot make one, nothing is left behind.
   *
   * `git init` writes `.git` before it is done, so a failure partway (a full
   * or read-only disk) leaves a half-made repository that every later git
   * command would trip over. When `dir` had no `.git` before, a failed
   * `git init` removes it again, so a caller gets either a working repository
   * or an error, never something in between. The error is always git's: if
   * the removal fails too, its own failure is dropped, since git's message
   * names the real cause. This assumes nothing else creates a repository in
   * `dir` at the same time.
   *
   * A `.git` counts as there before even when it is a symlink to something
   * missing, so a developer's link to an unmounted volume is never removed:
   * it is found by listing `dir`, which names a link without following it.
   *
   * @param dir - The directory to make a repository in; it must exist.
   * @returns The new repository.
   * @throws {RepositoryError} When git cannot make one.
   */
  static async create(dir: string): Promise<Repository> {
    const real = await realpath(dir);
    const folder = Folder.of(real);
    const hadOne = ((await folder.list(".")) ?? []).includes(".git");
    try {
      await new Git(real).run(["init", "--quiet"]);
    } catch (error) {
      if (!hadOne) {
        await folder.remove(".git", { recursive: true, force: true }).catch(() => {
          return undefined;
        });
      }
      throw error;
    }
    return new Repository(real, "");
  }

  /** The commit it is at, or null before its first commit. */
  currentCommit(): Promise<string | null> {
    return this.perform(new CurrentCommit());
  }

  /** The subject line of the commit it is at, or null before its first commit. */
  currentSubject(): Promise<string | null> {
    return this.perform(new CurrentSubject());
  }

  /** Whether anything in the whole repository is uncommitted. */
  isDirty(): Promise<boolean> {
    return this.perform(new IsDirty());
  }

  /** The uncommitted files under the directory, untracked ones included. */
  uncommittedFiles(): Promise<UncommittedFile[]> {
    return this.perform(new UncommittedFiles(this.prefix));
  }

  /** Why a commit here would land where it should not (an operation under way, a detached HEAD), or null. */
  readyToCommit(): Promise<string | null> {
    return this.perform(new ReadyToCommit());
  }

  /**
   * Commits everything under the directory but `options.except`; see {@link CommitAll}.
   *
   * Meant for a directory with nothing uncommitted of the developer's own:
   * check {@link uncommittedFiles} first. Afterwards the developer's staging
   * area under the directory is reset to the new commit, so anything they had
   * staged there would be unstaged.
   */
  commitAll(message: string, options: CommitOptions): Promise<CommitOutcome> {
    return this.perform(new CommitAll(message, options));
  }

  /** The diff of `paths` since `commit`, untracked files as added, or null when that commit is not here. */
  diffSince(
    commit: string,
    paths: readonly string[],
    options: DiffOptions,
  ): Promise<string | null> {
    return this.perform(new DiffSince(commit, paths, options));
  }

  /** {@link diffSince}, split into one entry per changed file. */
  diffFilesSince(
    commit: string,
    paths: readonly string[],
    options: DiffOptions = {},
  ): Promise<DiffedFile[] | null> {
    return this.perform(new DiffFilesSince(commit, paths, options));
  }

  /**
   * Writes the folder `path` as `commit` has it under `into`, leaving the working tree alone; see {@link ExportAt}.
   *
   * @param commit - Any name git resolves to a commit: a branch, a tag, `HEAD~1`, an id.
   * @param path - A folder under the directory, named from it.
   * @param into - An absolute path to an existing folder to write under.
   * @returns Where the copy of the directory is, or why nothing was written.
   * @throws {RepositoryError} When git fails.
   */
  exportAt(commit: string, path: string, into: string): Promise<ExportOutcome> {
    return this.perform(new ExportAt(commit, path, into, this.prefix));
  }

  /**
   * Writes `paths` (relative to the directory) as `commit` has them under `into`; see {@link ExportFilesAt}.
   *
   * @param commit - Any name git resolves to a commit.
   * @param paths - Files under the directory to write out if present in `commit`.
   * @param into - An absolute path to an existing folder to write under.
   * @returns Whether `commit` was valid.
   * @throws {RepositoryError} When git fails.
   */
  exportFilesAt(commit: string, paths: readonly string[], into: string): Promise<boolean> {
    return this.perform(new ExportFilesAt(commit, paths, into));
  }

  /** Runs `operation` once all its checks hold; what it returns when refused, otherwise. */
  private async perform<T>(operation: Operation<T>): Promise<T> {
    for (const check of operation.checks()) {
      const problem = await check.problem(this.git);
      if (problem !== null) {
        return operation.refused(problem);
      }
    }
    return operation.run(this.git);
  }
}

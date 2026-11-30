import type { PatchedFile } from "@/lib/orca/patchers/types";
import type { GitignoreRule } from "@/lib/project";

/**
 * A single filesystem mutation in a rule-based patcher's plan. Rule patchers
 * emit these as a declarative description of intended changes so the
 * {@link import("./index").FileWriter} can apply, skip, or dry-run
 * them uniformly. Each variant maps to one class in `./ops`; the
 * `kind` discriminant is exhaustively switched on. This vocabulary is internal
 * to the rule patcher family — other patcher families need not produce it.
 */
export type FileOp =
  | { readonly kind: "mkdir"; readonly path: string; readonly mode?: number }
  | {
      readonly kind: "write";
      readonly path: string;
      readonly mode?: number;
      readonly contents: string;
    }
  | {
      readonly kind: "append";
      readonly path: string;
      readonly contents: string;
      readonly ifMissing?: string;
    }
  | {
      readonly kind: "merge-env";
      readonly path: string;
      readonly entries: Readonly<Record<string, string>>;
      /**
       * Permission bits for this op's target. On create they set the file's
       * mode; on an existing file a set `mode` is re-asserted (chmod), because
       * a secret-bearing `.env.*.local` must not be left at a looser mode it
       * drifted to — `writeFile`'s mode applies only on creation and is masked
       * by the umask.
       */
      readonly mode?: number;
      /**
       * Lines written as `# ` comments above the entries the first time any of
       * them is added; a file that already carries the first line keeps it.
       */
      readonly comment?: ReadonlyArray<string>;
      /**
       * Replace the value of an entry the file already holds, rather than keep
       * it. For a file the CLI owns, where a value saved earlier must not
       * outrank the one this run just learned.
       */
      readonly overwrite?: boolean;
    }
  | {
      readonly kind: "merge-json";
      readonly path: string;
      readonly patch: Readonly<Record<string, unknown>>;
    }
  | { readonly kind: "append-gitignore"; readonly rules: ReadonlyArray<GitignoreRule> }
  | {
      readonly kind: "add-dep";
      readonly name: string;
      readonly version: string;
      readonly dev?: boolean;
    }
  | {
      /**
       * Generic content edit. The file-writer reads the file (passing `undefined`
       * when it is absent), runs the patcher-supplied {@link edit} transform, and
       * writes the result — staying framework-agnostic. The transform owns ALL
       * framework knowledge (e.g. a magicast merge into `vite.config.ts`, or a
       * structured edit of `angular.json`) and lives next to its patcher. It must
       * be pure (no I/O) and may throw a `ZitadelError` when it cannot proceed.
       * Idempotent: a transform whose output equals the input is skipped.
       *
       * `path` may be a single path or a priority list of candidate paths (e.g.
       * the `vite.config.{ts,mts,js,…}` variants) — the executor edits the first
       * one that exists, falling back to the first candidate when none do. The
       * candidate list itself is generic; which paths to try is the patcher's call.
       *
       * `overwrites` marks a transform that replaces the file wholesale instead
       * of merging into it (its output ignores `source`, e.g. the scaffolded
       * framework home page). A missing-only repair may replay such an edit only
       * when no candidate exists; merging edits stay replayable because a
       * transform whose output equals the input is skipped.
       */
      readonly kind: "edit";
      readonly path: string | ReadonlyArray<string>;
      readonly edit: (source: string | undefined) => string;
      readonly overwrites?: true;
      /**
       * Marks a wholesale edit that the CLI owns: it replaces a file only when that file
       * carries the managed marker, and refuses any other file with `E_CONFLICT` unless
       * `force` is set. Such an edit is also `overwrites`, so a missing-only repair leaves
       * an existing file alone.
       */
      readonly managed?: true;
      /**
       * Marks a merging edit as managed *wiring* the doctor managed-files
       * check verifies via the transform's idempotency: when running the
       * transform against the current file changes it, the wiring is absent.
       * `infrastructure` wirings (dev proxy merges, route registrations) fail
       * the check when detached; `convenience` (the dev-script port and the Angular module)
       * only warns. Unlabelled edits (guidance sections, the overwriting
       * home page) are not probed.
       */
      readonly wiring?: "infrastructure" | "convenience";
      /**
       * Reads the wiring's state for the doctor, for a transform whose output
       * cannot tell "applied" from "cannot be applied here": one that leaves a
       * file it does not recognize as it is, so that the run does not fail.
       * Returns `applied`, `detached`, why the file cannot be checked
       * (reported as `unknown`, a warning), or why what it holds is outdated
       * (reported as `outdated`, a failure whatever the wiring's class).
       * Without it, the doctor runs the transform and reads an unchanged file
       * as applied.
       */
      readonly verify?: (source: string) => WiringVerdict;
    };

/** A wiring's state as an edit's own {@link FileOp} `verify` reads it. */
type WiringVerdict =
  | "applied"
  | "detached"
  | { readonly unknown: string }
  | { readonly outdated: string };

/**
 * A rule-based patcher's plan: the ordered file operations to apply plus a
 * human-readable summary. Decoupling planning from execution lets the patcher
 * preview (dry-run), compose ops from base files and framework routes, and
 * report intent before touching the disk.
 */
export type ScaffoldPlan = {
  ops: ReadonlyArray<FileOp>;
  summary: ReadonlyArray<{ title: string; detail: string }>;
};

/**
 * The outcome of applying a {@link ScaffoldPlan}. Distinguishes files actually
 * written from those left unchanged (idempotent re-runs) and tracks added
 * dependencies. Structurally compatible with the family-neutral `PatchResult`
 * the patcher returns to callers: `files` carries the typed rows, and the
 * legacy `filesWritten` list holds deduplicated file paths only.
 */
export type ScaffoldResult = {
  dryRun: boolean;
  files: ReadonlyArray<PatchedFile>;
  filesWritten: ReadonlyArray<string>;
  filesSkipped: ReadonlyArray<string>;
  depsAdded: ReadonlyArray<string>;
};

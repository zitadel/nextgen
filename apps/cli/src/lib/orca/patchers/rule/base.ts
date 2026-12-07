import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { PROJECT_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";

import { Origins } from "@/lib/backend";
import { readIfReadable } from "@/lib/fs";
import { stableStringify } from "@/lib/json";
import { MetaSchemas } from "@/lib/meta-schemas";
import { CONFIG_DIRECTORIES } from "@/lib/zitadel";
import { portFromIssuer } from "@/lib/orca/detectors/port";
import { configIssuerOp, envIssuerOp } from "./dev-port-move";
import { FileWriter } from "./file-writer";
import type { FileOp, ScaffoldPlan } from "./file-writer/types";
import {
  AGENTS_HEADER,
  agentsGuidanceSection,
  README_HEADER,
  readmeGuidanceSection,
  upsertGuidanceSection,
} from "./guidance";
import type {
  ConfigWiringStatus,
  EjectActions,
  Patcher,
  PatchContext,
  PatchExecOptions,
  PatchResult,
  PatchView,
} from "@/lib/orca/patchers/types";
import { mcpClientOps } from "./mcp-client";
import { reclaimableOps, withoutExistingTargets } from "./reclaim";
import { Project } from "@/lib/project";

/**
 * Closes every {@link AbstractRulePatcher.preflight} refusal. `--force` is the
 * obvious next try after an `E_CONFLICT`, and it changes nothing there.
 */
export const PREFLIGHT_FORCE_NOTE =
  "--force can't fix this: it only replaces files at the paths setup writes.";

/**
 * Base for rule-based (deterministic, template-driven) patchers, as opposed to
 * a future LLM-driven family. It applies the integration by building a
 * file-operation plan and running the file-writer — that strategy stays
 * entirely inside this family, so callers only ever see the family-neutral
 * {@link Patcher} surface. Owns the framework-agnostic `.zitadel/` base files
 * and the shared eject classification; subclasses contribute only their
 * framework-specific routes/middleware.
 */
/**
 * Written above the scaffolded entries in `.env.example` and `.env.local`.
 * `zitadel start` hands every `NEXTGEN_*` variable in these files to the
 * local server, so the files are also where a developer configures it.
 */
const LOCAL_SERVER_ENV_COMMENT = [
  "Variables the scaffolded app reads. Any NEXTGEN_* variable added here",
  "configures the local server that `zitadel start` runs, for example",
  "NEXTGEN_INSTRUMENTATION_LOG_LEVEL=debug.",
];

/** What the CLI reads, as opposed to `.env.local`, which the app reads. */
const DEVELOPMENT_ENV_FILE = ".env.development.local";

/** The reason a proxy wiring is reported as unknown rather than outdated or detached, for an app whose client predates the key. */
const LEGACY_CLIENT_REASON =
  "the app's client does not pass publishableKey to configureZitadel yet, so the proxy an earlier CLI wrote stays until it does; then doctor --fix replaces it";

/** The source with its comments removed, so a commented-out wiring is not read as a live one. */
function withoutComments(source: string): string {
  return source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "");
}

/** Whether a client passes `publishableKey` to `configureZitadel` in code that runs. */
function wiresPublishableKey(source: string): boolean {
  return /configureZitadel\(\s*\{[^}]*\bpublishableKey\s*:/.test(withoutComments(source));
}

function candidatesOf(path: string | ReadonlyArray<string>): ReadonlyArray<string> {
  return typeof path === "string" ? [path] : path;
}

/**
 * The repair's ops for an app whose client predates the publishable key: each proxy wiring keeps
 * the proxy an earlier CLI wrote, through `keep`. One whose config is missing is left out, since
 * writing the credential-free proxy would break the sign-in it serves.
 */
async function keepingLegacyProxy(
  ops: ReadonlyArray<FileOp>,
  proxyPaths: ReadonlySet<string>,
  cwd: string,
  keep: (source: string, out: string) => string,
): Promise<FileOp[]> {
  const kept: FileOp[] = [];
  for (const op of ops) {
    if (op.kind !== "edit" || !candidatesOf(op.path).some((path) => proxyPaths.has(path))) {
      kept.push(op);
      continue;
    }
    const existing = await firstExisting(candidatesOf(op.path), cwd);
    if (existing === undefined) {
      continue;
    }
    const edit = op.edit;
    kept.push({
      ...op,
      edit: (source) => (source === undefined ? edit(source) : keep(source, edit(source))),
    });
  }
  return kept;
}

async function firstExisting(
  candidates: ReadonlyArray<string>,
  cwd: string,
): Promise<string | undefined> {
  for (const candidate of candidates) {
    if ((await readTextIfExists(join(cwd, candidate))) !== undefined) {
      return candidate;
    }
  }
  return undefined;
}

export abstract class AbstractRulePatcher implements Patcher {
  abstract canPatch(framework: string): boolean;

  /**
   * Apply the full plan (base `.zitadel/` files + framework routes), then
   * write the editor meta-schemas into `.zitadel/meta/`.
   *
   * The meta-schemas are CLI-owned generated output, so they are not in the
   * plan: {@link MetaSchemas.write} writes them, as it does for `doctor --fix`
   * and `branding eject`, replacing an outdated copy without `force` and
   * never writing through a symlink. What it wrote joins the plan's result,
   * with paths on disk as the file-writer reports them.
   *
   * @param ctx - What the integration is applied with.
   * @param opts - Where, and whether to write or only report.
   * @returns Every file the run touched or skipped, and every dependency it added.
   * @throws `E_CONFLICT` when {@link preflight} refuses the project, or a
   *   planned file holds something else and `force` is not set.
   */
  async patch(ctx: PatchContext, opts: PatchExecOptions): Promise<PatchResult> {
    await this.preflight(ctx, opts.cwd);
    const result = await new FileWriter(opts).scaffold(await this.planOn(ctx, opts));
    const meta = await MetaSchemas.of(ctx.cliVersion).write(opts.cwd, {
      dryRun: opts.dryRun,
    });
    const metaFiles = meta.written.map((artifact) => {
      return { ...artifact, path: join(opts.cwd, artifact.path) };
    });
    return {
      ...result,
      files: [...result.files, ...metaFiles],
      filesWritten: [
        ...result.filesWritten,
        ...metaFiles
          .filter((artifact) => {
            return artifact.kind === "file";
          })
          .map((artifact) => {
            return artifact.path;
          }),
      ],
      filesSkipped: [
        ...result.filesSkipped,
        ...meta.unchanged.map((path) => {
          return join(opts.cwd, path);
        }),
      ],
    };
  }

  /**
   * Refuses, with `E_CONFLICT`, a project the plan would leave broken without
   * conflicting on any path it writes: the file-writer only stops on a file
   * at exactly a path in the plan, and some of the app's own files break the
   * integration from another path. Setup's dry-run patch runs this before it
   * creates a project. `force` does not skip it: forcing replaces files at the
   * plan's paths, and these files sit elsewhere. `repair` does not run it —
   * `doctor` reports what it finds instead. Defaults to nothing to check.
   */
  protected async preflight(_ctx: PatchContext, _cwd: string): Promise<void> {}

  /**
   * Re-apply only the reclaimable subset — env files, gitignore, the SDK
   * dependency, and marker-bearing routes — leaving the user-editable
   * `.zitadel/` resources untouched. Backs `doctor --fix`. With
   * `opts.missingOnly` the content ops are further narrowed to files that do
   * not exist (see {@link withoutExistingTargets}) and the writer runs without
   * `force`, so the repair restores deleted managed files and can never
   * overwrite an edited or user-adopted one.
   */
  async repair(ctx: PatchContext, opts: PatchExecOptions): Promise<PatchResult> {
    const plan = await this.planOn(ctx, opts);
    const reclaimable = opts.missingOnly
      ? await withoutExistingTargets(reclaimableOps(plan), opts.cwd)
      : reclaimableOps(plan);
    const legacy = await this.keepsLegacyClient(opts.cwd);
    const excluded = new Set(opts.excludePaths ?? []);
    const unexcluded =
      excluded.size === 0
        ? reclaimable
        : reclaimable.filter((op) => {
            if (op.kind === "write") {
              return !excluded.has(op.path);
            }
            if (op.kind === "edit") {
              const candidates = typeof op.path === "string" ? [op.path] : op.path;
              return !candidates.some((candidate) => {
                return excluded.has(candidate);
              });
            }
            return true;
          });
    const ops = legacy
      ? await keepingLegacyProxy(
          unexcluded,
          new Set(this.proxyWiringPaths()),
          opts.cwd,
          (source, out) => {
            return this.keepLegacyProxy(source, out);
          },
        )
      : unexcluded;
    const execOpts = opts.missingOnly ? { ...opts, force: false } : opts;
    return new FileWriter(execOpts).scaffold({ ops, summary: plan.summary });
  }

  /**
   * The client file whose `configureZitadel` must pass the publishable key before the dev proxy
   * may stop attaching the project secret. Undefined for a patcher with no such client.
   */
  protected publishableKeyClient(): string | undefined {
    return undefined;
  }

  /** The proxy wiring that attaches the project secret, which a repair keeps while the client lacks the key. */
  protected proxyWiringPaths(): ReadonlyArray<string> {
    return [];
  }

  /**
   * The text a repair leaves a proxy wiring as, given the transform's `out` for `source`. An app
   * whose client predates the publishable key keeps the proxy an earlier CLI wrote, so the default
   * keeps `source` as it is.
   */
  protected keepLegacyProxy(source: string, _out: string): string {
    return source;
  }

  /**
   * Whether the app's client predates the publishable key, or is missing: then a repair keeps the
   * proxy an earlier CLI wrote, since replacing it would leave sign-in unauthenticated. A missing
   * client counts as predating it; the next repair, with the client restored, migrates the proxy.
   */
  private async keepsLegacyClient(cwd: string): Promise<boolean> {
    const client = this.publishableKeyClient();
    if (client === undefined) {
      return false;
    }
    const source = await readIfReadable(join(cwd, client));
    return source === undefined || !wiresPublishableKey(source);
  }

  /** See {@link Patcher.moveDevPort}. */
  async moveDevPort(
    ctx: PatchContext,
    previousIssuer: string,
    opts: PatchExecOptions,
  ): Promise<PatchResult> {
    const ops: FileOp[] = [
      ...this.devPortOps(ctx, portFromIssuer(previousIssuer)),
      envIssuerOp(ctx.issuer),
      configIssuerOp(previousIssuer, ctx.issuer),
      ...guidanceOps(ctx),
    ];
    return new FileWriter(opts).scaffold({ ops, summary: [this.summary(ctx)] });
  }

  /**
   * Probe whether the labelled config wirings are still applied, using each
   * merge transform's own idempotency: the transforms only add what is
   * missing and return the source unchanged when everything they manage is
   * present, so a changed output means the wiring is absent from the user's
   * config. An op whose transform leaves a file it cannot recognize as it is
   * brings its own `verify`, so that such a file reads as `unknown`, not
   * applied. Every labelled wiring gets a verdict: a missing host file is
   * `detached` (the wiring cannot be applied in a file that does not exist),
   * and a transform that throws on restructured content yields `unknown` —
   * surfaced rather than silently dropped, so a deleted `angular.json` can
   * never read as healthy. Read-only.
   */
  async verify(
    ctx: PatchContext,
    opts: { cwd: string },
  ): Promise<ReadonlyArray<ConfigWiringStatus>> {
    const statuses: ConfigWiringStatus[] = [];
    for (const op of this.plan(ctx).ops) {
      if (op.kind !== "edit" || !op.wiring) {
        continue;
      }
      const candidates = typeof op.path === "string" ? [op.path] : op.path;
      let path = candidates[0] ?? "";
      let source: string | undefined;
      for (const candidate of candidates) {
        const contents = await readTextIfExists(join(opts.cwd, candidate));
        if (contents !== undefined) {
          path = candidate;
          source = contents;
          break;
        }
      }
      if (source === undefined) {
        statuses.push({ path, wiring: op.wiring, state: "detached" });
        continue;
      }
      try {
        const verdict = op.verify
          ? op.verify(source)
          : op.edit(source) === source
            ? "applied"
            : "detached";
        statuses.push(
          typeof verdict === "string"
            ? { path, wiring: op.wiring, state: verdict }
            : "outdated" in verdict
              ? { path, wiring: op.wiring, state: "outdated", reason: verdict.outdated }
              : { path, wiring: op.wiring, state: "unknown", reason: verdict.unknown },
        );
      } catch (error) {
        statuses.push({
          path,
          wiring: op.wiring,
          state: "unknown",
          reason: error instanceof Error ? error.message : "verification failed",
        });
      }
    }
    if (!(await this.keepsLegacyClient(opts.cwd))) {
      return statuses;
    }
    const proxyPaths = new Set(this.proxyWiringPaths());
    return statuses.map((status) => {
      const guarded = proxyPaths.has(status.path) && status.state !== "applied";
      return guarded ? { ...status, state: "unknown", reason: LEGACY_CLIENT_REASON } : status;
    });
  }

  /** Shared base artifacts plus the subclass's marker-bearing route files. */
  artifacts(view: PatchView): EjectActions {
    const infrastructure = new Set(this.infrastructureFiles(view));
    const markedFiles = this.routeFiles(view);
    return {
      markedFiles,
      rootConfigFiles: ["zitadel.json"],
      directories: [".zitadel"],
      envBackups: [".env.local", ".env.development.local"],
      dependencies: this.routeDeps(view),
      configEdits: this.routeConfigEdits(view),
      guidanceFiles: ["AGENTS.md", "README.md"],
      fileClasses: Object.fromEntries(
        markedFiles.map((path) => {
          return [path, infrastructure.has(path) ? "infrastructure" : "presentation"];
        }),
      ),
      conditionalFiles: this.conditionallyScaffoldedFiles(view),
      retiredAlternates: this.retiredAlternateFiles(view),
    };
  }

  /**
   * Current marked files mapped to sibling paths that older templates wrote
   * in their place and the framework rejects alongside them. Drives the
   * managed-files boundary migration. Defaults to none; Next overrides it
   * for the `middleware.ts`/`proxy.ts` pair.
   */
  protected retiredAlternateFiles(
    _view: PatchView,
  ): Readonly<Record<string, ReadonlyArray<string>>> {
    return {};
  }

  /**
   * The subset of {@link routeFiles} that is load-bearing for the integration
   * (request boundary, proxies, plugins, type declarations). The `doctor`
   * managed-files check fails when one is missing; everything else is a
   * presentation starting point and only warns. Every patcher whose marked
   * files include plumbing must override this — Next (boundary/provider/dts),
   * Angular (proxy.conf.cjs), and Nuxt (plugins) do. The Vite SPAs' only
   * marked file is the root component (presentation); their plumbing lives in
   * `vite.config.*`, which is a config-edit merge into a user file and out of
   * the file check's reach. Defaults to none.
   */
  protected infrastructureFiles(_view: PatchView): ReadonlyArray<string> {
    return [];
  }

  /**
   * Marked files only written on some scaffolds (e.g. a framework home page
   * that setup replaces only when it created the app skeleton itself). The
   * managed-files check excludes them when no scaffold manifest recorded what
   * was actually written. Defaults to none.
   */
  protected conditionallyScaffoldedFiles(_view: PatchView): ReadonlyArray<string> {
    return [];
  }

  /**
   * User config files this patcher merges into via an `edit` op (e.g.
   * `vite.config.ts`). `eject` can't reverse an in-place merge, so it lists
   * these as manual cleanup steps. Defaults to none; patchers that edit a config
   * (React/Vue/Angular/Nuxt) override it. Next writes whole marker-bearing files
   * instead, so it has none.
   */
  protected routeConfigEdits(_view: PatchView): ReadonlyArray<string> {
    return [];
  }

  /**
   * The plan {@link patch} and {@link repair} apply to the project on disk. Defaults to {@link plan}.
   * A patcher whose ops depend on what a file holds now overrides it, so the decision is made against
   * the file as it is when the run starts.
   *
   * @param ctx - What the integration is applied with.
   * @param opts - Where the run applies, and whether it only reports.
   * @returns The plan to apply.
   */
  protected async planOn(ctx: PatchContext, _opts: PatchExecOptions): Promise<ScaffoldPlan> {
    return this.plan(ctx);
  }

  /**
   * The full file-operation plan this patcher would apply. Public so rule-family
   * unit tests can assert the planned ops directly; the generic {@link Patcher}
   * interface deliberately does not expose it (an LLM patcher has no such plan).
   */
  plan(ctx: PatchContext): ScaffoldPlan {
    return {
      ops: [...this.baseOps(ctx), ...this.routeOps(ctx)],
      summary: [this.summary(ctx)],
    };
  }

  /**
   * The framework-agnostic `.zitadel/` base files every rule patcher writes:
   * the project secret, `zitadel.json`, env templates, an empty sync state,
   * the guidance sections and the MCP client's `.mcp.json`. The `schemas/` and `flows/` directories are created empty here;
   * setup fills them from versioned local defaults after patching.
   * Pure: no filesystem or network.
   */
  private baseOps(ctx: PatchContext): ReadonlyArray<FileOp> {
    return [
      { kind: "mkdir", path: ".zitadel", mode: 0o700 },
      { kind: "mkdir", path: CONFIG_DIRECTORIES.flows },
      { kind: "mkdir", path: CONFIG_DIRECTORIES.schemas },
      { kind: "append-gitignore", rules: Project.gitignore().rules },
      {
        kind: "write",
        path: ".zitadel/secret",
        mode: 0o600,
        contents: `${stableStringify({
          project_id: ctx.project.id,
          project_secret: ctx.project.project_secret,
          preview_secret: ctx.project.preview_secret,
          primary_origins: Origins.wrap(ctx.project.origins).primary,
          preview_origins: Origins.wrap(ctx.project.origins).preview,
          created_at: ctx.project.created_at,
        })}\n`,
      },
      { kind: "write", path: "zitadel.json", contents: `${stableStringify(projectConfig(ctx))}\n` },
      {
        kind: "merge-env",
        path: ".env.example",
        comment: LOCAL_SERVER_ENV_COMMENT,
        entries: {
          ZITADEL_PROJECT_ID: "",
          ZITADEL_PROJECT_SECRET: "",
          ZITADEL_PUBLISHABLE_KEY: "",
          ZITADEL_ENVIRONMENT: "",
          ZITADEL_ISSUER: "",
          ZITADEL_URL: "",
        },
      },
      {
        kind: "merge-env",
        path: ".env.local",
        comment: LOCAL_SERVER_ENV_COMMENT,
        entries: {
          ZITADEL_PROJECT_ID: ctx.project.id,
          ZITADEL_PROJECT_SECRET: ctx.project.project_secret,
          // The publishable key: the dev proxy attaches it to the sign-in exchange, not the secret.
          ZITADEL_PUBLISHABLE_KEY: ctx.project.preview_secret,
          ZITADEL_ENVIRONMENT: "development",
          ZITADEL_ISSUER: ctx.issuer,
          ZITADEL_URL: ctx.server,
        },
      },
      // What the CLI reads, as opposed to `.env.local`, which the app reads.
      {
        kind: "merge-env",
        path: DEVELOPMENT_ENV_FILE,
        mode: 0o600,
        // The CLI's own file: a value a prompt saved here before setup ran
        // must give way to the project setup just created.
        overwrite: true,
        entries: {
          ZITADEL_URL: ctx.server,
          ZITADEL_PROJECT_ID: ctx.project.id,
          ZITADEL_PROJECT_SECRET: ctx.project.project_secret,
          ZITADEL_PUBLISHABLE_KEY: ctx.project.preview_secret,
          // The setup issuer, so the SSO recovery command (which pins
          // `--env-file .env.development.local`) resolves the local origin
          // rather than falling through to a production `ZITADEL_ISSUER` in
          // the process environment.
          ZITADEL_ISSUER: ctx.issuer,
        },
      },
      {
        kind: "write",
        path: ".zitadel/state.json",
        contents: `${stableStringify({ framework: ctx.framework.id })}\n`,
      },
      ...guidanceOps(ctx),
      ...mcpClientOps(ctx.server),
    ];
  }

  /**
   * The ops that hold the dev server to `ctx.framework.devPort`, for
   * {@link moveDevPort}. `previousPort` is the port the app is moving off: a
   * config pin still on it is rewritten, any other pin is left alone. Each
   * framework names its own, because the port lives in the dev script for
   * some and in the dev-server config for others.
   */
  protected abstract devPortOps(
    ctx: PatchContext,
    previousPort: number | undefined,
  ): ReadonlyArray<FileOp>;

  /** Framework-specific route/middleware write ops plus the SDK dependency. */
  protected abstract routeOps(ctx: PatchContext): ReadonlyArray<FileOp>;
  /** Framework-specific managed (marker-bearing) file paths, for ejection. */
  protected abstract routeFiles(view: PatchView): ReadonlyArray<string>;
  /**
   * The package-manager dependencies the integration added, surfaced in
   * `eject`'s `next_commands` so the user can uninstall them themselves.
   */
  protected abstract routeDeps(view: PatchView): ReadonlyArray<string>;
  /** One-line summary of what the integration scaffolded. */
  protected abstract summary(ctx: PatchContext): { title: string; detail: string };
}

/**
 * Guidance for humans (README) and agents (AGENTS.md): the golden journey and
 * the customize→plan→apply loop. Marker-fenced managed sections — existing
 * content is never clobbered.
 */
function guidanceOps(ctx: PatchContext): FileOp[] {
  return [
    {
      kind: "edit",
      path: "AGENTS.md",
      edit: (source) => {
        return upsertGuidanceSection(source, agentsGuidanceSection(ctx), AGENTS_HEADER);
      },
    },
    {
      kind: "edit",
      path: "README.md",
      edit: (source) => {
        return upsertGuidanceSection(source, readmeGuidanceSection(ctx), README_HEADER);
      },
    },
  ];
}

/** Reads a text file, mapping every failure to `undefined`. */
async function readTextIfExists(path: string): Promise<string | undefined> {
  try {
    return await readFile(path, "utf8");
  } catch {
    return undefined;
  }
}

/** Builds the `zitadel.json` body persisted at the project root. */
function projectConfig(ctx: PatchContext): Record<string, unknown> {
  return {
    // The copy setup writes into .zitadel/meta/, so an editor validates the
    // file offline against the CLI version that wrote it.
    $schema: PROJECT_FILE_SCHEMA_REF,
    project: ctx.project.id,
    server: resolveServerOrigin(ctx.server, ctx.defaultServer),
    framework: { id: ctx.framework.id },
    branding: { renderer: ctx.rendererId, attribution: "visible" },
    ...(ctx.preset === undefined ? {} : { preset: ctx.preset }),
    ...(ctx.useCase === undefined ? {} : { useCase: ctx.useCase }),
  };
}

/** Normalizes a server URL to its origin, falling back to `defaultServer`. */
function resolveServerOrigin(source: string, defaultServer: string): string {
  try {
    return new URL(source).origin;
  } catch {
    return defaultServer;
  }
}

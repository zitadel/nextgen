import type { ServedResource, ServedResourceKind } from "@/lib/backend";
import { ZitadelError } from "@/lib/errors";
import { mapBounded } from "@/lib/map-bounded";
import { CommandGroups } from "@/cli/commands/groups";
import type { CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { abbreviate, PublishedConfiguration } from "@/lib/publish";
import { WHAT_CHANGED } from "@/lib/suggestion";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { warnings } from "@/lib/ui";
import {
  type Change,
  DiskStore,
  type Flows,
  isJsonObject,
  isJsonValue,
  type Schemas,
  ZitadelConfig,
} from "@/lib/zitadel";
import { ChangeCommand } from "@/cli/commands/bases";
import { Telemetered } from "@/cli/telemetry/telemetered";

/**
 * What a configuration that serves two resources from one file is refused for.
 */
const SHARED_FILE_REFUSAL = {
  code: "E_CONFLICT",
  message: 'The project serves "{first}" and "{second}", which both go in {path}.',
  hint: "Rename one of them in the source configuration and deploy again, or reconcile the file by hand.",
  details: {
    path: "{path}",
    handles: "{handles}",
  },
} as const satisfies Refusal;

/**
 * The resource kinds `pull` can rebuild on disk.
 */
type PullableKind = Extract<ServedResourceKind, "schema" | "flow_definition">;

/**
 * The collection of each kind `pull` can rebuild on disk from the revision the
 * project serves, which places the revision by its handle.
 *
 * @remarks
 * Only `schema` and `flow_definition` qualify: their `revision_id` is the id
 * their read endpoint takes. A configuration also serves `branding` and `idp`,
 * but those name a revision id the per-kind read endpoints do not accept yet,
 * so a configuration that carries them is pulled for the kinds it can and
 * warns for the rest; they gain a pull path when their reads are
 * revision-addressable. A served `policy` is skipped the same way until pull
 * learns to write one.
 */
const PULLABLE = {
  schema: (config) => {
    return config.schemas;
  },
  flow_definition: (config) => {
    return config.flows;
  },
} as const satisfies Record<PullableKind, (config: ZitadelConfig) => Schemas | Flows>;

/**
 * Whether `pull` can rebuild a kind on disk.
 *
 * @param kind - The kind served.
 * @returns Whether it is one of {@link PULLABLE}'s.
 */
function isPullable(kind: ServedResourceKind): kind is PullableKind {
  return Object.hasOwn(PULLABLE, kind);
}

/**
 * A resource the project serves, as `--json` lists it.
 */
type PinnedResource = {
  readonly kind: ServedResourceKind;
  readonly handle: string;
};

/**
 * A resource written to disk, and where.
 */
type PulledResource = PinnedResource & {
  readonly path: string;
};

/**
 * How many revisions are fetched at once.
 */
const FETCH_CONCURRENCY = 8;

/**
 * What became of one served resource: the file it goes in and the change that
 * writes it, or why nothing is written.
 */
type PullOutcome =
  | { readonly kind: "pulled"; readonly resource: PulledResource; readonly change: Change }
  | { readonly kind: "skipped"; readonly resource: PinnedResource };

/**
 * The paths under the line that says what they are, for the lines under the
 * closing sentence. Listed bare in the summary box they are file names with
 * nothing naming them, so a reader has to guess whether they were written,
 * skipped or found. Empty for a pull that wrote nothing, which has no list.
 */
export function fileList(paths: readonly string[], dryRun: boolean): string[] {
  return paths.length === 0
    ? []
    : [
        dryRun ? "Files it would write:" : "Files written:",
        ...paths.map((p) => {
          return escapeControlCharacters(`  ${p}`);
        }),
      ];
}

/**
 * `zitadel pull` — rebuild `.zitadel/` from the configuration the project
 * serves, the inverse of `deploy`.
 *
 * `deploy` applies the files on disk as the project's whole configuration;
 * `pull` goes the other way, writing each revision the project serves back
 * into `.zitadel/` so the working copy matches what is live. The use case is
 * adoption: bring the live configuration into the git-tracked source of
 * truth, then edit and `deploy` again. Earlier configurations live in git, so
 * there is nothing else to pull.
 *
 * The configuration references each resource by handle, so files are written
 * by handle and the next `deploy` applies the same configuration.
 */
export default class Pull extends Telemetered(ChangeCommand) {
  static override description =
    "Rebuild your .zitadel/ files from what the project serves.\n\nWrites .zitadel/ from the revisions the live configuration holds.";
  static override group = CommandGroups.configuration;
  static override groupOrder = 3;

  static override examples = ["<%= config.bin %> pull", "<%= config.bin %> pull --dry-run"];

  /**
   * Says which files the pull would write, without writing any.
   *
   * @returns The envelope of the dry run.
   */
  protected async preview(): Promise<CommandResult> {
    const { revision, outcomes } = await this.gathered();
    const pulled = outcomes.flatMap((outcome) => {
      if (outcome.kind !== "pulled") {
        return [];
      }
      return [outcome.resource];
    });
    const skipped = outcomes.flatMap((outcome) => {
      if (outcome.kind !== "skipped") {
        return [];
      }
      return [outcome.resource];
    });

    const files = `${pulled.length} ${new Intl.PluralRules("en").select(pulled.length) === "one" ? "file" : "files"}`;

    const result = dryRunResult({
      verb: "write",
      topic: "pull",
      noun: files,
      clause: `from ${escapeControlCharacters(abbreviate(revision))}`,
      next: await this.realRun(),
    });

    return {
      ...result,
      pretty: undefined,
      data: {
        ...(result.data as object),
        revision,
        pulled,
        skipped,
      },
      summary: {
        title: result.summary.title,
        sections: [],
        lines: fileList(
          pulled.map((entry) => {
            return entry.path;
          }),
          true,
        ),
      },
    };
  }

  /**
   * Writes the served files over the working copy. Each file is written in the
   * server's canonical form, whole over the file that holds the handle, so what
   * lands is exactly what the project serves.
   *
   * @returns The envelope of the run.
   */
  protected async apply(): Promise<CommandResult> {
    const { store, revision, outcomes } = await this.gathered();
    for (const outcome of outcomes) {
      if (outcome.kind === "pulled") {
        await outcome.change.save(store, { overwrite: true });
      }
    }

    const pulled = outcomes.flatMap((outcome) => {
      if (outcome.kind !== "pulled") {
        return [];
      }
      return [outcome.resource];
    });
    const skipped = outcomes.flatMap((outcome) => {
      if (outcome.kind !== "skipped") {
        return [];
      }
      return [outcome.resource];
    });

    const files = `${pulled.length} ${new Intl.PluralRules("en").select(pulled.length) === "one" ? "file" : "files"}`;

    const title = `Pulled ${files} from ${escapeControlCharacters(abbreviate(revision))}`;

    return {
      status: "ok",
      data: {
        title,
        revision,
        pulled,
        skipped,
      },
      summary: {
        title,
        sections: [],
        lines: fileList(
          pulled.map((entry) => {
            return entry.path;
          }),
          false,
        ),
      },
      next: {
        commands: [
          this.suggest({
            id: "deploy",
            flags: { message: WHAT_CHANGED },
          }),
        ],
      },
    };
  }

  /**
   * Write each revision the project serves into `.zitadel/`. The revisions are
   * fetched together but kept in the order the server lists them, so the files
   * land in that order and the first failure in it is the one raised.
   *
   * It refuses a pull in which two served resources would be written to one
   * file, before anything is written, so the working copy stays untouched: each
   * change is computed against the configuration as it was loaded, so the
   * second write over a shared file would silently replace the first.
   *
   * @returns The store, the served revision, and what became of each resource.
   * @throws {@link ZitadelError} With `E_NOT_FOUND` when nothing is deployed,
   *   and with `E_CONFLICT` naming both handles and the file when two outcomes
   *   target the same path.
   */
  private async gathered() {
    const store = new DiskStore(this.cwd);
    const config = await ZitadelConfig.loadKinds(store, ["schemas", "flows"]);

    const configuration = await this.service(PublishedConfiguration);
    const live = await configuration.fetchLive();
    const revision = live.revision;
    if (revision === null) {
      throw new ZitadelError("E_NOT_FOUND", "Nothing is deployed to the project yet", {
        hint: `Deploy first with ${this.suggest({
          id: "deploy",
          flags: { message: WHAT_CHANGED },
        })}, then pull.`,
      });
    }

    const attempts = await mapBounded(
      live.resources,
      FETCH_CONCURRENCY,
      async (
        pointer,
      ): Promise<
        | { readonly kind: "done"; readonly outcome: PullOutcome }
        | { readonly kind: "failed"; readonly error: unknown }
      > => {
        try {
          return {
            kind: "done",
            outcome: await this.fetchOne(configuration, config, pointer),
          };
        } catch (error) {
          return {
            kind: "failed",
            error,
          };
        }
      },
    );
    const failed = attempts.find((attempt) => {
      return attempt.kind === "failed";
    });
    if (failed !== undefined) {
      throw failed.error;
    }
    const outcomes: PullOutcome[] = attempts.flatMap((attempt) => {
      return attempt.kind === "done" ? [attempt.outcome] : [];
    });
    const owners = new Map<string, PulledResource>();
    for (const outcome of outcomes) {
      if (outcome.kind !== "pulled") {
        continue;
      }
      const owner = owners.get(outcome.resource.path);
      if (owner !== undefined) {
        throw refusalError(SHARED_FILE_REFUSAL, {
          first: owner.handle,
          second: outcome.resource.handle,
          path: outcome.resource.path,
          handles: [owner.handle, outcome.resource.handle],
        });
      }
      owners.set(outcome.resource.path, outcome.resource);
    }
    for (const outcome of outcomes) {
      if (outcome.kind === "skipped") {
        warnings.report(
          `The project serves ${outcome.resource.kind} "${outcome.resource.handle}", which pull cannot rebuild locally yet; reconcile it by hand.`,
        );
      }
    }

    return {
      store,
      revision,
      outcomes,
    };
  }

  /**
   * Fetch one served revision and work out the change that writes it, without
   * writing anything.
   *
   * @remarks
   * The file is located here, before anything is written: a handle that has no
   * single file refuses the pull while the working copy is untouched.
   *
   * @param configuration - The project's served configuration.
   * @param config - The configuration on disk, as far as `pull` reads it.
   * @param pointer - The resource the project serves.
   * @returns What became of the resource.
   * @throws When the revision cannot be fetched, or its handle has no single file.
   */
  private async fetchOne(
    configuration: PublishedConfiguration,
    config: ZitadelConfig,
    pointer: ServedResource,
  ): Promise<PullOutcome> {
    const resource: PinnedResource = {
      kind: pointer.kind,
      handle: pointer.handle,
    };
    if (!isPullable(pointer.kind)) {
      return {
        kind: "skipped",
        resource,
      };
    }
    const body = await configuration.fetchRevision(pointer.kind, pointer.revision_id);
    if (!isJsonValue(body) || !isJsonObject(body)) {
      return {
        kind: "skipped",
        resource,
      };
    }
    const collection = PULLABLE[pointer.kind](config);
    const change = collection.placeRevision(pointer.handle, body);
    return {
      kind: "pulled",
      resource: {
        ...resource,
        path: collection.locate(pointer.handle),
      },
      change,
    };
  }
}

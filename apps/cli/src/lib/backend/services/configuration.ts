import { CfgConflictError, RelRevokedError } from "@zitadel/api/generated/errors";
import type {
  GetConfiguration200,
  GetConfiguration200ResourcesItem,
  GetConfiguration200ResourcesItemKind,
  SetConfiguration200ChangesItem,
  SetConfiguration409,
  SetConfigurationBody,
} from "@zitadel/api/generated/model";
import { z } from "zod";

import { ApiService } from "@/lib/backend/api-service";
import type { ZitadelClient } from "@/lib/backend/client";
import { ConflictError, UnavailableError } from "@/lib/backend/errors";

/** What a project's primary origins serve, as a read returns it. */
export type LiveConfiguration = Readonly<GetConfiguration200>;

/** One resource the project serves: its kind, its handle and the revision. */
export type ServedResource = Readonly<GetConfiguration200ResourcesItem>;

/** The kinds of resource a configuration holds. */
export type ServedResourceKind = GetConfiguration200ResourcesItemKind;

/** One resource an apply added, changed or removed. */
type ConfigurationChange = Readonly<SetConfiguration200ChangesItem>;

/**
 * What applying a bundle takes: the bundle, a message and the commit it was
 * built from, and the revision the project must still serve.
 */
export type ApplyInput = Readonly<
  Pick<SetConfigurationBody, "bundle" | "message" | "git_sha" | "git_dirty"> & {
    /**
     * The revision the change was prepared against, `null` for a project
     * nothing was applied to. Left out, the apply replaces whatever is live.
     */
    expectedRevision?: string | null;
  }
>;

/**
 * What an apply made live: the revision the project serves and the primary
 * origins it is live on. `changed` is false when the project served the
 * bundle already.
 */
export type Applied = Readonly<{
  revision: string;
  origins: readonly string[];
  previousRevision: string | null;
  changed: boolean;
  changes: readonly ConfigurationChange[];
}>;

/**
 * What applying a bundle over an expected revision came to.
 *
 * `deployed` means the project serves the bundle.
 * `raced` means the project no longer serves the revision the change was
 * prepared against, so nothing was written; `current` is the revision it
 * serves, `null` for none, and undefined when the answer did not say.
 */
export type ApplyResult = Readonly<
  | ({ outcome: "deployed" } & Applied)
  | {
      outcome: "raced";
      current: string | null | undefined;
    }
>;

/**
 * The revision a `cfg.conflict` answer names. The generated client types the
 * 409 body but, as every error body, does not validate it, so the answer is
 * checked here before it is trusted.
 */
const MovedBody = z.object({
  details: z.object({
    revision: z.string().min(1).nullable(),
  }),
}) satisfies z.ZodType<Pick<SetConfiguration409, "details">>;

/**
 * The configuration one project serves: reading its revision, and applying a
 * bundle to it in one step.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway. Bound to one project at construction, so a call carries only
 * what is specific to it.
 */
export class ConfigurationService extends ApiService {
  private readonly projectId: string;

  /**
   * Bind the service to a client and the project every call concerns.
   *
   * @param client - The client every call goes through.
   * @param projectId - The project every call concerns.
   */
  constructor(client: ZitadelClient, projectId: string) {
    super(client);
    this.projectId = projectId;
  }

  /**
   * Read what the project's primary origins serve.
   *
   * @returns The revision and each resource it serves; the revision is `null`
   *   for a project nothing was applied to.
   */
  async get(): Promise<LiveConfiguration> {
    return this.client.getConfiguration(this.projectId);
  }

  /**
   * Apply a bundle to a project nothing has been applied to yet. No guard is
   * sent, there being nothing to race with.
   *
   * @param input - The bundle, its message and commit.
   * @returns What is live.
   */
  async applyFirst(input: Omit<ApplyInput, "expectedRevision">): Promise<Applied> {
    return this.send(input);
  }

  /**
   * Make a bundle the whole configuration the primary origins serve
   * (`PUT /configuration`). The server builds it and makes it live in one
   * transaction, so the project serves all of it or nothing changed.
   *
   * @param input - The bundle, its message and commit, and the guard.
   * @returns Whether it deployed or lost a race.
   * @throws BackendError for any failure but the race.
   */
  async apply(input: ApplyInput): Promise<ApplyResult> {
    try {
      return { outcome: "deployed", ...(await this.send(input)) };
    } catch (error) {
      if (error instanceof ConflictError && error.cause instanceof CfgConflictError) {
        const moved = MovedBody.safeParse(error.body);
        return {
          outcome: "raced",
          current: moved.success ? moved.data.details.revision : undefined,
        };
      }
      throw error;
    }
  }

  /**
   * Send the apply and read what it made live.
   *
   * @param input - The bundle, its message and commit, and the guard.
   * @returns What is live.
   */
  private async send(input: ApplyInput): Promise<Applied> {
    const { expectedRevision, ...body } = input;
    const result = await this.client
      .setConfiguration(this.projectId, {
        ...body,
        // Left out, not null: null asks for a project nothing was applied to.
        ...(expectedRevision === undefined ? {} : { expected_revision: expectedRevision }),
      })
      .catch((error: unknown) => {
        // Releases revoked before they left the API stay revoked, and this
        // content builds back to one of them.
        if (error instanceof ConflictError && error.cause instanceof RelRevokedError) {
          throw new ConflictError(
            "This configuration was revoked once and cannot be served again",
            {
              refused: "backend-configuration-revoked",
              cause: error,
            },
          );
        }
        throw error;
      });
    if (result.revision === null) {
      // Only a dry run leaves these out, and this asks for none.
      throw new UnavailableError(
        "The server applied the configuration and did not name what it made live",
      );
    }
    return {
      revision: result.revision,
      origins: result.origins,
      previousRevision: result.previous_revision,
      changed: result.changed,
      changes: result.changes,
    };
  }
}

import {
  IntegrityVersionConflictError,
  IntegrityWouldBreakError,
  IntegrityWouldOverwriteError,
} from "@zitadel/api/generated/errors";
import type {
  GetConfiguration200,
  GetConfiguration200ResourcesItem,
  GetConfiguration200ResourcesItemKind,
  PublishConfiguration200ChangesItem,
  PublishConfiguration200WarningsItem,
  PublishConfigurationBody,
} from "@zitadel/api/generated/model";
import { z } from "zod";

import { ApiService } from "@/lib/backend/api-service";
import type { ZitadelClient } from "@/lib/backend/client";
import { BackendError } from "@/lib/backend/errors";

/** What a project's primary origins serve, as a read returns it. */
export type LiveConfiguration = Readonly<GetConfiguration200>;

/** One resource the project serves: its kind, its handle and the revision. */
export type ServedResource = Readonly<GetConfiguration200ResourcesItem>;

/** The kinds of resource a configuration holds. */
export type ServedResourceKind = GetConfiguration200ResourcesItemKind;

/** One resource an apply added or changed. */
type ConfigurationChange = Readonly<PublishConfiguration200ChangesItem>;

/**
 * What the live configuration breaks that did not refuse the apply: a
 * resource the change left unfit, or a requirement of the authentication
 * policy.
 */
type ConfigurationWarning = Readonly<PublishConfiguration200WarningsItem>;

/**
 * What applying a bundle takes: the bundle, a message and the commit it was
 * built from, the version the project must still serve, whether to
 * overwrite what was changed outside the files, and whether a warning
 * refuses it.
 */
export type ApplyInput = Readonly<
  Pick<
    PublishConfigurationBody,
    "bundle" | "message" | "git_sha" | "git_dirty" | "force" | "strict"
  > & {
    /**
     * The version the change was prepared against. `null` for a project
     * nothing was saved to, and left out, the apply is not guarded.
     */
    expectedVersion?: string | null;
  }
>;

/**
 * What an apply made live: the version the project serves and the primary
 * origins it is live on. `changed` is false when the project served the
 * bundle already.
 */
export type Applied = Readonly<{
  version: string;
  origins: readonly string[];
  changed: boolean;
  changes: readonly ConfigurationChange[];
  warnings: readonly ConfigurationWarning[];
}>;

/** One resource a refused apply names: what it would break or overwrite. */
export type RefusedResource = Readonly<z.infer<typeof Failure>>;

/**
 * What applying a bundle over an expected version came to.
 *
 * `deployed` means the project serves the bundle.
 * `raced` means the project no longer serves the version the change was
 * prepared against, so nothing was written; `current` is the version it
 * serves, undefined when the answer did not say.
 * `overwrites` means the bundle would overwrite resources changed through the
 * API or the console since the files last saved them, so nothing was written.
 * `refused` means the bundle breaks what `failures` names, so nothing was
 * written.
 */
export type ApplyResult = Readonly<
  | ({ outcome: "deployed" } & Applied)
  | { outcome: "raced"; current: string | undefined }
  | { outcome: "overwrites"; resources: readonly RefusedResource[] }
  | { outcome: "refused"; failures: readonly RefusedResource[] }
>;

/** One resource a refusal names, as `details.details.failures` holds it. */
const Failure = z.object({
  resource: z.string(),
  rule: z.string(),
  field: z.string().optional(),
  message: z.string(),
});

/**
 * What a refusal's body carries. The generated client types an error body
 * loosely and, as every error body, does not validate it, so the answer is
 * checked here before it is trusted.
 */
const RefusalBody = z.object({
  details: z.object({
    details: z
      .object({
        failures: z.array(Failure).optional(),
        version: z.string().min(1).optional(),
      })
      .optional(),
  }),
});

/**
 * The configuration one project serves: reading its version, and applying a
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
   * @returns The version and each resource it serves; the version is `null`
   *   for a project nothing was saved to.
   */
  async get(): Promise<LiveConfiguration> {
    return this.client.getConfiguration(this.projectId);
  }

  /**
   * Apply a bundle to a project nothing has been saved to yet. No guard is
   * sent, there being nothing to race with.
   *
   * @param input - The bundle, its message and commit.
   * @returns What is live.
   * @throws BackendError for any refusal, the bundle's own included.
   */
  async applyFirst(
    input: Omit<ApplyInput, "expectedVersion" | "force" | "strict">,
  ): Promise<Applied> {
    return this.send(input);
  }

  /**
   * Save the resources of a bundle and make them live
   * (`POST /projects/{id}/apply`). The server saves all of them or none, and
   * keeps every resource the bundle does not hold.
   *
   * @param input - The bundle, its message and commit, the guard, and whether
   *   to overwrite.
   * @returns Whether it deployed, lost a race, would overwrite, or was refused.
   * @throws BackendError for any other failure.
   */
  async apply(input: ApplyInput): Promise<ApplyResult> {
    try {
      return { outcome: "deployed", ...(await this.send(input)) };
    } catch (error) {
      if (!(error instanceof BackendError)) {
        throw error;
      }
      const body = RefusalBody.safeParse(error.body);
      const details = body.success ? body.data.details.details : undefined;
      if (error.cause instanceof IntegrityVersionConflictError) {
        return { outcome: "raced", current: details?.version };
      }
      if (error.cause instanceof IntegrityWouldOverwriteError && details?.failures) {
        return { outcome: "overwrites", resources: details.failures };
      }
      if (error.cause instanceof IntegrityWouldBreakError && details?.failures) {
        return { outcome: "refused", failures: details.failures };
      }
      throw error;
    }
  }

  /**
   * Send the apply and read what it made live.
   *
   * @param input - The bundle, its message and commit, the guard, and whether
   *   to overwrite.
   * @returns What is live.
   */
  private async send(input: ApplyInput): Promise<Applied> {
    const { expectedVersion, ...body } = input;
    const result = await this.client.publishConfiguration(this.projectId, {
      ...body,
      // A project nothing was saved to has no version to guard with.
      ...(typeof expectedVersion === "string" ? { expected_version: expectedVersion } : {}),
    });
    return {
      version: result.version,
      origins: result.origins,
      changed: result.changed,
      changes: result.changes,
      warnings: result.warnings,
    };
  }
}

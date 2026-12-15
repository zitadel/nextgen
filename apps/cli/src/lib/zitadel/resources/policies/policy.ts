import { basename } from "node:path";

import { policyConfigSchema } from "@zitadel/config/schemas";

import type { BrokenFile } from "@/lib/zitadel/resources/broken";
import {
  ConfigDocument,
  type DocumentContract,
  type DocumentFile,
  type ReadableFile,
  type DocumentStatus,
} from "@/lib/zitadel/resources/document";
import {
  POLICY_FILE_SUFFIX,
  type PolicyFileName,
  type PolicyConfig,
  type PolicyName,
  type PolicyValue,
} from "@/lib/zitadel/resources/policies/types";
import type { Issue, ValidationContext } from "@/lib/zitadel/rules/types";
import type { ConfigStore } from "@/lib/zitadel/storage/types";
import type { JsonObject } from "@/lib/zitadel/types";

/**
 * A policy under `.zitadel/policies/` (ADR 066): the rules of one
 * policy, in a file named after the policy.
 */
export class Policy extends ConfigDocument<PolicyValue> {
  /**
   * The contract a policy is held to; a file it refuses is broken, with one
   * `contract/policy` finding per refusal.
   */
  static readonly CONTRACT: DocumentContract<typeof policyConfigSchema> = {
    kind: "policy",
    rule: "contract/policy",
    schema: policyConfigSchema,
  };

  /**
   * What kind of document this is: a policy.
   */
  readonly kind = "policy";

  /**
   * Hold a policy the policy contract took.
   *
   * @param file - The project-relative path and the body as written.
   * @param value - What the contract parsed the body to.
   * @param status - Where it stands against the file on disk.
   */
  protected constructor(file: DocumentFile, value: PolicyValue, status: DocumentStatus) {
    super(file, value, status);
  }

  /**
   * Read a policy file: the policy, or the broken file it is.
   *
   * @param file - The file.
   * @returns The policy, marked as read, or the broken file.
   */
  static read(file: ReadableFile): Policy | BrokenFile {
    return Policy.readFile(Policy.CONTRACT, file, (value, parsed) => {
      return new Policy(parsed, value, "read");
    });
  }

  /**
   * Take a policy as read.
   *
   * @param file - The file.
   * @returns The policy, marked as read.
   * @throws {@link BrokenFilesError} When the policy contract refuses the body.
   */
  static of(file: DocumentFile): Policy {
    return new Policy(file, Policy.parseFile(Policy.CONTRACT, file), "read");
  }

  /**
   * A new policy, not yet written: saving it never replaces a file already
   * there.
   *
   * @param file - Where it goes, and what it holds.
   * @returns The policy, marked as created.
   * @throws {@link BrokenFilesError} When the policy contract refuses the body.
   */
  static create(file: DocumentFile): Policy {
    return new Policy(file, Policy.parseFile(Policy.CONTRACT, file), "created");
  }

  /**
   * The name a policy file must have, so one file holds one policy's
   * policy.
   *
   * @param name - The name of the policy.
   * @returns The policy name followed by `.json`.
   */
  static fileName<Name extends string>(name: Name): PolicyFileName<Name> {
    return `${name}${POLICY_FILE_SUFFIX}`;
  }

  /**
   * The name of the policy.
   *
   * @returns The policy name, as the policy contract types it.
   */
  get name(): PolicyName {
    return this.value.policy;
  }

  /**
   * The rules of the policy.
   *
   * @returns The rules, as the policy contract types them.
   */
  get config(): PolicyConfig {
    return this.value.config;
  }

  /**
   * What else is wrong with the policy on its own, beyond what its contract
   * refuses: a file name that is not its policy's.
   *
   * @param _context - Unused: the policy checks need nothing beyond the file.
   * @returns The `contract/policy` finding; none when the policy is sound.
   */
  override check(_context: ValidationContext): readonly Issue[] {
    const name = this.name;
    const expected = Policy.fileName(name);
    if (basename(this.path) !== expected) {
      return [
        this.makeIssue(
          "contract/policy",
          `holds the ${name} policy, so it must be named ${expected}`,
        ),
      ];
    }
    return [];
  }

  /**
   * The body the server receives: the policy name and its rules.
   *
   * @remarks
   * Loose like every document's wire body; {@link name} and
   * {@link config} are the typed parts.
   *
   * @param _store - Unused: a policy holds no `$file` references.
   * @returns The body without the editor-only `$schema` pointer.
   */
  toWireBody(_store: ConfigStore): JsonObject {
    return this.contractBody;
  }
}

import { Args } from "@oclif/core";
import { z } from "zod";

import { DomainService } from "@/lib/backend";
import { VerifyProjectDomainParams } from "@/lib/backend/schemas";
import { servedAt } from "@/cli/commands/domain/shared";
import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { type Refused, taken } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { ChangeCommand } from "@/cli/commands/bases";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** The domain `domain verify` verifies, as the API spells a domain id. */
const DOMAIN_ID: Refused<string> = {
  schema: z.string().trim().pipe(VerifyProjectDomainParams.shape.domain_id),
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "List the domains to find one.",
    next: [{ id: "domain:list" }],
    details: {
      argument: "{input}",
    },
  },
};

/** How a domain whose DNS record is not there yet is refused. */
const NOT_PROVEN_REFUSAL = {
  code: "E_CONFLICT",
  message: "DNS does not hold the record {name} with its value",
  hint: "Create a {type} record named {name} with the value {value}, then verify again. A new record can take a few minutes to be visible.",
  details: {
    domain_id: "{id}",
    dns_records: "{records}",
  },
} as const satisfies Refusal;

/**
 * `zitadel domain verify <domain_id>` — have the server look for the DNS
 * record that proves a custom domain.
 *
 * Verifying a verified domain changes nothing.
 */
export default class DomainVerify extends Telemetered(ChangeCommand) {
  static override description = "Verify a custom domain by its DNS record.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 3;

  static override examples = ["<%= config.bin %> domain verify dom_01KWH9D4R2V7F0N9WD3P2E4YM8"];
  static override args = {
    domain_id: Args.custom<string>({ parse: taken(DOMAIN_ID) })({
      required: true,
      description: "The domain to verify.",
    }),
  };

  /**
   * Says which domain would be verified, without connecting.
   *
   * @param input - The flags and arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args }: Admitted<typeof DomainVerify>): Promise<CommandResult> {
    return dryRunResult({
      verb: "verify",
      topic: "domain",
      id: args.domainId,
      next: await this.realRun(),
    });
  }

  /**
   * Verifies the domain.
   *
   * @param input - The flags and arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args }: Admitted<typeof DomainVerify>): Promise<CommandResult> {
    const verification = await (await this.service(DomainService)).verify(args.domainId);
    if (verification.outcome === "not-proven") {
      const { record } = verification;
      throw refusalError(NOT_PROVEN_REFUSAL, {
        type: record.type,
        name: record.name,
        value: record.value,
        id: args.domainId,
        records: [record],
      });
    }
    const { domain } = verification;
    const title = `Verified ${escapeControlCharacters(domain.hostname)}`;
    return {
      status: "ok",
      data: { title, ...domain },
      summary: { title, ...servedAt(domain) },
    };
  }
}

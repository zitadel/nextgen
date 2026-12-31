import { type DnsRecord, DomainService } from "@/lib/backend";
import { servedAt } from "@/cli/commands/domain/shared";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { ChangeCommand } from "@/cli/commands/bases";
import { Telemetered } from "@/cli/telemetry/telemetered";

/**
 * A DNS record on one line, as a person copies it into a provider's form.
 *
 * @param record - The record to spell out.
 * @returns The line.
 */
function line(record: DnsRecord): string {
  return escapeControlCharacters(`${record.type}  ${record.name}  ${record.value}`);
}

/**
 * `zitadel domain add <hostname>` — add a custom domain to the project.
 *
 * It answers the DNS record to create. The domain stays pending until
 * `zitadel domain verify` finds that record. A domain with nothing to prove,
 * such as app.localhost on a local server, is verified at once.
 */
export default class DomainAdd extends Telemetered(ChangeCommand) {
  static override description = "Add a custom domain and show the DNS record that proves it.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 3;

  static override examples = ["<%= config.bin %> domain add auth.acme.com"];
  static override args = {
    hostname: nonBlankArg({
      required: true,
      description: "The hostname to add, such as auth.acme.com.",
    }),
  };

  /**
   * Says which hostname would be added, without adding it or connecting.
   *
   * @param input - The flags and arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args }: Admitted<typeof DomainAdd>): Promise<CommandResult> {
    return dryRunResult({
      verb: "add",
      topic: "domain",
      id: args.hostname,
      next: await this.realRun(),
    });
  }

  /**
   * Adds the hostname.
   *
   * @param input - The flags and arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args }: Admitted<typeof DomainAdd>): Promise<CommandResult> {
    const domain = await (await this.service(DomainService)).add(args.hostname);
    const hostname = escapeControlCharacters(domain.hostname);
    if (domain.status === "verified") {
      const title = `${hostname} is verified`;
      return {
        status: "ok",
        data: { title, ...domain },
        summary: { title, ...servedAt(domain) },
      };
    }
    const title = `Added ${hostname}`;
    return {
      status: "ok",
      data: { title, ...domain },
      summary: {
        title,
        sections: [],
        lines: ["Create this record at your DNS provider, then verify the domain:"].concat(
          domain.dns_records.map(line),
        ),
      },
      next: {
        commands: [this.suggest({ id: "domain:verify", args: { domainId: domain.id } })],
      },
    };
  }
}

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

/** What a person has to know before others sign in on a name the server gave. */
const GIVEN_WARNING =
  "A passkey made on this name does not work on a hostname of your own later. If you will have one, add it before people sign up.";

/**
 * `zitadel domain add [hostname]` — add a domain for the project's login.
 *
 * It answers the DNS records to create. The domain stays pending until
 * `zitadel domain verify` finds the one that proves it. A domain with nothing
 * to prove is verified at once: the name the server gives a project that names
 * no hostname, or app.localhost on a local server.
 */
export default class DomainAdd extends Telemetered(ChangeCommand) {
  static override description = "Add a custom domain and show the DNS records it needs.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 3;

  static override examples = [
    "<%= config.bin %> domain add auth.acme.com",
    "<%= config.bin %> domain add",
  ];
  static override args = {
    hostname: nonBlankArg({
      description:
        "The hostname to add, such as auth.acme.com. Leave it out for the name the server gives the project.",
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
      clause:
        args.hostname === undefined ? "with the name the server gives the project" : undefined,
      next: await this.realRun(),
    });
  }

  /**
   * Adds the hostname, or asks for the server's name for the project.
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
        ...(args.hostname === undefined ? { warnings: [GIVEN_WARNING] } : {}),
      };
    }
    const title = `Added ${hostname}`;
    return {
      status: "ok",
      data: { title, ...domain },
      summary: {
        title,
        sections: [],
        lines: ["Create this at your DNS provider, then verify the domain:"].concat(
          domain.dns_records.map(line),
        ),
      },
      next: {
        commands: [this.suggest({ id: "domain:verify", args: { domainId: domain.id } })],
      },
    };
  }
}

import { isAbsolute, relative, resolve, sep } from "node:path";

import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import type { ZitadelClient } from "@/lib/backend";
import { File } from "@/lib/folder";
import { type LoginToUpdate, reasonLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

/** The kind each folder under `.zitadel/` holds, as a Login names its resources. */
const KIND_OF_FOLDER = {
  schemas: "schema",
  flows: "flow_definition",
  idps: "idp",
  policies: "policy",
  branding: "branding",
} as const;

type Kind = (typeof KIND_OF_FOLDER)[keyof typeof KIND_OF_FOLDER];

/** The schema a flow file follows when it names none. */
const FLOW_SCHEMA_URI = "https://zitadel.com/schemas/v1/flow-definition.json";

/** How `apply` names the saved resource of each kind. */
const KIND_IN_WORDS = {
  schema: "the schema",
  flow_definition: "the flow",
  idp: "the identity provider",
  policy: "the policy",
  branding: "the branding",
} as const satisfies Record<Kind, string>;

/** How a file that is not a resource under `.zitadel/` is refused. */
const NOT_A_RESOURCE_REFUSAL = {
  code: "E_VALIDATION",
  message: "{file} is not a resource file under .zitadel/",
  hint: "Name a file in .zitadel/schemas, flows, idps, policies or branding.",
} as const satisfies Refusal;

/**
 * The `apply` command: save one resource file. Nothing is live yet: the
 * command lists the Logins that have not taken the change, each with the
 * command that updates it or with the reasons an update would fail.
 */
export default class Apply extends Telemetered(ChangeCommand) {
  static override description =
    "Save one resource file.\n\nSaves the file to the project. Nothing a Login serves changes: the command lists each Login that has not taken the change yet, with the command that updates it, or with the reasons an update would fail.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 6;

  static override examples = ["<%= config.bin %> apply .zitadel/schemas/end-user.json"];
  static override args = {
    file: nonBlankArg({ required: true, description: "The resource file to save." }),
  };

  /**
   * Says which file would be saved, without saving it.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ args }: Admitted<typeof Apply>): Promise<CommandResult> {
    const { kind } = await this.read(args.file);
    const title = `Would save ${args.file} as a ${kind}. Nothing was saved.`;

    return { status: "ok", data: { title }, summary: { title, sections: [] } };
  }

  /**
   * Saves the file and lists the Logins that have not taken the change yet.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({ args }: Admitted<typeof Apply>): Promise<CommandResult> {
    const { kind, document } = await this.read(args.file);
    const { client, projectId } = await this.connect();
    const saved = (await this.save(client, projectId, kind, document)) as {
      logins_to_update?: readonly LoginToUpdate[];
    };
    const waiting = saved.logins_to_update ?? [];
    const width = Math.max(0, ...waiting.map(({ login }) => login.length)) + 2;
    const lines: string[] = [];
    const commands: ReturnType<typeof this.suggest>[] = [];
    for (const login of waiting) {
      const name = escapeControlCharacters(login.login.padEnd(width));
      if (login.update === "would_succeed") {
        const command = this.suggest({ id: "logins:update", args: { slug: login.login } });
        commands.push(command);
        lines.push(`${name}update would succeed    ${command}`);
        continue;
      }
      lines.push(`${name}update would fail`, ...reasonLines(login.reasons, width + 2));
      if (login.only_would_succeed !== undefined) {
        const command = this.suggest({
          id: "logins:update",
          args: { slug: login.login },
          flags: { only: [...login.only_would_succeed] },
        });
        commands.push(command);
        lines.push(
          `${" ".repeat(width)}updating only ${KIND_IN_WORDS[kind]} would succeed`,
          `${" ".repeat(width + 2)}${command}`,
        );
      }
    }
    const title =
      waiting.length === 0 ? "Saved. No Login uses it yet." : "Saved. Nothing is live yet.";

    return {
      status: "ok",
      data: { title, logins_to_update: waiting },
      summary: { title, sections: [], lines },
      next: { commands },
    };
  }

  /**
   * Reads the file and the kind its folder gives it.
   *
   * @param file - The file the run named.
   * @returns The kind and the document, without its `$schema`.
   * @throws {ZitadelError} When the file is not a resource under `.zitadel/`.
   */
  private async read(
    file: string,
  ): Promise<{ kind: Kind; document: Record<string, unknown>; schema?: string }> {
    const path = isAbsolute(file) ? file : resolve(this.cwd, file);
    const [folder] = relative(resolve(this.cwd, ".zitadel"), path).split(sep);
    const kind = KIND_OF_FOLDER[folder as keyof typeof KIND_OF_FOLDER];
    const text = await File.of(path).readIfExists();
    if (kind === undefined || text === undefined) {
      throw refusalError(NOT_A_RESOURCE_REFUSAL, { file });
    }
    const { $schema: _, ...document } = JSON.parse(text) as Record<string, unknown>;

    return { kind, document };
  }

  /**
   * Saves the document with the request its kind takes.
   *
   * @param client - The project's client.
   * @param projectId - The project.
   * @param kind - The resource's kind.
   * @param document - The file's content.
   * @returns What the server answered.
   */
  private async save(
    client: ZitadelClient,
    projectId: string,
    kind: Kind,
    document: Record<string, unknown>,
  ): Promise<unknown> {
    switch (kind) {
      case "schema": {
        return client.publishSchema(projectId, document as never);
      }
      case "flow_definition": {
        return client.publishFlowDefinition(projectId, {
          schema_uri: FLOW_SCHEMA_URI,
          flow_definition: document,
        } as never);
      }
      case "idp": {
        return client.publishIdp(projectId, { idp: document } as never);
      }
      case "policy": {
        return client.publishPolicy(projectId, document as never);
      }
      case "branding": {
        return client.publishBranding(projectId, document as never);
      }
    }
  }
}

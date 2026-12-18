import { readdir, readFile, stat } from "node:fs/promises";
import { basename, isAbsolute, join, relative, resolve, sep } from "node:path";

import { Flags } from "@oclif/core";

import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { loginRefusal, reasonLines } from "@/lib/login-updates";
import { escapeControlCharacters } from "@/lib/terminal-text";

/** The folders of `.zitadel/` whose resources every Login can use. */
const SHARED_FOLDERS = ["schemas", "idps", "policies", "branding"] as const;

/** How `apply` names a saved resource by its kind. */
const KIND_IN_WORDS: Readonly<Record<string, string>> = {
  schema: "the schema",
  flow_definition: "the flow",
  idp: "the identity provider",
  policy: "the policy",
  branding: "the branding",
};

/** How a path that holds nothing `apply` saves is refused. */
const NOT_A_RESOURCE_REFUSAL = {
  code: "E_VALIDATION",
  message: "{path} holds no resource file under .zitadel/",
  hint: "Name a file or a folder in .zitadel/schemas, idps, policies, branding, applications or logins/<login>. A flow belongs in .zitadel/logins/<login>/flows.",
} as const satisfies Refusal;

/** How a file that is not JSON is refused. */
const NOT_JSON_REFUSAL = {
  code: "E_VALIDATION",
  message: "{file} is not a JSON document",
} as const satisfies Refusal;

/** How a folder the server refuses to save is reported, with the reasons. */
const NOT_SAVED_REFUSAL = {
  code: "E_VALIDATION",
  message: "Nothing was saved.{reasons}",
  hint: "Fix the files listed, then apply again.",
} as const satisfies Refusal;

/** How `--all-or-nothing` reports that it updated no Login. */
const NONE_UPDATED_REFUSAL = {
  code: "E_VALIDATION",
  message: "The folder was saved. No Login was updated.{logins}",
  hint: "Save a fix for what is listed, then apply again.",
} as const satisfies Refusal;

/** How `--all-or-nothing` without `--update` is refused. */
const NEEDS_UPDATE_REFUSAL = {
  code: "E_VALIDATION",
  message: "--all-or-nothing goes with --update",
} as const satisfies Refusal;

type Document = Record<string, unknown>;

/** What `apply` sends: the folder, or the part of it the run named. */
interface Folder {
  bundle: { schemas: Document[]; idps: Document[]; policies: Document[]; branding?: Document };
  logins: { slug: string; name?: string; flows: Document[] }[];
  applications: { application: Document; login?: string | null; origins?: string[] }[];
  /** How many files were read. */
  files: number;
}

interface LoginReason {
  resource?: string;
  rule: string;
  field?: string;
  message?: string;
}

/** What the server answers to an apply. */
interface Applied {
  saved: string[];
  logins: {
    login: {
      slug: string;
      version: string;
      updates: { resource: string; update: "would_succeed" | "would_fail" }[];
      update: "would_succeed" | "would_fail";
      reasons?: LoginReason[];
    };
    created: boolean;
    updated: boolean;
    changed: string[];
  }[];
  applications: {
    application: string;
    set: boolean;
    login?: string;
    origins: string[];
    reasons?: LoginReason[];
  }[];
  not_in_folder: string[];
  updates_refused: boolean;
}

/**
 * The `apply` command: save the `.zitadel/` folder, or a part of it, in one
 * request. Nothing is live until a Login is updated, which `--update` does in
 * the same run.
 */
export default class Apply extends Telemetered(ChangeCommand) {
  static override description =
    "Save the .zitadel/ folder.\n\nSaves every changed file of .zitadel/ in one request: the shared resources, each Login under logins/<login>/ with its flows, and the applications. A Login whose folder is new is created. A file that did not change saves nothing. Nothing a Login serves changes: the command says per Login whether an update would succeed, or the reasons it would fail. --update updates the Logins in the same run and then sets each application's Login and origins. Name a file or a Login's folder to save only that. Nothing is ever deleted.";
  // Listed only for a project in the pinned_logins mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 6;

  static override examples = [
    "<%= config.bin %> apply",
    "<%= config.bin %> apply --update",
    "<%= config.bin %> apply --update --all-or-nothing",
    "<%= config.bin %> apply .zitadel/logins/main",
    "<%= config.bin %> apply .zitadel/schemas/end-user.json",
  ];
  static override args = {
    path: nonBlankArg({ description: "A file or a Login's folder to save alone." }),
  };

  static override flags = {
    update: Flags.boolean({
      description: "Update every Login after saving. A Login whose update would fail is skipped.",
      default: false,
    }),
    "all-or-nothing": Flags.boolean({
      description: "With --update, update no Login when the update of one would fail.",
      default: false,
    }),
  };

  /**
   * Says what would be saved and whether each Login's update would succeed.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview(input: Admitted<typeof Apply>): Promise<CommandResult> {
    return this.send(input, true);
  }

  /**
   * Saves the folder and reports each Login.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply(input: Admitted<typeof Apply>): Promise<CommandResult> {
    return this.send(input, false);
  }

  /**
   * Sends the folder, or the named part of it.
   *
   * @param input - The flags and arguments the command accepts.
   * @param dryRun - Whether to check only.
   * @returns The envelope.
   * @throws {ZitadelError} When the server refuses the folder, or `--all-or-nothing` updated no Login.
   */
  private async send(
    { args, flags }: Admitted<typeof Apply>,
    dryRun: boolean,
  ): Promise<CommandResult> {
    if (flags.allOrNothing && !flags.update) {
      throw refusalError(NEEDS_UPDATE_REFUSAL, {});
    }
    const folder = await this.read(args.path);
    const { client, projectId } = await this.connect();
    const { files: _, ...body } = folder;
    const applied = (await client
      .publishLogins(projectId, {
        ...body,
        complete: args.path === undefined,
        update: flags.update,
        all_or_nothing: flags.allOrNothing,
        dry_run: dryRun,
      } as never)
      .catch((error: unknown) => {
        const refusal = loginRefusal(error);
        if (refusal?.code !== "integrity.would_break") {
          throw error;
        }
        throw refusalError(
          { ...NOT_SAVED_REFUSAL, details: { reasons: refusal.reasons } },
          { reasons: `\n${reasonLines(refusal.reasons).join("\n")}` },
        );
      })) as Applied;

    const width = Math.max(0, ...applied.logins.map(({ login }) => login.slug.length)) + 2;
    const lines: string[] = [];
    const commands: ReturnType<typeof this.suggest>[] = [];
    for (const entry of applied.logins) {
      const { login } = entry;
      const name = escapeControlCharacters(login.slug.padEnd(width));
      if (entry.updated) {
        lines.push(
          escapeControlCharacters(`${name}updated. It now serves: ${entry.changed.join(", ")}.`),
        );
        continue;
      }
      if (login.version !== "" && login.updates.length === 0) {
        lines.push(`${name}up to date`);
        continue;
      }
      if (login.update === "would_succeed") {
        const command = this.suggest({ id: "logins:update", args: { slug: login.slug } });
        commands.push(command);
        lines.push(`${name}update would succeed    ${command}`);
        continue;
      }
      lines.push(`${name}update would fail`, ...reasonLines(login.reasons, width + 2));
      for (const update of login.updates) {
        if (update.update !== "would_succeed" || !applied.saved.includes(update.resource)) {
          continue;
        }
        const command = this.suggest({
          id: "logins:update",
          args: { slug: login.slug },
          flags: { only: [update.resource] },
        });
        commands.push(command);
        const kind = KIND_IN_WORDS[update.resource.split("/")[0] ?? ""] ?? update.resource;
        lines.push(
          `${" ".repeat(width)}updating only ${kind} would succeed`,
          `${" ".repeat(width + 2)}${command}`,
        );
      }
    }
    if (applied.saved.length > 0) {
      lines.push("", dryRun ? "Would save:" : "Saved:");
      for (const resource of applied.saved) {
        lines.push(escapeControlCharacters(`  ${resource}`));
      }
    }
    if (applied.applications.length > 0) {
      lines.push("", "Applications:");
      const widest = Math.max(...applied.applications.map(({ application }) => application.length));
      for (const application of applied.applications) {
        const slug = escapeControlCharacters(application.application.padEnd(widest));
        const origins =
          application.origins.length === 0 ? "" : ` on ${application.origins.join(", ")}`;
        if (!application.set) {
          lines.push(
            escapeControlCharacters(
              `  ${slug}  could not set the Login ${application.login ?? ""}`.trimEnd(),
            ),
            ...reasonLines(application.reasons, 6),
          );
          continue;
        }
        const uses =
          application.login === undefined ? "has no Login" : `uses the Login ${application.login}`;
        lines.push(
          escapeControlCharacters(`  ${slug}  ${dryRun ? "would be set: " : ""}${uses}${origins}`),
        );
      }
    }
    if (applied.not_in_folder.length > 0) {
      lines.push("", "On the server but not in the folder:");
      for (const resource of applied.not_in_folder) {
        lines.push(escapeControlCharacters(`  ${resource}`));
      }
    }

    if (applied.updates_refused) {
      const failing = applied.logins.filter(({ login }) => {
        return login.update === "would_fail" && (login.version === "" || login.updates.length > 0);
      });
      throw refusalError(
        { ...NONE_UPDATED_REFUSAL, details: { logins: applied.logins, saved: applied.saved } },
        {
          logins: `\n${failing
            .flatMap(({ login }) => {
              return [
                escapeControlCharacters(`  An update of ${login.slug} would fail:`),
                ...reasonLines(login.reasons, 4),
              ];
            })
            .join("\n")}`,
        },
      );
    }

    return {
      status: "ok",
      data: { title: this.title(applied, flags.update, dryRun), ...applied },
      summary: { title: this.title(applied, flags.update, dryRun), sections: [], lines },
      next: { commands },
    };
  }

  /**
   * The first line: what was saved, and what is live.
   *
   * @param applied - What the server answered.
   * @param update - Whether the run updated the Logins.
   * @param dryRun - Whether the run only checked.
   * @returns The line.
   */
  private title(applied: Applied, update: boolean, dryRun: boolean): string {
    const count = applied.saved.length;
    const resources = `${count} ${count === 1 ? "resource" : "resources"}`;
    if (dryRun) {
      return count === 0
        ? "Nothing to save. Nothing was changed."
        : `Would save ${resources}. Nothing was saved.`;
    }
    const saved = count === 0 ? "Nothing to save." : `Saved ${resources}.`;
    if (!update) {
      return count === 0 ? `${saved} Nothing changed.` : `${saved} Nothing is live yet.`;
    }
    const updated = applied.logins.filter((login) => {
      return login.updated;
    }).length;

    return `${saved} Updated ${updated} of ${applied.logins.length} Logins.`;
  }

  /**
   * Reads the folder, or the part of it under the path the run named.
   *
   * @param path - The file or folder the run named, undefined for the whole folder.
   * @returns What to send.
   * @throws {ZitadelError} When the path holds no resource file.
   */
  private async read(path: string | undefined): Promise<Folder> {
    const root = resolve(this.cwd, ".zitadel");
    const only = path === undefined ? root : isAbsolute(path) ? path : resolve(this.cwd, path);
    const wanted = (file: string): boolean => {
      return file === only || file.startsWith(only + sep);
    };
    const folder: Folder = {
      bundle: { schemas: [], idps: [], policies: [] },
      logins: [],
      applications: [],
      files: 0,
    };
    for (const kind of SHARED_FOLDERS) {
      for (const file of await jsonFiles(join(root, kind))) {
        if (!wanted(file)) {
          continue;
        }
        const { $schema: _, ...document } = await readDocument(file);
        folder.files += 1;
        if (kind === "branding") {
          folder.bundle.branding ??= document;
        } else {
          folder.bundle[kind].push(document);
        }
      }
    }
    for (const file of await jsonFiles(join(root, "applications"))) {
      if (!wanted(file)) {
        continue;
      }
      const { $schema: _, login, origins, ...application } = await readDocument(file);
      folder.files += 1;
      folder.applications.push({
        application,
        ...(login === undefined ? {} : { login: login as string | null }),
        ...(origins === undefined ? {} : { origins: origins as string[] }),
      });
    }
    for (const slug of await folders(join(root, "logins"))) {
      const home = join(root, "logins", slug);
      const settings = join(home, "login.json");
      const flows = (await jsonFiles(join(home, "flows"))).filter(wanted);
      // A flow saved alone still sends its Login, with the name its file gives it.
      if (flows.length === 0 && !wanted(settings) && !wanted(home)) {
        continue;
      }
      const named = (await exists(settings)) ? await readDocument(settings) : {};
      const login = {
        slug,
        ...(typeof named.name === "string" ? { name: named.name } : {}),
        flows: [] as Document[],
      };
      folder.files += (await exists(settings)) && wanted(settings) ? 1 : 0;
      for (const file of flows) {
        const { $schema: _, ...flow } = await readDocument(file);
        folder.files += 1;
        login.flows.push({ name: basename(file, ".json"), ...flow });
      }
      folder.logins.push(login);
    }
    if (folder.files === 0) {
      throw refusalError(NOT_A_RESOURCE_REFUSAL, {
        path: path ?? relative(this.cwd, root) ?? ".zitadel",
      });
    }

    return folder;
  }
}

/**
 * The JSON files directly in a folder, sorted.
 *
 * @param folder - The folder.
 * @returns Their paths, none when the folder does not exist.
 */
async function jsonFiles(folder: string): Promise<string[]> {
  const entries = await readdir(folder, { withFileTypes: true }).catch(() => {
    return [];
  });

  return entries
    .filter((entry) => {
      return entry.isFile() && entry.name.endsWith(".json");
    })
    .map((entry) => {
      return join(folder, entry.name);
    })
    .sort();
}

/**
 * The folders directly in a folder, sorted.
 *
 * @param folder - The folder.
 * @returns Their names, none when the folder does not exist.
 */
async function folders(folder: string): Promise<string[]> {
  const entries = await readdir(folder, { withFileTypes: true }).catch(() => {
    return [];
  });

  return entries
    .filter((entry) => {
      return entry.isDirectory();
    })
    .map((entry) => {
      return entry.name;
    })
    .sort();
}

/**
 * Whether a file exists.
 *
 * @param file - The file.
 * @returns True when it does.
 */
async function exists(file: string): Promise<boolean> {
  return stat(file).then(
    (found) => {
      return found.isFile();
    },
    () => {
      return false;
    },
  );
}

/**
 * Reads one JSON document.
 *
 * @param file - The file.
 * @returns The document.
 * @throws {ZitadelError} When the file is not a JSON object.
 */
async function readDocument(file: string): Promise<Document> {
  try {
    const document: unknown = JSON.parse(await readFile(file, "utf8"));
    if (typeof document === "object" && document !== null && !Array.isArray(document)) {
      return document as Document;
    }
  } catch {
    // Reported below, as any file that is not a JSON object.
  }
  throw refusalError(NOT_JSON_REFUSAL, { file });
}

import { QuestionError } from "@/lib/ui/errors";
import { dryRunResult } from "@/cli/core/crud/shared";
import { resolve } from "node:path";
import { Flags } from "@oclif/core";
import { z } from "zod";

import { type ApplyResult, Origins, type RefusedResource } from "@/lib/backend";
import { Cmd } from "@/lib/cmd";
import { ZitadelError } from "@/lib/errors";
import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, Connection, CommandResult } from "@/cli/core";
import { reads, type Refused } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import {
  deployMessage,
  MESSAGE_MAX_LENGTH,
  type Lockout,
  messageTooLong,
  Publisher,
} from "@/lib/publish";
import {
  type NextOf,
  type Suggested,
  type SuggestedCommand,
  shellCommand,
  shellSteps,
  WHAT_CHANGED,
} from "@/lib/suggestion";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { warnings } from "@/lib/ui";
import { Project } from "@/lib/project";
import { RemoveCommand } from "@/cli/commands/bases";
import { Telemetered } from "@/cli/telemetry/telemetered";

/**
 * What `-m/--message` records. It refuses a blank message, which would record
 * nothing, and one longer than the server records, which the server would
 * reject later. `messageTooLong` counts code points, as the server does, so
 * the length is its call and not the schema's. The message is trimmed.
 */
const MESSAGE = {
  schema: z
    .string()
    .trim()
    .min(1, "the value is empty")
    .refine((message) => {
      return !messageTooLong(message);
    }, `the message is longer than ${MESSAGE_MAX_LENGTH} characters`),
  refusal: {
    message: "{problem}",
    hint: "Pass a shorter summary with -m.",
    details: {
      argument: "--message",
    },
  },
} as const satisfies Refused<string>;

/**
 * What a deploy with no primary origin to land on tells the developer, naming
 * the step that gives the project one. A project the `setup` command of CLI 0.1.0 created
 * holds its issuer as a preview origin, which `origin add --kind primary`
 * refuses as a conflict: `doctor --fix` makes it primary for the project
 * `.zitadel/secret` records, the one doctor repairs, and any other project
 * removes the pattern and adds it back. Otherwise the issuer is added as
 * primary, or the URL the developer fills in when no issuer resolves. When both
 * steps are given they are listed in the order they must run: removing the
 * pattern leaves the project admitting every origin until it is added back.
 */
export function missingPrimaryOrigin(input: {
  origins: Origins;
  issuer: string | undefined;
  setupProject: boolean;
}): { hint: string; next: readonly Suggested[] } {
  const preview =
    input.issuer === undefined ? undefined : input.origins.heldAsPreview(input.issuer);
  if (preview !== undefined) {
    const held = `It holds its issuer ${preview} as a preview origin, as setup 0.1.0 registered it, so adding it as primary conflicts.`;
    if (input.setupProject) {
      return {
        hint: `${held} Make it primary, then deploy.`,
        next: [
          {
            id: "doctor",
            flags: { fix: true },
          },
        ],
      };
    }
    const remove: NextOf<"origin:rm"> = {
      id: "origin:rm",
      args: { pattern: preview },
      flags: { force: true },
    };
    const add: NextOf<"origin:add"> = {
      id: "origin:add",
      args: { pattern: preview },
      flags: { kind: "primary" },
    };
    return {
      hint: `${held} Remove it and add it back as primary, then deploy.`,
      next: [remove, add],
    };
  }
  if (input.issuer !== undefined) {
    const add: NextOf<"origin:add"> = {
      id: "origin:add",
      args: { pattern: Origins.originOf(input.issuer) },
      flags: { kind: "primary" },
    };
    return {
      hint: "Add the URL the app serves from as a primary origin, then deploy.",
      next: [add],
    };
  }
  return {
    hint: "Add a primary origin for the URL the app serves from, then deploy.",
    next: [{ id: "origin:list" }],
  };
}

/**
 * The action a lockout refusal names: "Cannot … without --force".
 */
const LOCKOUT_ACTION = "deploy a change that leaves existing users unable to sign in";

/**
 * The action an overwrite refusal names: "Cannot … without --force".
 */
const OVERWRITE_ACTION =
  "deploy over what was changed through the API or the console since your files last saved it";

/** How a deploy the server refused is reported, with each resource it would break. */
const NOT_DEPLOYED_REFUSAL = {
  code: "E_VALIDATION",
  message: "Not deployed. It would break:{problems}",
  hint: "Fix what is listed. A change that needs two resources at once deploys when both files hold it.",
} as const satisfies Refusal;

const NEEDS_MESSAGE_REFUSAL = {
  message: "A deploy needs a message in non-interactive mode",
  hint: "Pass -m/--message with a short summary of what this deploy changes, or deploy from a clean git commit.",
} as const satisfies Refusal;

/** How a project with nowhere to land a deploy is refused. */
const NO_PRIMARY_ORIGIN_REFUSAL = {
  message: "The project has no primary origin to deploy to",
  hint: "{hint}",
  next: ["{next}"],
} as const satisfies Refusal;

/**
 * The commit that keeps what was deployed in git, aimed at the directory that
 * was deployed: `git` runs where the caller is, which is not where a `--cwd`
 * deploy ran. It carries the message the deploy used, so it can be run as it is.
 *
 * @param deployed - The directory that was deployed.
 * @param message - The message the deploy was given, if any.
 * @param referenced - The files the bundle inlines from outside `.zitadel/`.
 * @returns `git add` then `git commit` of `.zitadel/` and those files, one after the other.
 */
function commitConfig(
  deployed: string,
  message: string | undefined,
  referenced: readonly string[],
): SuggestedCommand {
  const paths = [
    ".zitadel",
    ...referenced.map((path) => {
      return Cmd.quote(path);
    }),
  ];
  const where = resolve(deployed) === process.cwd() ? [] : ["-C", Cmd.quote(deployed)];
  return shellSteps(
    shellCommand("git", ...where, "add", ...paths),
    shellCommand(
      "git",
      ...where,
      "commit",
      "-m",
      Cmd.quote(message ?? "<what changed>"),
      "--",
      ...paths,
    ),
  );
}

/**
 * The resources a refusal names, one to a line, with the field and what is
 * wrong with each when `why` is set.
 *
 * @param resources - The resources the server named.
 * @param why - Whether to say where each is wrong, what is wrong, and the rule it breaks.
 * @returns The lines, each starting on a new line.
 */
function lines(resources: readonly RefusedResource[], why: boolean): string {
  return resources
    .map((resource) => {
      const named = escapeControlCharacters(resource.resource);
      if (!why) {
        return `\n  ${named}`;
      }
      const where =
        resource.field === undefined
          ? named
          : `${named} ${escapeControlCharacters(resource.field)}`;
      return `\n  ${where}: ${escapeControlCharacters(resource.message)} (${escapeControlCharacters(resource.rule)})`;
    })
    .join("");
}

/**
 * `zitadel deploy` — save `.zitadel/` to the project and make it live.
 *
 * It assembles a bundle from the files on disk, validates it and syncs
 * identity-provider connections, shows what changed since the live configuration as a
 * git diff, then saves the bundle in one request: the project saves every
 * resource it holds or none, keeps every resource it does not hold, and
 * serves the change on every primary origin (primary origins are never named
 * one by one). The deploy is refused when the project serves another version
 * than the one the bundle was checked against, and asks before it overwrites
 * what was changed through the API or the console. `--dry-run` stops after the
 * diff, writing nothing to the server.
 */
export default class Deploy extends Telemetered(
  RemoveCommand(
    "Deploy without asking, even when the change leaves existing users unable to sign in or overwrites what was changed through the API or the console. Required for those when non-interactive.",
  ),
) {
  static override description =
    "Check your local configuration, then save it and make it live.\n\nShows what changes, checks that existing users can still sign in, then saves the resources in .zitadel/ to the project in one step, all of them or none. Nothing the folder does not hold is removed. A change is refused only for what is wrong with the files it saves; what it leaves wrong elsewhere comes back as a warning, and --strict refuses on those too. Use --dry-run to preview what would change.";
  static override group = CommandGroups.configuration;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> deploy -m 'add phone_number to human-user'",
    "<%= config.bin %> deploy --dry-run",
    "<%= config.bin %> deploy -m 'move users to the new schema' --force",
    "<%= config.bin %> deploy -m 'require a phone number' --strict",
  ];
  static override flags = {
    message: Flags.custom<string>({
      parse: reads(MESSAGE),
    })({
      char: "m",
      description:
        "A short summary of what this deploy changes. Defaults to the pull request's title or the current commit's subject.",
    }),
    strict: Flags.boolean({
      description:
        "Refuse the deploy on a warning too: when it leaves another resource unfit, or the authentication policy unmet.",
    }),
  };

  /**
   * Says what the command would do, without doing it.
   *
   * A dry run records nothing, so it needs no message. It asks nobody about the
   * users the change leaves unable to sign in, as it writes nothing, but it
   * still refuses where the real run would refuse without asking, so a preview
   * never passes a deploy that then fails; its re-run keeps `--dry-run`. It
   * never reaches the deploy, so it is exempt from the primary origin check.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ flags }: Admitted<typeof Deploy>): Promise<CommandResult> {
    const publisher = await this.service(Publisher);
    this.annotate({ stage: "validation" });
    const prepared = await publisher.prepare({
      cwd: this.cwd,
      env: this.env,
      mode: "deploy",
      dryRun: true,
      compare: true,
    });
    this.annotate({ stage: undefined });
    const diff = this.said(prepared);
    const question = await this.lockoutQuestion(prepared.lockouts);
    if (question !== undefined && this.nonInteractive && !this.force) {
      throw new QuestionError(`Cannot ${LOCKOUT_ACTION} without --force in non-interactive mode`, {
        reason: "question-unconfirmed",
        details: { question },
        advice: {
          retry: await this.again("deploy", { with: { dryRun: true, force: true } }),
        },
      });
    }
    const { resourceCount } = prepared;
    this.annotate({ resources: resourceCount });
    const resources = `${resourceCount} ${new Intl.PluralRules("en").select(resourceCount) === "one" ? "resource" : "resources"}`;
    const result = dryRunResult({
      verb: "deploy",
      topic: "configuration",
      noun: resources,
      next: await this.again("deploy", {
        without: ["dryRun"],
        with: flags.message === undefined ? { message: WHAT_CHANGED } : {},
      }),
    });

    return {
      ...result,
      data: {
        ...(result.data as object),
        resources: resourceCount,
        ...prepared.report,
      },
      summary: {
        ...result.summary,
        lines: diff,
      },
    };
  }

  /**
   * Applies the bundle to the project.
   *
   * The message says why the deploy happened: the one it was given, or the one
   * its environment implies. Interactively it can be left off; a scripted run
   * with nothing to fall back on must name one, and is refused before anything
   * is built or asked for, since the message is the directory's and the
   * environment's to answer and nothing is connected to find it out.
   *
   * A deploy goes to every primary origin, so the project must have one. That
   * is checked before the bundle is built and the IdP connections are synced,
   * so a project with none fails before the IdP step writes part of a change.
   *
   * The preparation notices are said before the steps that can fail or be
   * declined, and kept for a result that a pipe reads. The deploy suggested
   * again is the one as it was typed (message and `--force` included), so a
   * retry asks for the same thing.
   *
   * The project records the commit a deploy came from, but that is only exact
   * when the files it read were committed, so a deploy from a dirty file is
   * recorded as approximate and warned about. A change to any other file in the
   * repository does not count. Once the deploy is live, committing keeps what
   * was deployed in git.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({ flags }: Admitted<typeof Deploy>): Promise<CommandResult> {
    const message = await deployMessage(flags.message, this.cwd, this.env);
    if (this.nonInteractive && message === undefined) {
      throw refusalError(NEEDS_MESSAGE_REFUSAL, {});
    }
    const { client, projectId, environment } = await this.connect();
    const publisher = new Publisher(client, projectId);
    await this.requirePrimaryOrigin(publisher, projectId, environment);
    // Read before the bundle is checked against what is live, so the deploy is
    // refused if the project serves something else by the time it lands.
    const expectedVersion = await publisher.liveVersion();
    this.annotate({ stage: "validation" });
    const prepared = await publisher.prepare({
      cwd: this.cwd,
      env: this.env,
      mode: "deploy",
      dryRun: false,
      compare: true,
    });
    this.annotate({ stage: undefined });
    const diff = this.said(prepared);
    const question = await this.lockoutQuestion(prepared.lockouts);
    if (question !== undefined) {
      const consent = await this.consent({
        verb: "deploy",
        name: LOCKOUT_ACTION,
        message: question,
      });
      if (consent === undefined) {
        return this.cancelled("deploy");
      }
    }
    const { resourceCount } = prepared;
    this.annotate({ resources: resourceCount });
    const resources = `${resourceCount} ${new Intl.PluralRules("en").select(resourceCount) === "one" ? "resource" : "resources"}`;

    if (prepared.gitDirty) {
      warnings.report(
        "A file this deploy reads has uncommitted changes, so the project records its commit as approximate and the next deploy cannot diff against it. Commit before you deploy to keep the diff exact.",
      );
    }

    this.annotate({ stage: "deployment" });
    const request = { prepared, message, expectedVersion, strict: flags.strict };
    const first = await publisher.deploy(request);
    const settled =
      first.publication.outcome === "overwrites"
        ? await this.overwriting(publisher, request, first.publication.resources)
        : first.publication;
    if (settled === undefined) {
      return this.cancelled("deploy");
    }
    switch (settled.outcome) {
      case "raced": {
        const again = await this.again("deploy", {
          without: ["dryRun"],
          with: flags.message === undefined ? { message: WHAT_CHANGED } : {},
        });

        throw new ZitadelError(
          "E_CONFLICT",
          "Another save changed what the project serves since this deploy was prepared",
          {
            hint: `Rerun ${again}; it will check and deploy against the current state.`,
            details:
              settled.current === undefined ? undefined : { current_version: settled.current },
          },
        );
      }
      case "refused": {
        throw refusalError(
          { ...NOT_DEPLOYED_REFUSAL, details: { failures: settled.failures } },
          { problems: lines(settled.failures, true) },
        );
      }
      case "overwrites": {
        // A forced deploy overwrites; only a race could bring this back.
        throw new ZitadelError(
          "E_CONFLICT",
          "The deploy would still overwrite changes made outside your files",
          {
            hint: "Run the deploy again.",
          },
        );
      }
      case "deployed": {
        break;
      }
    }
    this.annotate({
      stage: undefined,
      changed_configuration_types: prepared.changedConfiguration,
    });

    const servedOrigins = settled.origins;
    this.annotate({ origin_count: servedOrigins.length });

    const title = settled.changed ? `Deployed ${resources}` : `Nothing changed in ${resources}`;
    const version = escapeControlCharacters(settled.version);
    const released = settled.changed
      ? `Version ${version} is now live`
      : `Version ${version} stays live`;
    const live =
      servedOrigins.length > 0
        ? `${released} on ${new Intl.ListFormat("en", { type: "conjunction" }).format(
            servedOrigins.map((origin) => {
              return escapeControlCharacters(origin);
            }),
          )}.`
        : `${released}.`;

    return {
      status: "ok",
      data: {
        title,
        version: settled.version,
        changed: settled.changed,
        resources: resourceCount,
        origins: servedOrigins,
        warnings: settled.warnings,
        ...prepared.report,
      },
      warnings: settled.warnings.map((warning) => {
        return `${escapeControlCharacters(warning.resource)}: ${escapeControlCharacters(warning.message)} (${warning.rule})`;
      }),
      summary: {
        title,
        sections: [],
        lines: [...diff, ...(diff.length === 0 ? [] : [""]), live],
      },
      next: {
        commands: prepared.gitDirty ? [commitConfig(this.cwd, message, prepared.referenced)] : [],
      },
    };
  }

  /**
   * Asks whether to overwrite what was changed through the API or the console
   * since the files last saved it, and deploys again over it on a yes.
   *
   * @param publisher - The publisher the first deploy went through.
   * @param request - The deploy as first sent.
   * @param resources - The resources the deploy would overwrite.
   * @returns What the forced deploy came to, or `undefined` on a no.
   */
  private async overwriting(
    publisher: Publisher,
    request: Parameters<Publisher["deploy"]>[0],
    resources: readonly RefusedResource[],
  ): Promise<ApplyResult | undefined> {
    const consent = await this.consent({
      verb: "deploy",
      name: OVERWRITE_ACTION,
      message: `Overwrite what was changed through the API or the console in ${await this.projectOnServer()}?${lines(resources, false)}`,
    });
    if (consent === undefined) {
      return undefined;
    }
    const { publication } = await publisher.deploy({ ...request, overwrite: true });
    return publication;
  }

  /**
   * Reports what preparing the bundle found and says the notices a person
   * reads before the steps that can fail or be declined.
   *
   * @param prepared - The prepared bundle.
   * @returns The notices as the lines a result carries, which are none on a
   *   terminal, where they were just said.
   */
  private said(prepared: Awaited<ReturnType<Publisher["prepare"]>>): string[] {
    for (const warning of prepared.warnings) {
      warnings.report(warning);
    }

    return this.narrate(prepared.notices);
  }

  /**
   * Reports the existing users the change leaves unable to sign in, and
   * words the question that asks whether to go ahead anyway.
   *
   * @param lockouts - What the lockout check found.
   * @returns The question, or `undefined` when nobody is locked out.
   */
  private async lockoutQuestion(lockouts: readonly Lockout[]): Promise<string | undefined> {
    if (lockouts.length === 0) {
      return undefined;
    }
    for (const lockout of lockouts) {
      warnings.report(
        lockout.fix === undefined
          ? lockout.message
          : `${lockout.message}: ${this.suggest(lockout.fix)}`,
      );
    }
    return `Deploy to ${await this.projectOnServer()} even though the users above will not be able to sign in?`;
  }

  /**
   * Refuses a project with no primary origin, naming the step that gives it
   * one.
   */
  private async requirePrimaryOrigin(
    publisher: Publisher,
    projectId: string,
    environment: Connection["environment"],
  ): Promise<void> {
    const origins = await publisher.fetchLanding();
    if (origins.primary.length > 0) {
      return;
    }
    const setupProject = await Project.at(this.folder)
      .secret()
      .then(
        (secret) => {
          return secret.data.project_id;
        },
        () => {
          return undefined;
        },
      );
    const missing = missingPrimaryOrigin({
      origins,
      issuer: environment.values.ZITADEL_ISSUER?.value,
      setupProject: setupProject === projectId,
    });
    throw refusalError(NO_PRIMARY_ORIGIN_REFUSAL, { hint: missing.hint }, { next: missing.next });
  }
}

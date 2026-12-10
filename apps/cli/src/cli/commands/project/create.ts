import { basename, join } from "node:path";

import { Flags } from "@oclif/core";
import {
  DEFAULT_SETUP_PRESET,
  DEFAULT_SETUP_USE_CASE,
  SETUP_PRESETS,
  SETUP_USE_CASES,
} from "@zitadel/config/defaults";
import { PROJECT_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import { z } from "zod";

import { type CreatedProject, createZitadelClient, Origins, ProjectService } from "@/lib/backend";
import { AdminClaim } from "@/lib/claim";
import { isCancellation, toZitadelError } from "@/lib/errors";
import { MetaSchemas } from "@/lib/meta-schemas";
import { Project } from "@/lib/project";
import { Runtime } from "@/lib/runtime";
import { LocalRuntime } from "@/lib/server";
import { Spelling } from "@/lib/suggestion";
import { relatedFlags } from "@/lib/suggestion/relations";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { FileExistsError } from "@/lib/zitadel";
import { CommandGroups } from "@/cli/commands/groups";
import { ServerCommand } from "@/cli/commands/server-command";
import { type Admitted, BaseCommand, type CommandResult, nonBlankString } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { reads, type Refused } from "@/cli/core/flags";
import { Previewable } from "@/cli/core/previewable";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** The URL the app is served from, which must be an http(s) one; its origin is what is kept. */
const ORIGIN = {
  schema: z
    .string()
    .trim()
    .pipe(z.url({ protocol: /^https?$/ }))
    .transform((value) => {
      return new URL(value).origin;
    }),
  refusal: {
    message: 'Invalid origin "{value}"',
    hint: "Use the URL the app is served from, like http://localhost:3000.",
  },
} as const satisfies Refused<string>;

/** How a folder that already holds a project is refused. */
const LINKED_REFUSAL = {
  code: "E_CONFLICT",
  message: "This folder already holds a Zitadel project: {file} is there",
  hint: "Run the command in a folder without one, or pass --cwd to name another folder.",
  details: { file: "{file}" },
} as const satisfies Refusal;

/** How a configuration file the new project would start from, but which is there already, is refused. */
const STARTER_FILE_REFUSAL = {
  code: "E_CONFLICT",
  message: "{file} already exists",
  hint: "A new project starts from the default configuration, and this command replaces no file. Move the file aside and run the command again.",
  details: { file: "{file}" },
} as const satisfies Refusal;

/** The env file the app reads in development. */
const APP_ENV_FILE = ".env.local";

/**
 * The prefixes under which a framework hands a variable to the app's browser
 * code: Next.js, Nuxt, Vite and Qwik City.
 */
const PUBLIC_PREFIXES = ["NEXT_PUBLIC_", "NUXT_PUBLIC_", "VITE_", "PUBLIC_"] as const;

/**
 * `zitadel project create --origin <url>` — create a project and link the
 * folder to it.
 *
 * Everything the project's credential touches stays on disk: the secret goes
 * into `.zitadel/secret` and the env files, which `.gitignore` keeps out of
 * version control, and the result names the project by its id alone. So an
 * agent that runs this never has the secret in its transcript, and the
 * commands after it (`deploy`, `claim`) read the credential from the files.
 *
 * The project starts with no configuration on the server: the command writes
 * the default one under `.zitadel/`, and the first `deploy` publishes it, so
 * what the server serves is always what the files say.
 */
export default class ProjectCreate extends Telemetered(Previewable(ServerCommand(BaseCommand))) {
  static override description =
    "Create a project and link this folder to it.\n\nWrites the project's secret into .zitadel/secret and the env files, which are kept out of version control, and the default configuration into .zitadel/. Prints the project's id, never its secret. Deploy the configuration next.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> project create --origin http://localhost:3000",
    "<%= config.bin %> project create --name shop --origin http://localhost:5173 --preset passkey-first --server local",
  ];
  static override flags = relatedFlags(
    {
      name: nonBlankString({
        description: "The project's name. Defaults to the folder's name.",
      }),
      origin: Flags.custom<string>({ parse: reads(ORIGIN) })({
        multiple: true,
        description:
          "The URL the app is served from, admitted as a primary origin; repeat it for several. The first is the issuer the env files name.",
      }),
      preset: Flags.option({
        description: "Which sign-in method the default login flow starts with.",
        options: SETUP_PRESETS,
        default: DEFAULT_SETUP_PRESET,
      })(),
      "use-case": Flags.option({
        description: "Which fields the default user schema asks for: who signs in to the app.",
        options: SETUP_USE_CASES,
        default: DEFAULT_SETUP_USE_CASE,
      })(),
      "public-prefix": Flags.option({
        description:
          "Also write the project's id and publishable key, which a browser may hold, into .env.local under this prefix, for the app's browser code: NEXT_PUBLIC_ for Next.js, NUXT_PUBLIC_ for Nuxt, VITE_ for a Vite app, PUBLIC_ for Qwik City.",
        options: PUBLIC_PREFIXES,
      })(),
    },
    { origin: { required: true } },
  );

  /**
   * Says which project would be created and which files written, without
   * creating it. The folder is checked as the real run checks it, so a dry run
   * that answers `ok` is one the real run would start.
   *
   * @param input - The flags of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ flags }: Admitted<typeof ProjectCreate>): Promise<CommandResult> {
    const project = Project.at(this.folder);
    await this.refuseLinked(project);
    await this.planned(project, flags);
    return dryRunResult({
      verb: "create",
      topic: "project",
      id: this.nameOf(flags),
      clause: `on ${this.meta.source ?? ""}`,
      body: {
        name: this.nameOf(flags),
        origins: flags.origin.map((pattern) => {
          return { pattern, kind: "primary" };
        }),
        seed_defaults: false,
      },
      next: await this.realRun(),
    });
  }

  /**
   * Creates the project and writes the files that link the folder to it.
   *
   * The `.gitignore` rules go first and the secret right after the project is
   * made, so a run that fails later still leaves the credential on disk, where
   * nothing commits it, rather than lost. The sign-up policy is left out of the
   * configuration on a server that does not take it yet, which would refuse
   * every deploy that carries it.
   *
   * @param input - The flags of the run.
   * @returns The run's envelope.
   */
  protected async apply({ flags }: Admitted<typeof ProjectCreate>): Promise<CommandResult> {
    const project = Project.at(this.folder);
    const server = this.meta.source ?? "";
    await this.refuseLinked(project);
    await this.planned(project, flags);

    const baseUrl = await LocalRuntime.addressFor(this.folder.rootDir, server);
    const created = await new ProjectService(
      createZitadelClient({
        userAgent: Runtime.current().userAgent(),
        baseUrl,
        signal: this.signal,
      }),
    ).create({
      name: this.nameOf(flags),
      origins: flags.origin.map((pattern) => {
        return { pattern, kind: "primary" as const };
      }),
      seed_defaults: false,
    });
    this.debug(`Created project ${escapeControlCharacters(created.id)}`);

    const ignored = await project.ignoreSecrets();
    await this.writeCredentials(project, created, {
      server,
      issuer: flags.origin[0] ?? "",
      publicPrefix: flags.publicPrefix,
    });
    await project.writeConfig({
      $schema: PROJECT_FILE_SCHEMA_REF,
      project: created.id,
      ...(URL.canParse(server) ? { server: new URL(server).origin } : {}),
      preset: flags.preset,
      useCase: flags.useCase,
    });
    const signupPolicy = await Project.takesSignupPolicy(
      createZitadelClient({
        userAgent: Runtime.current().userAgent(),
        baseUrl,
        token: created.project_secret,
        signal: this.signal,
      }),
      created.id,
      this.signal,
    );
    const configuration = await project.writeStarterConfig(
      await this.planned(project, flags, signupPolicy),
      (text) => {
        return Spelling.at(this.cliVersion).normalizeProse(text);
      },
    );
    const meta = await MetaSchemas.of(this.cliVersion).write(this.folder, { dryRun: false });
    const mcp = await project.connectMcpClient(server);
    const ownership = await this.attachToLocalAdmin(project, created, server);

    const files = [
      ...(ignored.length > 0 ? [".gitignore"] : []),
      ".zitadel/secret",
      Project.envFileName("development"),
      APP_ENV_FILE,
      "zitadel.json",
      ...configuration,
      ...meta.written.map((artifact) => {
        return artifact.path;
      }),
      ...(mcp ? [".mcp.json"] : []),
    ];
    const title = `Created project ${escapeControlCharacters(created.id)}`;

    const warnings = [
      ...(signupPolicy
        ? []
        : ["The server does not take a sign-up policy yet, so the default configuration has none"]),
      ...(ownership.warning === undefined ? [] : [ownership.warning]),
    ];

    return {
      status: "ok",
      ...(warnings.length === 0 ? {} : { warnings }),
      data: {
        title,
        project_id: created.id,
        server,
        origins: Origins.wrap(created.origins).primary,
        ...(ownership.teamId === undefined ? {} : { team_id: ownership.teamId }),
        files,
      },
      summary: {
        title,
        lines: [
          escapeControlCharacters(`Linked ${this.folder.rootDir} to it`),
          "The secret is in .zitadel/secret and the env files, which git ignores",
          "Nothing is deployed yet, so sign-in is refused until .zitadel/ is",
        ],
        sections: [],
      },
      next: {
        commands: [
          this.suggest({ id: "deploy", flags: { message: "Default configuration" } }),
          ...(ownership.teamId === undefined ? [this.suggest({ id: "claim" })] : []),
        ],
      },
    };
  }

  /**
   * Refuses a folder that already holds a project, by its `zitadel.json` or
   * its `.zitadel/secret`: a second project would leave the first one's
   * credential behind.
   *
   * @param project - The folder's project.
   * @throws {@link ZitadelError} `E_CONFLICT` when either file is there.
   */
  private async refuseLinked(project: Project): Promise<void> {
    if (await project.hasConfig()) {
      throw refusalError(LINKED_REFUSAL, { file: "zitadel.json" });
    }
    if (await project.hasSecret()) {
      throw refusalError(LINKED_REFUSAL, { file: ".zitadel/secret" });
    }
  }

  /**
   * Plans the default configuration against what the folder holds.
   *
   * @param project - The folder's project.
   * @param flags - The choices the run was given.
   * @param signupPolicy - Whether the configuration holds the sign-up policy.
   * @returns The plan.
   * @throws {@link ZitadelError} `E_CONFLICT` for a file it would replace.
   */
  private async planned(
    project: Project,
    flags: Admitted<typeof ProjectCreate>["flags"],
    signupPolicy = true,
  ) {
    return project
      .planStarterConfig({ preset: flags.preset, useCase: flags.useCase }, signupPolicy)
      .catch((error: unknown) => {
        if (error instanceof FileExistsError) {
          throw refusalError(STARTER_FILE_REFUSAL, { file: error.path });
        }
        throw error;
      });
  }

  /**
   * Writes the project's credential where the CLI and the app read it: the
   * secret file, `.env.development.local` and `.env.local`. An existing env
   * file keeps the lines it already had. With a public prefix, `.env.local`
   * also holds the project's id and publishable key under it, which the app's
   * browser code reads; the secret never gets one.
   *
   * @param project - The folder's project.
   * @param created - The project the server made.
   * @param where - The server it is on, the origin the app is served from and the public prefix, if any.
   */
  private async writeCredentials(
    project: Project,
    created: CreatedProject,
    where: { server: string; issuer: string; publicPrefix?: (typeof PUBLIC_PREFIXES)[number] },
  ): Promise<void> {
    const { server, issuer, publicPrefix } = where;
    const origins = Origins.wrap(created.origins);
    await project.writeSecret({
      project_id: created.id,
      project_secret: created.project_secret,
      preview_secret: created.preview_secret,
      primary_origins: [...origins.primary],
      preview_origins: [...origins.preview],
      created_at: created.created_at,
    });
    const values = {
      ZITADEL_URL: server,
      ZITADEL_PROJECT_ID: created.id,
      ZITADEL_PROJECT_SECRET: created.project_secret,
      ZITADEL_PUBLISHABLE_KEY: created.preview_secret,
      ZITADEL_ISSUER: issuer,
    };
    await Project.envFile(join(this.folder.rootDir, Project.envFileName("development"))).upsert(
      values,
    );
    await Project.envFile(join(this.folder.rootDir, APP_ENV_FILE)).upsert({
      ...values,
      ZITADEL_ENVIRONMENT: "development",
      ...(publicPrefix === undefined
        ? {}
        : {
            [`${publicPrefix}ZITADEL_PROJECT_ID`]: created.id,
            [`${publicPrefix}ZITADEL_PUBLISHABLE_KEY`]: created.preview_secret,
          }),
    });
  }

  /**
   * On a local server that hosts the platform, attaches the project to the
   * local admin's team, as `project create` does, so the local console lists it and no
   * claim is left to do. It is best-effort: the project and its files are
   * already there, so a failure is a warning and the claim stays the way to
   * own it.
   *
   * @param project - The folder's project.
   * @param created - The project the server made.
   * @param server - The server it is on.
   * @returns The team it now belongs to, or the warning that says why none.
   */
  private async attachToLocalAdmin(
    project: Project,
    created: CreatedProject,
    server: string,
  ): Promise<{ teamId?: string; warning?: string }> {
    try {
      const ownership = await AdminClaim.attachOnLocalServer({
        cwd: this.folder.rootDir,
        server,
        project: created,
        signal: this.signal,
      });
      if (ownership.kind === "no-admin") {
        return {
          warning: `No local admin for ${server} in ${this.folder.rootDir} or its parents, so the project is not attached to a team and the local console will not list it. If ${this.suggest({ id: "start" })} started this server, run the command from the directory it ran in, or one inside it.`,
        };
      }
      if (ownership.kind === "not-local") {
        return {};
      }
      const secret = await project.secret();
      await secret.with({ team_id: ownership.team_id, claimed_at: ownership.claimed_at }).write();
      return { teamId: ownership.team_id };
    } catch (error) {
      if (isCancellation(error) || this.signal.aborted) {
        throw error;
      }
      return {
        warning: `Could not attach the project to the local admin: ${toZitadelError(error).message}`,
      };
    }
  }

  /**
   * The project's name: `--name`, else the folder's.
   *
   * @param flags - The flags of the run.
   * @returns The name.
   */
  private nameOf(flags: Admitted<typeof ProjectCreate>["flags"]): string {
    const folder = basename(this.folder.rootDir).trim();
    return flags.name ?? (folder.length > 0 ? folder : "zitadel-app");
  }
}

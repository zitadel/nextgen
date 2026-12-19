import { basename, join } from "node:path";
import { parseEnv } from "node:util";

import { Flags } from "@oclif/core";
import {
  DEFAULT_SETUP_PRESET,
  DEFAULT_SETUP_USE_CASE,
  SETUP_PRESETS,
  SETUP_USE_CASES,
} from "@zitadel/config/defaults";
import { PROJECT_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import { z } from "zod";

import {
  BackendError,
  type CreatedProject,
  createZitadelClient,
  Origins,
  ProjectService,
  type Residency,
} from "@/lib/backend";
import { AdminClaim, Claim } from "@/lib/claim";
import { isCancellation, toZitadelError, ZitadelError } from "@/lib/errors";
import { File } from "@/lib/folder";
import { MetaSchemas } from "@/lib/meta-schemas";
import { Project } from "@/lib/project";
import { Runtime } from "@/lib/runtime";
import { LocalRuntime } from "@/lib/server";
import { SignIn } from "@/lib/sign-in";
import { Spelling } from "@/lib/suggestion";
import { relatedFlags } from "@/lib/suggestion/relations";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { FileExistsError } from "@/lib/zitadel";
import { CommandGroups } from "@/cli/commands/groups";
import { ServerCommand } from "@/cli/commands/server-command";
import { type Admitted, BaseCommand, type CommandResult, nonBlankString } from "@/cli/core";
import { givenPersonToken } from "@/cli/core/credentials";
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

/** The cell the project is created in, which is a cell's id (`domain.ValidCellID`). */
const RESIDENCY = {
  schema: z
    .string()
    .trim()
    .regex(/^[a-z][a-z0-9]{1,15}$/),
  refusal: {
    message: 'Invalid residency "{value}"',
    hint: "A residency is the id of one of the server's cells, such as eu1 or us1.",
  },
} as const satisfies Refused<string>;

/** How a residency is refused to a run that nobody signed in for. */
const RESIDENCY_SIGNED_OUT_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message:
    "Only a person who is signed in chooses a residency, and nobody is signed in to {server}",
  hint: "Run `zitadel login` in a terminal first, or set ZITADEL_TOKEN to a personal access token. Without --residency, the project is created in the cell nearest to you and claimed later.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/** How a residency is refused by a server without cells. */
const RESIDENCY_UNSUPPORTED_REFUSAL = {
  code: "E_VALIDATION",
  message: "{server} has no cells, so it takes no residency",
  hint: "It keeps every project where it runs. Run the command again without --residency.",
  details: { server: "{server}" },
} as const satisfies Refusal;

/** How a residency that names none of the server's cells is refused. */
const RESIDENCY_UNKNOWN_REFUSAL = {
  code: "E_VALIDATION",
  message: "{server} has no cell {residency}",
  hint: "Choose one of its cells: {cells}.",
  details: { residency: "{residency}", cells: "{cells}" },
} as const satisfies Refusal;

/** How a create is refused that reached a cell other than the one that makes the project. */
const RESIDENCY_MISDIRECTED_REFUSAL = {
  code: "E_VALIDATION",
  message: "The project belongs in the cell {cell}, which {server} does not serve",
  hint: "Send the command to the deployment's address, which routes a project to the cell of its residency, rather than to one cell's own. Nothing was created.",
  details: { cell: "{cell}" },
} as const satisfies Refusal;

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

/** How env files that already name a project are refused. */
const ENV_CONFLICT_REFUSAL = {
  code: "E_CONFLICT",
  message: "{file} already sets {keys}, which the new project would replace",
  hint: "They name another project. Move them out of the file, or pass --force to replace them.",
  details: { file: "{file}", keys: "{keys}" },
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
    "<%= config.bin %> project create --origin http://localhost:3000 --residency us1",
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
      force: Flags.boolean({
        description:
          "Replace the ZITADEL_ values the env files already hold, which name another project.",
      }),
      residency: Flags.custom<string>({ parse: reads(RESIDENCY) })({
        description:
          "The cell the project's data is kept in, such as eu1 or us1: one the server lists. Only a person who is signed in chooses one, so the project is created as them and their team holds it at once. Without it, the project goes to the nearest cell and is claimed later.",
      }),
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
    const placement = await this.placement(
      flags,
      await LocalRuntime.addressFor(this.folder.rootDir, this.meta.source ?? ""),
    );
    await this.preflight(await this.planned(project, flags), flags);
    return dryRunResult({
      verb: "create",
      topic: "project",
      id: this.nameOf(flags),
      clause: `on ${this.meta.source ?? ""}${placement === undefined ? "" : ` in the cell ${placement.residency}`}`,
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
   * Every file it writes is checked first and the `.gitignore` rules are
   * written before the project is made, so a folder it cannot write to is
   * refused while nothing exists on the server. The secret goes to disk right
   * after, and a failure past that point names the project, so its credential
   * is never lost unnoticed. The sign-up policy is left out of the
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
    const baseUrl = await LocalRuntime.addressFor(this.folder.rootDir, server);
    const placement = await this.placement(flags, baseUrl);
    await this.preflight(await this.planned(project, flags), flags);
    const ignored = await project.ignoreSecrets();

    const created = await this.projects(baseUrl, placement?.token)
      .create(
        {
          name: this.nameOf(flags),
          origins: flags.origin.map((pattern) => {
            return { pattern, kind: "primary" as const };
          }),
          seed_defaults: false,
        },
        placement?.residency,
      )
      .catch((error: unknown) => {
        throw this.misdirected(error, server);
      });
    this.debug(`Created project ${escapeControlCharacters(created.id)}`);

    const { signupPolicy, configuration, meta } = await this.linkFolder(project, created, flags, {
      server,
      baseUrl,
    }).catch((error: unknown) => {
      if (isCancellation(error) || this.signal.aborted) {
        throw error;
      }
      throw this.namingTheProject(error, created.id);
    });
    const mcp = await this.connectMcpClient(project, server);
    const ownership =
      created.team_id === undefined
        ? await this.attachToLocalAdmin(project, created, server)
        : { teamId: created.team_id };
    const residencies = placement?.residencies ?? (await this.cellsOf(baseUrl));
    const region = this.regionOf(created.id, residencies);
    const deadline = ownership.teamId === undefined ? this.claimDeadline(created) : undefined;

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
      ...(mcp.written ? [".mcp.json"] : []),
    ];
    const title = `Created project ${escapeControlCharacters(created.id)}`;

    const warnings = [
      ...(signupPolicy
        ? []
        : ["The server does not take a sign-up policy yet, so the default configuration has none"]),
      ...(mcp.warning === undefined ? [] : [mcp.warning]),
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
        ...(region === undefined ? {} : { region: region.cell }),
        ...(ownership.teamId === undefined ? {} : { team_id: ownership.teamId }),
        ...(deadline === undefined ? {} : { claim_deadline: deadline.toISOString() }),
        files,
      },
      summary: {
        title,
        lines: [
          escapeControlCharacters(`Linked ${this.folder.rootDir} to it`),
          ...(region === undefined
            ? []
            : [escapeControlCharacters(`Its data is kept in ${region.label}`)]),
          "The secret is in .zitadel/secret and the env files, which git ignores",
          "Nothing is deployed yet, so sign-in is refused until .zitadel/ is",
          ...(deadline === undefined ? [] : [this.claimLine(deadline, residencies.length > 0)]),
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
   * Where `--residency` puts the project, checked before anything is made, as
   * the server checks it: only a person who is signed in names a residency,
   * so the create is sent with their credential (`ZITADEL_TOKEN`, else the
   * sign-in `zitadel login` keeps), and the residency must be one of the cells
   * the server lists. A dry run checks the same.
   *
   * @param flags - The flags of the run.
   * @param baseUrl - The address the CLI reaches the server at.
   * @returns The residency, the credential and the server's cells, or
   *   undefined without `--residency`.
   * @throws {@link ZitadelError} When nobody is signed in, the server has no
   *   cells, or none of them is the residency.
   */
  private async placement(
    flags: Admitted<typeof ProjectCreate>["flags"],
    baseUrl: string,
  ): Promise<{ residency: string; token: string; residencies: readonly Residency[] } | undefined> {
    if (flags.residency === undefined) {
      return undefined;
    }
    const server = this.meta.source ?? "";
    const given = givenPersonToken(this.env, this.meta.serverFlag ? "--server" : undefined);
    const token =
      given.token ??
      (await SignIn.findAt(server, { env: this.env, signal: this.signal })?.accessToken());
    if (token === undefined) {
      throw refusalError(RESIDENCY_SIGNED_OUT_REFUSAL, { server });
    }
    const residencies = await this.projects(baseUrl).residencies();
    if (residencies.length === 0) {
      throw refusalError(RESIDENCY_UNSUPPORTED_REFUSAL, { server });
    }
    if (
      !residencies.some((cell) => {
        return cell.id === flags.residency;
      })
    ) {
      const cells = residencies.map((cell) => {
        return cell.id;
      });
      throw refusalError(RESIDENCY_UNKNOWN_REFUSAL, {
        server,
        residency: flags.residency,
        cells: cells.join(", "),
      });
    }
    return { residency: flags.residency, token, residencies };
  }

  /**
   * The projects of the server, read anonymously or as the person.
   *
   * @param baseUrl - The address the CLI reaches the server at.
   * @param token - The person's credential, when the create names a residency.
   * @returns The service.
   */
  private projects(baseUrl: string, token?: string): ProjectService {
    return new ProjectService(
      createZitadelClient({
        userAgent: Runtime.current().userAgent(),
        baseUrl,
        ...(token === undefined ? {} : { token }),
        signal: this.signal,
      }),
    );
  }

  /**
   * A create the server answered `421 cell.misdirected`, as the refusal that
   * names the cell its residency belongs in; any other failure as it is.
   *
   * @param error - What the create failed with.
   * @param server - The server it was sent to.
   * @returns The error to end the run with.
   */
  private misdirected(error: unknown, server: string): unknown {
    if (!(error instanceof BackendError) || error.serverCode !== "cell.misdirected") {
      return error;
    }
    // The server puts what the refusal's producer attached under
    // `details.details` (ADR 030).
    const details = (error.body as { details?: { details?: { cell_id?: unknown } } } | undefined)
      ?.details?.details;
    const cell = typeof details?.cell_id === "string" ? details.cell_id : "another cell";
    return refusalError(RESIDENCY_MISDIRECTED_REFUSAL, { cell, server });
  }

  /**
   * The cells of the server, for the project's region and whether an
   * unclaimed project is deleted: none on a server without cells, and none
   * when the list cannot be read, since the project exists either way.
   *
   * @param baseUrl - The address the CLI reaches the server at.
   * @returns The cells.
   */
  private async cellsOf(baseUrl: string): Promise<readonly Residency[]> {
    try {
      return await this.projects(baseUrl).residencies();
    } catch (error) {
      if (isCancellation(error) || this.signal.aborted) {
        throw error;
      }
      return [];
    }
  }

  /**
   * The project's region on a deployment with cells: the cell its id names,
   * `proj_<cell>_<ulid>` (ADR 103 §11), with the cell's jurisdiction, as
   * `us1 (US)`. Without cells every project is where the server runs, so the
   * id's cell says nothing and there is none.
   *
   * @param projectId - The project's id.
   * @param residencies - The server's cells.
   * @returns The region's cell and how a person reads it, or undefined.
   */
  private regionOf(
    projectId: string,
    residencies: readonly Residency[],
  ): { cell: string; label: string } | undefined {
    const cell = /^proj_([a-z][a-z0-9]{1,15})_[^_]+$/.exec(projectId)?.[1];
    if (cell === undefined || residencies.length === 0) {
      return undefined;
    }
    const jurisdiction = residencies.find((residency) => {
      return residency.id === cell;
    })?.jurisdiction;
    return { cell, label: jurisdiction ? `${cell} (${jurisdiction.toUpperCase()})` : cell };
  }

  /**
   * When the claim window of an unclaimed project closes: the server's
   * `claim_deadline`, or, from a server that does not answer it, the window
   * counted from the project's creation.
   *
   * @param created - The project the server made.
   * @returns The deadline.
   */
  private claimDeadline(created: CreatedProject): Date {
    const answered =
      created.claim_deadline === undefined ? Number.NaN : Date.parse(created.claim_deadline);
    return Number.isNaN(answered) ? Claim.deadline(created.created_at) : new Date(answered);
  }

  /**
   * The summary's line about the claim deadline. On a deployment with cells
   * the cell deletes a project nobody claimed when the window closes; without
   * cells nothing is deleted, and the window only ends the claim.
   *
   * @param deadline - When the window closes.
   * @param cells - Whether the server has cells.
   * @returns The line.
   */
  private claimLine(deadline: Date, cells: boolean): string {
    const when = Claim.formatDeadline(deadline);
    return cells
      ? `Claim it before ${when}, or it is deleted with its data`
      : `Claim it before ${when}; after that it can no longer be claimed`;
  }

  /**
   * Writes the files that link the folder to a project just created: its
   * credential, `zitadel.json`, the default configuration and the meta-schemas.
   *
   * @param project - The folder's project.
   * @param created - The project the server made.
   * @param flags - The choices the run was given.
   * @param where - The server it is on, and the address the CLI reaches it at.
   * @returns Whether the configuration holds the sign-up policy, and what was written.
   */
  private async linkFolder(
    project: Project,
    created: CreatedProject,
    flags: Admitted<typeof ProjectCreate>["flags"],
    where: { server: string; baseUrl: string },
  ) {
    const { server, baseUrl } = where;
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
    return { signupPolicy, configuration, meta };
  }

  /**
   * A failure after the project was made, saying which project it is: it
   * exists on the server, and whatever of its credential reached the disk is
   * all there is of it.
   *
   * @param error - What failed.
   * @param projectId - The project the server made.
   * @returns The error to end the run with, with the project's id in its message and details.
   */
  private namingTheProject(error: unknown, projectId: string): ZitadelError {
    const cause = this.worded(error);
    const id = escapeControlCharacters(projectId);
    return new ZitadelError(
      cause.code,
      `Created project ${id}, but linking this folder to it failed: ${cause.message}`,
      {
        hint: `The project exists on the server, and its secret is in .zitadel/secret if that was written. Fix what failed, then write the missing files by hand, or remove .zitadel/secret and zitadel.json and run the command again, which creates another project.${cause.hint === undefined ? "" : ` ${cause.hint}`}`,
        details: {
          project_id: projectId,
          ...(cause.details === undefined ? {} : { cause: cause.details }),
        },
      },
    );
  }

  /**
   * Names the server's MCP endpoint in `.mcp.json`. The project and its files
   * are there already, and an agent can be connected by hand, so a failure,
   * or a file that names another endpoint, is a warning.
   *
   * @param project - The folder's project.
   * @param server - The server it is on.
   * @returns Whether the file was written, and the warning, if any.
   */
  private async connectMcpClient(
    project: Project,
    server: string,
  ): Promise<{ written: boolean; warning?: string }> {
    try {
      const written = await project.connectMcpClient(server);
      const other = await project.otherMcpEndpoint(server);
      return other === undefined
        ? { written }
        : {
            written,
            warning: escapeControlCharacters(
              `.mcp.json already points its "zitadel" server at ${other}, so an agent started here talks to that endpoint rather than ${server}'s. Change its url if that is not meant.`,
            ),
          };
    } catch (error) {
      if (isCancellation(error) || this.signal.aborted) {
        throw error;
      }
      return {
        written: false,
        warning: `Could not write .mcp.json, so no agent is connected to the server's MCP endpoint: ${toZitadelError(error).message}`,
      };
    }
  }

  /**
   * Checks, before the project is made, that the run can write every file it
   * writes after: each is writable, a secret is not on a link, and the env
   * files hold no other project's `ZITADEL_` values unless `--force` says to
   * replace them. A run refused here leaves nothing on the server.
   *
   * @param plan - The default configuration, as {@link planned} planned it.
   * @param flags - The choices the run was given.
   * @throws {@link ZitadelError} For the first file it could not write, or an
   *   env file that already names a project.
   */
  private async preflight(
    plan: Awaited<ReturnType<ProjectCreate["planned"]>>,
    flags: Admitted<typeof ProjectCreate>["flags"],
  ): Promise<void> {
    const developmentEnv = Project.envFileName("development");
    const meta = await MetaSchemas.of(this.cliVersion).write(this.folder, { dryRun: true });
    const targets: ReadonlyArray<{ path: string; sensitive?: boolean }> = [
      { path: ".gitignore" },
      { path: ".zitadel/secret", sensitive: true },
      { path: developmentEnv, sensitive: true },
      { path: APP_ENV_FILE, sensitive: true },
      { path: "zitadel.json" },
      ...plan.change.changedPaths.map((path) => {
        return { path };
      }),
      ...meta.written.map((artifact) => {
        return { path: artifact.path };
      }),
    ];
    for (const target of targets) {
      await this.folder
        .checkWritable(target.path, { sensitive: target.sensitive === true })
        .catch((error: unknown) => {
          const cause = this.worded(error);
          throw new ZitadelError(cause.code, `Cannot write ${target.path}: ${cause.message}`, {
            hint: `Nothing was created. ${cause.hint ?? "Make the file writable, then run the command again."}`,
            ...(cause.details === undefined ? {} : { details: cause.details }),
          });
        });
    }
    if (flags.force) {
      return;
    }
    const server = this.meta.source ?? "";
    const issuer = flags.origin[0] ?? "";
    const shared = { ZITADEL_URL: server, ZITADEL_ISSUER: issuer };
    const fresh = ["ZITADEL_PROJECT_ID", "ZITADEL_PROJECT_SECRET", "ZITADEL_PUBLISHABLE_KEY"];
    const publicKeys =
      flags.publicPrefix === undefined
        ? []
        : [
            `${flags.publicPrefix}ZITADEL_PROJECT_ID`,
            `${flags.publicPrefix}ZITADEL_PUBLISHABLE_KEY`,
          ];
    for (const [file, expected] of [
      [developmentEnv, { ...shared }],
      [APP_ENV_FILE, { ...shared, ZITADEL_ENVIRONMENT: "development" }],
    ] as const) {
      const keys = await this.otherProjectKeys(file, expected, [
        ...fresh,
        ...(file === APP_ENV_FILE ? publicKeys : []),
      ]);
      if (keys.length > 0) {
        throw refusalError(ENV_CONFLICT_REFUSAL, { file, keys: keys.join(", ") });
      }
    }
  }

  /**
   * The keys an env file already sets to a value the new project's would
   * replace: a known one to another value, a fresh one to any value.
   *
   * @param file - The env file, in the project's root.
   * @param known - The keys whose new value is known before the project is made, and it.
   * @param fresh - The keys the new project gives a value nothing can hold yet.
   * @returns The keys, in the order the run writes them.
   */
  private async otherProjectKeys(
    file: string,
    known: Readonly<Record<string, string>>,
    fresh: ReadonlyArray<string>,
  ): Promise<string[]> {
    const text = await File.of(join(this.folder.rootDir, file)).readIfExists();
    if (text === undefined) {
      return [];
    }
    const held = parseEnv(text);
    return [...Object.keys(known), ...fresh].filter((key) => {
      const value = held[key];
      return value !== undefined && value !== "" && value !== known[key];
    });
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
      ...(created.team_id === undefined ? {} : { team_id: created.team_id }),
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

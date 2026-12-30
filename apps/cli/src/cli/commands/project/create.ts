import { basename, join } from "node:path";
import { parseEnv } from "node:util";

import { Flags } from "@oclif/core";
import { DEFAULT_SETUP_USE_CASE, SETUP_USE_CASES } from "@zitadel/config/defaults";
import { PROJECT_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import { z } from "zod";

import {
  BackendError,
  type CreatedProject,
  createZitadelClient,
  Origins,
  ProjectService,
  sendsInClear,
  serverOf,
  UnauthorizedError,
} from "@/lib/backend";
import { AdminClaim, ownerTeams } from "@/lib/claim";
import { isCancellation, toZitadelError, ZitadelError } from "@/lib/errors";
import { File } from "@/lib/folder";
import { MetaSchemas } from "@/lib/meta-schemas";
import { Project } from "@/lib/project";
import { Runtime } from "@/lib/runtime";
import { LocalRuntime } from "@/lib/server";
import { Spelling } from "@/lib/suggestion";
import { relatedFlags } from "@/lib/suggestion/relations";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { FileExistsError } from "@/lib/zitadel";
import { SignInError } from "@/lib/sign-in";
import { CommandGroups } from "@/cli/commands/groups";
import { ServerCommand } from "@/cli/commands/server-command";
import { type Admitted, BaseCommand, type CommandResult, nonBlankString } from "@/cli/core";
import type { Facts } from "@/cli/core/base";
import { givenPersonToken, type PersonToken, personTokenAt } from "@/cli/core/credentials";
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

/** How a create is refused whose person's token the server does not take. */
const OWNER_TOKEN_REJECTED_REFUSAL = {
  code: "E_AUTH",
  message: "{server} did not accept {credential}, so no project was created",
  hint: "The project is created as you with ZITADEL_TOKEN, else with your `zitadel login` sign-in. Set ZITADEL_TOKEN to a personal access token {server} issued, or sign in again with `zitadel login` in a terminal; or pass --anonymous to create it without your credential.",
  details: { server: "{server}", credential: "{credential}" },
  next: ["{retry}"],
} as const satisfies Refusal;

/**
 * How a create is refused on a server off this machine over plain HTTP: the
 * server answers with the project's secret, which every later command sends
 * back, so the rule the CLI's client follows for a credential refuses it
 * before anything is created rather than leave a project behind.
 */
const PLAIN_HTTP_REFUSAL = {
  code: "E_VALIDATION",
  message: "A project is not created on {server} over plain HTTP",
  hint: "The server answers with the project's secret, which anyone on the network between you and {server} could read and act with, and the commands that follow send it back. Name the server with https://, or, when that network is one you trust (a container network, a VPN), set ZITADEL_ALLOW_INSECURE_HTTP=1 (exactly 1) in the shell that runs the CLI: a .env file in the folder cannot set it.",
  details: { server: "{server}" },
} as const satisfies Refusal;

/** How a create is refused whose person's token lacks a scope the create needs. */
const OWNER_SCOPE_REFUSAL = {
  code: "E_AUTH",
  message:
    "ZITADEL_TOKEN does not hold every scope the command needs, so {server} created no project",
  hint: "It needs project.write and, without --team, team.read, and team.write to make you a team when you have none. `zitadel personal-access-token create` creates such a token when your `zitadel login` sign-in holds the scopes itself. Or pass --anonymous to create the project without your credential.",
  details: { server: "{server}", scopes: "project.write, team.read, team.write" },
  next: ["{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in lacks a scope the create needs. */
const SIGN_IN_SCOPE_REFUSAL = {
  code: "E_AUTH",
  message:
    "Your sign-in does not hold every scope the command needs, so {server} created no project",
  hint: "Run `zitadel login` in a terminal again and tick project.write, team.read and team.write on the consent page, or pass --anonymous to create the project without your credential. A personal access token cannot hold a scope the sign-in that creates it lacks.",
  details: { server: "{server}", scopes: "project.write, team.read, team.write" },
  next: ["{login}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in ended before it could be sent. */
const SIGN_IN_ENDED_REFUSAL = {
  code: "E_AUTH",
  message: "Your sign-in at {server} ended, so no project was created",
  hint: "The project is created as you with your sign-in. Run `zitadel login` in a terminal again, or pass --anonymous to create it without your credential.",
  details: { server: "{server}" },
  next: ["{login}", "{retry}"],
} as const satisfies Refusal;

/**
 * How a create is refused that would send `ZITADEL_TOKEN` to the cloud while
 * the shell's `ZITADEL_URL` names another server: `project create` goes to the
 * cloud unless `--server` names a server, and the token is most likely the
 * other server's.
 */
const TOKEN_FOR_ANOTHER_SERVER_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message: "ZITADEL_TOKEN is not sent to {server}, because the shell's ZITADEL_URL names {named}",
  hint: "The command creates the project on the server --server names, else on the cloud, and does not read ZITADEL_URL. Pass --server {named} to create it there, or pass --anonymous to create it on {server} without your credential.",
  details: { server: "{server}", named: "{named}" },
  next: ["{there}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in could not be refreshed or read. */
const SIGN_IN_UNUSABLE_REFUSAL = {
  code: "E_AUTH",
  message: "Your sign-in at {server} could not be used, so no project was created: {cause}",
  hint: "The project is created as you with your sign-in. Run `zitadel login` in a terminal again, or pass --anonymous to create it without your credential.",
  details: { server: "{server}", reason: "{reason}" },
  next: ["{login}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in's server could not be reached to refresh it. */
const SIGN_IN_UNREACHABLE_REFUSAL = {
  code: "E_NETWORK",
  message: "Your sign-in at {server} could not be refreshed, so no project was created: {cause}",
  hint: "The project is created as you with your sign-in, which needed a fresh token from a server that did not answer. Check the connection and run the command again, or pass --anonymous to create it without your credential.",
  details: { server: "{server}" },
  next: ["{again}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose person can give the project to several teams. */
const SEVERAL_TEAMS_REFUSAL = {
  code: "E_VALIDATION",
  message: "You are an admin of several teams on {server}, so say which one owns the project",
  hint: "Pass --team with one of: {teams}.",
  details: { server: "{server}", teams: "{teams}" },
  next: ["{first}"],
} as const satisfies Refusal;

/** How a create is refused whose person is no admin of the team it names. */
const TEAM_DENIED_REFUSAL = {
  code: "E_AUTH",
  message: "You are not an admin of the team {team} on {server}, so no project was created",
  hint: "Leave --team out for a team you are an admin of, or ask an admin of the team. Pass --anonymous to create the project without your credential.",
  details: { server: "{server}", team: "{team}" },
  next: ["{retry}"],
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
 * code: Next.js, Nuxt, Vite, Qwik Router, Astro and Remix.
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
    "Create a project and link this folder to it.\n\nWrites the project's secret into .zitadel/secret and the env files, which are kept out of version control, and the default configuration into .zitadel/. Prints the project's id, never its secret. Deploy the configuration next.\n\nThe project is created as you, as every command that acts as you is: with ZITADEL_TOKEN, else with the sign-in login kept. The team --team names owns it at once, else the one team you are an admin of; without one, the command makes you one. The credential needs the project.write scope and, without --team, team.read, and team.write to make a team. With neither, or with --anonymous, the project is created with no owner, and is claimed later or, on a local server, attached to the local admin's team.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> project create --origin http://localhost:3000",
    "<%= config.bin %> project create --name shop --origin http://localhost:5173 --use-case business --server local",
    {
      description: "Say which of your teams owns the project:",
      command: "<%= config.bin %> project create --origin http://localhost:3000 --team <team>",
    },
    {
      description: "Create the project without your credential, even when you are signed in:",
      command: "<%= config.bin %> project create --origin http://localhost:3000 --anonymous",
    },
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
      "link-target": nonBlankString({
        description:
          "The URL of the login page that a link opens when the server creates the link outside a browser request: one of the --origin URLs followed by a path, like https://app.acme.com/login.",
      }),
      "use-case": Flags.option({
        description: "Which fields the default user schema asks for: who signs in to the app.",
        options: SETUP_USE_CASES,
        default: DEFAULT_SETUP_USE_CASE,
      })(),
      "public-prefix": Flags.option({
        description:
          "Also write the project's id and publishable key, which a browser may hold, into .env.local under this prefix, for the app's browser code: NEXT_PUBLIC_ for Next.js, NUXT_PUBLIC_ for Nuxt, VITE_ for a Vite app, PUBLIC_ for Qwik Router, Astro and Remix.",
        options: PUBLIC_PREFIXES,
      })(),
      force: Flags.boolean({
        description:
          "Replace the ZITADEL_ values the env files already hold, which name another project.",
      }),
      team: nonBlankString({
        description:
          "The id of the team that owns the project, one you are an admin of. Needed only when you are an admin of several.",
      }),
      anonymous: Flags.boolean({
        description:
          "Create the project without your credential, instead of as you with ZITADEL_TOKEN or the sign-in login kept: it is claimed later or, on a local server, attached to the local admin's team.",
      }),
    },
    { origin: { required: true }, team: { exclusive: ["anonymous"] } },
  );

  /** The person's credential the project was created with, once the run has one. */
  private ownedWith: PersonToken["via"] | undefined;

  /**
   * That the run acted as the person, when it created the project with their
   * credential: telemetry's `credential` says `person`, as for every command
   * that acts as you; never which credential, nor the token.
   *
   * @returns The facts, with the layers below.
   */
  protected override describe(): Facts {
    return {
      ...super.describe(),
      credential: this.ownedWith === undefined ? undefined : "person",
    };
  }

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
    const baseUrl = await LocalRuntime.addressFor(this.folder.rootDir, this.meta.source ?? "");
    refusePlainHttp(baseUrl);
    const owner = await this.ownerToken(flags.anonymous, baseUrl);
    await this.preflight(await this.planned(project, flags), flags);
    return dryRunResult({
      verb: "create",
      topic: "project",
      id: this.nameOf(flags),
      clause: `on ${this.meta.source ?? ""} ${
        owner === undefined
          ? "without your credential"
          : owner.via === "ZITADEL_TOKEN"
            ? "as you, with ZITADEL_TOKEN"
            : "as you, with your sign-in"
      }`,
      ...(owner === undefined
        ? {}
        : {
            warnings: [
              "The server was not asked: whether it accepts the credential, with the scopes the run needs, and which team would own the project is known only on the real run.",
            ],
          }),
      body: {
        name: this.nameOf(flags),
        origins: flags.origin.map((pattern) => {
          return { pattern, kind: "primary" };
        }),
        ...(flags.linkTarget === undefined ? {} : { link_target: flags.linkTarget }),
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
    refusePlainHttp(baseUrl);
    const owner = await this.ownerToken(flags.anonymous, baseUrl).catch(async (error: unknown) => {
      throw error instanceof SignInError ? await this.signInRefused(error, server) : error;
    });
    this.ownedWith = owner?.via;
    await this.preflight(await this.planned(project, flags), flags);
    const ignored = await project.ignoreSecrets();

    const created = await this.asOwner(owner, server, flags.team, async () => {
      const team = owner && (flags.team ?? (await this.owningTeam(baseUrl, server, owner)));
      return this.projects(baseUrl, owner?.token).create({
        name: this.nameOf(flags),
        origins: flags.origin.map((pattern) => {
          return { pattern, kind: "primary" as const };
        }),
        ...(flags.linkTarget === undefined ? {} : { link_target: flags.linkTarget }),
        seed_defaults: false,
        ...(team === undefined ? {} : { team_id: team }),
      });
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
      // A server that does not know link_target drops it without an error.
      ...(flags.linkTarget !== undefined && created.link_target === undefined
        ? [
            "The server does not take a link target when it creates a project, so the project has none",
          ]
        : []),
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
   * The person's token the project is created with, so that a team of theirs
   * owns it from the start: the shared rule every command that acts as
   * you follows, `ZITADEL_TOKEN` else the sign-in `zitadel login` kept
   * ({@link personTokenAt}). The run's server is `--server` or the cloud,
   * which both take `ZITADEL_TOKEN`; but with no `--server`, a shell whose
   * `ZITADEL_URL` names another server holds a token meant for that one, so
   * it is not sent to the cloud.
   *
   * @param anonymous - Whether `--anonymous` asked for no owner.
   * @param baseUrl - The address the project is created at, where the sign-in is looked up first.
   * @returns The token, or undefined to create the project with no owner.
   * @throws {ZitadelError} `E_CREDENTIAL_MISSING` when `ZITADEL_TOKEN` is held
   *   back from the server and nobody signed in there, or would go to the
   *   cloud while the shell's `ZITADEL_URL` names another server.
   */
  private async ownerToken(anonymous: boolean, baseUrl: string): Promise<PersonToken | undefined> {
    if (anonymous) {
      return undefined;
    }
    const server = this.meta.source ?? "";
    const named = this.env.ZITADEL_URL?.trim();
    if (
      !this.meta.serverFlag &&
      named !== undefined &&
      named !== "" &&
      originOf(named) !== originOf(server) &&
      givenPersonToken(this.env, undefined).token !== undefined
    ) {
      throw refusalError(
        TOKEN_FOR_ANOTHER_SERVER_REFUSAL,
        { server, named },
        {
          there: await this.again("project:create", { with: { server: named } }),
          retry: await this.again("project:create", {
            without: ["team"],
            with: { anonymous: true },
          }),
        },
      );
    }
    return personTokenAt(server, this.meta.serverFlag ? "--server" : undefined, {
      env: this.env,
      signal: this.signal,
      dryRun: this.meta.dryRun,
      address: baseUrl,
    });
  }

  /**
   * The projects of the server, created anonymously or as the person.
   *
   * @param baseUrl - The address the CLI reaches the server at.
   * @param token - The person's credential, when the run was given one.
   * @returns The service.
   */
  private projects(baseUrl: string, token?: string): ProjectService {
    return new ProjectService(this.clientOf(baseUrl, token));
  }

  /**
   * The server's client, with no credential or as the person.
   *
   * @param baseUrl - The address the CLI reaches the server at.
   * @param token - The person's credential, when the run was given one.
   * @returns The client.
   */
  private clientOf(baseUrl: string, token?: string) {
    return createZitadelClient({
      userAgent: Runtime.current().userAgent(),
      baseUrl,
      ...(token === undefined ? {} : { token }),
      signal: this.signal,
    });
  }

  /**
   * The team that owns the project when `--team` names none: the one the
   * person is an admin of, made here when they have none.
   *
   * @param baseUrl - The address the CLI reaches the server at.
   * @param server - The server the project is created on.
   * @param owner - The person's token.
   * @returns The team's id.
   * @throws {@link ZitadelError} `E_VALIDATION` when they could mean several.
   */
  private async owningTeam(baseUrl: string, server: string, owner: PersonToken): Promise<string> {
    const [team, ...others] = await ownerTeams(this.clientOf(baseUrl, owner.token));
    if (others.length > 0) {
      throw refusalError(
        SEVERAL_TEAMS_REFUSAL,
        {
          server,
          teams: [team, ...others]
            .map(({ id, name }) => {
              return `${id} (${name})`;
            })
            .join(", "),
        },
        { first: await this.again("project:create", { with: { team: team.id } }) },
      );
    }
    return team.id;
  }

  /**
   * Runs what the person's token is sent with, wording what the server refuses it for.
   *
   * @param owner - The person's token, or undefined for a run without one.
   * @param server - The server it is sent to.
   * @param team - The team `--team` names.
   * @param run - The requests.
   * @returns What `run` answers.
   */
  private async asOwner<T>(
    owner: PersonToken | undefined,
    server: string,
    team: string | undefined,
    run: () => Promise<T>,
  ): Promise<T> {
    return run().catch(async (error: unknown) => {
      throw owner === undefined ? error : await this.refusedAsOwner(error, server, owner, team);
    });
  }

  /**
   * A create the server refused as the person, as the refusal that says what
   * about the credential or its owner is missing, offering the same run with
   * `--anonymous`; any other failure as it is.
   *
   * @param error - What the create failed with.
   * @param server - The server it was sent to.
   * @param owner - The person's token the create was sent with.
   * @param team - The team `--team` names.
   * @returns The error to end the run with.
   */
  private async refusedAsOwner(
    error: unknown,
    server: string,
    owner: PersonToken,
    team: string | undefined,
  ): Promise<unknown> {
    const forbidden = error instanceof BackendError && error.status === 403;
    const code = forbidden ? error.serverCode : undefined;
    if (
      !(error instanceof UnauthorizedError) &&
      code !== "auth.scope_insufficient" &&
      (code !== "auth.permission_denied" || team === undefined)
    ) {
      return error;
    }
    const credential = owner.via === "ZITADEL_TOKEN" ? "ZITADEL_TOKEN" : "your sign-in";
    const retry = await this.again("project:create", {
      without: ["team"],
      with: { anonymous: true },
    });
    if (error instanceof UnauthorizedError) {
      return refusalError(OWNER_TOKEN_REJECTED_REFUSAL, { server, credential }, { retry });
    }
    if (code === "auth.permission_denied") {
      return refusalError(TEAM_DENIED_REFUSAL, { server, team: team ?? "" }, { retry });
    }
    return owner.via === "ZITADEL_TOKEN"
      ? refusalError(OWNER_SCOPE_REFUSAL, { server }, { retry })
      : refusalError(
          SIGN_IN_SCOPE_REFUSAL,
          { server },
          { login: { id: "login", flags: { server } }, retry },
        );
  }

  /**
   * How a sign-in that could not give the owner's token stops the run: before
   * anything is created, with the same command with `--anonymous` beside the
   * way to fix the sign-in, whatever went wrong with it; a refresh refused
   * over plain HTTP keeps its own wording, since `--anonymous` does not make
   * that server safe to send the project's secret to either.
   *
   * @param error - Why the sign-in gave no token.
   * @param server - The server the project was to be created on.
   * @returns The refusal to throw.
   */
  private async signInRefused(error: SignInError, server: string): Promise<ZitadelError> {
    const retry = await this.again("project:create", {
      without: ["team"],
      with: { anonymous: true },
    });
    const login = { id: "login", flags: { server } } as const;
    switch (error.reason) {
      case "sign-in-insecure-transport":
        return this.worded(error);
      case "sign-in-ended":
        return refusalError(SIGN_IN_ENDED_REFUSAL, { server }, { login, retry });
      case "sign-in-unreachable":
        return refusalError(
          SIGN_IN_UNREACHABLE_REFUSAL,
          { server, cause: error.message },
          { again: await this.again("project:create", {}), retry },
        );
      default:
        return refusalError(
          SIGN_IN_UNUSABLE_REFUSAL,
          { server, cause: error.message, reason: error.reason },
          { login, retry },
        );
    }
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
      .planStarterConfig({ useCase: flags.useCase }, signupPolicy)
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

/**
 * Refuses a create on a server off this machine over plain HTTP, unless
 * `ZITADEL_ALLOW_INSECURE_HTTP=1` says the network is trusted.
 *
 * @param baseUrl - The address the project would be created at.
 * @throws {ZitadelError} `E_VALIDATION` when the project's secret would come back in clear.
 */
function refusePlainHttp(baseUrl: string): void {
  if (sendsInClear(baseUrl)) {
    throw refusalError(PLAIN_HTTP_REFUSAL, { server: serverOf(baseUrl) });
  }
}

/**
 * The origin of a server's address, to tell two servers apart however they
 * are spelled; the address itself when it is no URL.
 *
 * @param address - The address.
 * @returns Its origin.
 */
function originOf(address: string): string {
  return URL.canParse(address) ? new URL(address).origin : address;
}

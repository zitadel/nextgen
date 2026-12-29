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
  ForbiddenError,
  onThePlatform,
  Origins,
  ProjectService,
  type Residency,
  sendsInClear,
  serverOf,
  TeamService,
  UnauthorizedError,
} from "@/lib/backend";
import { AdminClaim, Claim } from "@/lib/claim";
import { isCancellation, toZitadelError, ZitadelError } from "@/lib/errors";
import { File } from "@/lib/folder";
import { MetaSchemas } from "@/lib/meta-schemas";
import { Project } from "@/lib/project";
import { cellOfProject } from "@/lib/project/cell";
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
import { Promptable } from "@/cli/core/promptable";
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
  hint: "The project is created as you with ZITADEL_TOKEN, else with your `zitadel login` sign-in. Set ZITADEL_TOKEN to a personal access token {server} issued, or sign in again with `zitadel login` in a terminal{unowned}.",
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

/** How a create is refused whose person's token lacks the scope that creates a project. */
const OWNER_SCOPE_REFUSAL = {
  code: "E_AUTH",
  message: "ZITADEL_TOKEN does not hold the project.write scope, so {server} created no project",
  hint: "Set ZITADEL_TOKEN to a personal access token that holds project.write, as `zitadel personal-access-token create --name <name> --scope project.write` creates when your `zitadel login` sign-in holds project.write itself{unowned}.",
  details: { server: "{server}", scope: "project.write" },
  next: ["{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in lacks the scope that creates a project. */
const SIGN_IN_SCOPE_REFUSAL = {
  code: "E_AUTH",
  message: "Your sign-in does not hold the project.write scope, so {server} created no project",
  hint: "Run `zitadel login` in a terminal again and tick project.write on the consent page{unowned}. A personal access token cannot hold a scope the sign-in that creates it lacks.",
  details: { server: "{server}", scope: "project.write" },
  next: ["{login}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in ended before it could be sent. */
const SIGN_IN_ENDED_REFUSAL = {
  code: "E_AUTH",
  message: "Your sign-in at {server} ended, so no project was created",
  hint: "The project is created as you with your sign-in. Run `zitadel login` in a terminal again{unowned}.",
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
  hint: "The command creates the project on the server --server names, else on the cloud, and does not read ZITADEL_URL. Pass --server {named} to create it there{unowned}.",
  details: { server: "{server}", named: "{named}" },
  next: ["{there}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in could not be refreshed or read. */
const SIGN_IN_UNUSABLE_REFUSAL = {
  code: "E_AUTH",
  message: "Your sign-in at {server} could not be used, so no project was created: {cause}",
  hint: "The project is created as you with your sign-in. Run `zitadel login` in a terminal again{unowned}.",
  details: { server: "{server}", reason: "{reason}" },
  next: ["{login}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose sign-in's server could not be reached to refresh it. */
const SIGN_IN_UNREACHABLE_REFUSAL = {
  code: "E_NETWORK",
  message: "Your sign-in at {server} could not be refreshed, so no project was created: {cause}",
  hint: "The project is created as you with your sign-in, which needed a fresh token from a server that did not answer. Check the connection and run the command again{unowned}.",
  details: { server: "{server}" },
  next: ["{again}", "{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose credential's account has no personal team yet. */
const OWNER_WITHOUT_TEAM_REFUSAL = {
  code: "E_AUTH",
  message:
    "The account behind {credential} has no personal team on {server} yet, so no project was created",
  hint: "A project created as you belongs to your account's personal team, which {server} provisions the next time the account signs in there, in the console or with `zitadel login`. Sign in once, then run the command again{unowned}.",
  details: { server: "{server}", credential: "{credential}" },
  next: ["{retry}"],
} as const satisfies Refusal;

/** How a create is refused whose credential's account has a personal team that is not active. */
const OWNER_TEAM_INACTIVE_REFUSAL = {
  code: "E_AUTH",
  message:
    "The personal team of the account behind {credential} is not active on {server}, so no project was created",
  hint: "A project created as you belongs to your account's personal team. The account's membership in it was removed, suspended or never accepted, and signing in again does not restore it: ask an administrator of {server}{unowned}.",
  details: { server: "{server}", credential: "{credential}" },
  next: ["{retry}"],
} as const satisfies Refusal;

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

/**
 * What `--team` holds when it can only be a team's id: `team_` and the ULID
 * the server mints. Anything else that starts with `team_` may be a name.
 */
const TEAM_ID = /^team_[0-7][0-9A-HJKMNP-TV-Z]{25}$/;

/** How a create is refused that names no cell on a server that has some, and cannot ask. */
const RESIDENCY_REQUIRED_REFUSAL = {
  code: "E_VALIDATION",
  message: "Name the cell {server} keeps the project's data in",
  hint: "The data stays in that cell for good, so none is chosen for you. Run the command again with --residency and one of its cells: {cells}.",
  details: { server: "{server}", cells: "{cells}" },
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

/** How a team is refused to a run that creates the project without a person. */
const TEAM_SIGNED_OUT_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message:
    "Only a person who is signed in chooses the team that owns a project, and this run creates the project without a person on {server}",
  hint: "Run `zitadel login` in a terminal first, or set ZITADEL_TOKEN to a personal access token of an admin of the team. Without --team, a project created as you belongs to your personal team.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/** How a team name that names none of the person's teams is refused. */
const TEAM_UNNAMED_REFUSAL = {
  code: "E_NOT_FOUND",
  message: 'No team named "{team}" on {server}, so no project was created',
  hint: "Name a team of the platform you are an admin of, by its name or its id. `zitadel api /platform/users/me/teams` lists the teams you belong to.",
  details: { team: "{team}", server: "{server}" },
} as const satisfies Refusal;

/** How a team name is refused that the person's credential may not look up. */
const TEAM_UNREADABLE_REFUSAL = {
  code: "E_AUTH",
  message: 'The team "{team}" could not be looked up on {server}, so no project was created',
  hint: "Looking a team up by its name needs the team.read scope, which the credential does not hold. Pass the team's id (team_…) instead, which needs no lookup.",
  details: { team: "{team}", server: "{server}" },
} as const satisfies Refusal;

/** How a team is refused that the person cannot see: missing, deactivated, or not theirs. */
const TEAM_NOT_FOUND_REFUSAL = {
  code: "E_NOT_FOUND",
  message: "{server} has no active team {team} that you belong to, so no project was created",
  hint: "Name a team of the platform you are an admin of. `zitadel api /platform/users/me/teams` lists the teams you belong to; leave out --team to have your personal team own the project.",
  details: { team: "{team}", server: "{server}" },
} as const satisfies Refusal;

/** How a team is refused that the person belongs to without being its admin. */
const TEAM_ADMIN_REQUIRED_REFUSAL = {
  code: "E_AUTH",
  message: "You are not an admin of the team {team}, so no project was created",
  hint: "Only a team's admins may have it own a project. Ask one of its admins to make you an admin of it, or leave out --team to have your personal team own the project.",
  details: { team: "{team}", server: "{server}" },
} as const satisfies Refusal;

/**
 * How a run ends whose server did not take --team: a server without team_id
 * on createProject ignores it and gives the project to the person's personal
 * team, which no operation moves to another team yet.
 */
const TEAM_IGNORED_REFUSAL = {
  code: "E_NOT_IMPLEMENTED",
  message:
    "{server} did not take --team: it created project {project}, but it is owned by {owner}, not by the team {team}",
  hint: "The server predates choosing a project's team. Upgrade it to a version whose createProject takes team_id, then create the project again; {project} was not linked to this folder.",
  details: { team: "{team}", server: "{server}", project: "{project}", owner: "{owner}" },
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
export default class ProjectCreate extends Telemetered(
  Promptable(Previewable(ServerCommand(BaseCommand))),
) {
  static override description =
    "Create a project and link this folder to it.\n\nWrites the project's secret into .zitadel/secret and the env files, which are kept out of version control, and the default configuration into .zitadel/. Prints the project's id, never its secret. Deploy the configuration next.\n\nThe project is created as you, as every command that acts as you is: with ZITADEL_TOKEN, else with the sign-in login kept. Your personal team owns it at once, or the team --team names, one of the platform's you are an admin of; the credential needs the project.write scope. With neither credential, or with --anonymous, the project is created with no owner, and is claimed later or, on a local server, attached to the local admin's team.\n\nOn a server with cells, --residency names the one that keeps the project's data: a terminal is asked for it, and any other run without it is refused.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> project create --origin http://localhost:3000",
    "<%= config.bin %> project create --name shop --origin http://localhost:5173 --preset passkey-first --server local",
    "<%= config.bin %> project create --origin http://localhost:3000 --residency us1",
    {
      description: "Have a shared team you are an admin of own the project:",
      command: '<%= config.bin %> project create --origin http://localhost:3000 --team "Acme Corp"',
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
          "Also write the project's id and publishable key, which a browser may hold, into .env.local under this prefix, for the app's browser code: NEXT_PUBLIC_ for Next.js, NUXT_PUBLIC_ for Nuxt, VITE_ for a Vite app, PUBLIC_ for Qwik Router, Astro and Remix.",
        options: PUBLIC_PREFIXES,
      })(),
      force: Flags.boolean({
        description:
          "Replace the ZITADEL_ values the env files already hold, which name another project.",
      }),
      anonymous: Flags.boolean({
        description:
          "Create the project without your credential, instead of as you with ZITADEL_TOKEN or the sign-in login kept: it is claimed later or, on a local server, attached to the local admin's team.",
      }),
      residency: Flags.custom<string>({ parse: reads(RESIDENCY) })({
        description:
          "The cell the project's data is kept in for good, such as eu1 or us1: one the server lists. Required on a server with cells, where a terminal is asked for it; a server without cells takes none.",
      }),
      team: nonBlankString({
        description:
          "The team of the platform that owns the project, by its name or its id: one you are an admin of, such as your company's, in place of your personal team. The project is created as you, so it cannot go with --anonymous.",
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
    const owner = await this.ownerToken(flags, baseUrl);
    this.refuseTeamWithoutPerson(flags.team, owner);
    const { residency } = await this.placement(flags.residency, baseUrl);
    await this.preflight(await this.planned(project, flags), flags);
    return dryRunResult({
      verb: "create",
      topic: "project",
      id: this.nameOf(flags),
      clause: `on ${this.meta.source ?? ""}${residency === undefined ? "" : ` in the cell ${residency}`}${flags.team === undefined ? "" : ` for the team ${flags.team}`} ${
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
              flags.team === undefined
                ? "The server was not asked: whether it accepts the credential, with the project.write scope, and gives you a personal team to own the project is known only on the real run."
                : "The server was not asked: whether it accepts the credential, with the project.write scope, and whether you are an admin of the team is known only on the real run.",
              ...(flags.team === undefined || TEAM_ID.test(flags.team)
                ? []
                : [
                    "The team was not looked up: team_id in the body stands for its id, which the real run finds by the name, and no server takes the body as it is.",
                  ]),
            ],
          }),
      body: this.request(
        flags,
        flags.team === undefined || TEAM_ID.test(flags.team)
          ? flags.team
          : `<the id of the team ${flags.team}>`,
      ),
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
    const owner = await this.ownerToken(flags, baseUrl).catch(async (error: unknown) => {
      throw error instanceof SignInError
        ? await this.signInRefused(error, server, flags.team)
        : error;
    });
    this.ownedWith = owner?.via;
    this.refuseTeamWithoutPerson(flags.team, owner);
    const { residency, residencies } = await this.placement(flags.residency, baseUrl);
    const teamId = await this.teamOf(flags.team, owner, baseUrl);
    await this.preflight(await this.planned(project, flags), flags);
    const ignored = await project.ignoreSecrets();

    const created = await this.projects(baseUrl, owner?.token)
      .create(this.request(flags, teamId), residency)
      .catch(async (error: unknown) => {
        const misdirected = this.misdirected(error, server);
        if (misdirected !== error || owner === undefined) {
          throw misdirected;
        }
        throw (
          this.refusedTeam(error, server, flags.team) ??
          (await this.refusedAsOwner(error, server, owner, flags.team))
        );
      });
    this.debug(`Created project ${escapeControlCharacters(created.id)}`);
    if (teamId !== undefined && created.team_id !== teamId) {
      throw refusalError(TEAM_IGNORED_REFUSAL, {
        team: flags.team ?? teamId,
        server,
        project: created.id,
        owner: created.team_id === undefined ? "no team" : `the team ${created.team_id}`,
      });
    }

    const { signupPolicy, configuration, meta } = await this.linkFolder(project, created, flags, {
      server,
      baseUrl,
    }).catch((error: unknown) => {
      if (isCancellation(error) || this.signal.aborted) {
        throw error;
      }
      throw this.namingTheProject(error, created.id);
    });
    const mcp = await this.connectMcpClient(project, server, created.id, residency);
    const ownership =
      created.team_id === undefined
        ? await this.attachToLocalAdmin(project, created, server)
        : { teamId: created.team_id };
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
   * The body of the create, which a dry run shows and the real run sends.
   *
   * @param flags - The choices the run was given.
   * @param teamId - The team that owns the project, if the run names one.
   * @returns The body.
   */
  private request(
    flags: Pick<Admitted<typeof ProjectCreate>["flags"], "name" | "origin" | "linkTarget">,
    teamId: string | undefined,
  ) {
    return {
      name: this.nameOf(flags),
      origins: flags.origin.map((pattern) => {
        return { pattern, kind: "primary" as const };
      }),
      ...(flags.linkTarget === undefined ? {} : { link_target: flags.linkTarget }),
      seed_defaults: false,
      ...(teamId === undefined ? {} : { team_id: teamId }),
    };
  }

  /**
   * The person's token the project is created with, so that their personal
   * team owns it from the start: the shared rule every command that acts as
   * you follows, `ZITADEL_TOKEN` else the sign-in `zitadel login` kept
   * ({@link personTokenAt}). The run's server is `--server` or the cloud,
   * which both take `ZITADEL_TOKEN`; but with no `--server`, a shell whose
   * `ZITADEL_URL` names another server holds a token meant for that one, so
   * it is not sent to the cloud.
   *
   * @param flags - Whether `--anonymous` asked for no owner, and the team `--team` names.
   * @param baseUrl - The address the project is created at, where the sign-in is looked up first.
   * @returns The token, or undefined to create the project with no owner.
   * @throws {ZitadelError} `E_CREDENTIAL_MISSING` when `ZITADEL_TOKEN` is held
   *   back from the server and nobody signed in there, or would go to the
   *   cloud while the shell's `ZITADEL_URL` names another server.
   */
  private async ownerToken(
    flags: Pick<Admitted<typeof ProjectCreate>["flags"], "anonymous" | "team">,
    baseUrl: string,
  ): Promise<PersonToken | undefined> {
    if (flags.anonymous) {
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
      const { unowned, retry } = await this.withoutOwner(flags.team);
      throw refusalError(
        TOKEN_FOR_ANOTHER_SERVER_REFUSAL,
        { server, named, unowned },
        { there: await this.again("project:create", { with: { server: named } }), retry },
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
   * The cell the project is created in, settled before anything is made. A
   * server with cells creates no project without one, and nothing chooses it
   * for the person: a run that names none asks at a terminal, and is refused
   * anywhere else, a dry run included. When the cells cannot be read and none
   * is named, the server's own answer to the create says so.
   *
   * @param named - The cell `--residency` names, if any.
   * @param baseUrl - The address the CLI reaches the server at.
   * @returns The cell, undefined on a server without cells, and the server's cells.
   * @throws {@link ZitadelError} When the server has no cells and one is
   *   named, or has cells and none of them is.
   */
  private async placement(
    named: string | undefined,
    baseUrl: string,
  ): Promise<{ residency: string | undefined; residencies: readonly Residency[] }> {
    const server = this.meta.source ?? "";
    const residencies =
      named === undefined
        ? await this.cellsOf(baseUrl)
        : await this.projects(baseUrl).residencies();
    if (residencies.length === 0) {
      if (named !== undefined) {
        throw refusalError(RESIDENCY_UNSUPPORTED_REFUSAL, { server });
      }
      return { residency: undefined, residencies };
    }
    const ids = residencies.map((cell) => {
      return cell.id;
    });
    const cells = ids.join(", ");
    if (named === undefined && (this.nonInteractive || this.meta.dryRun)) {
      throw refusalError(RESIDENCY_REQUIRED_REFUSAL, { server, cells });
    }
    if (named !== undefined && !ids.includes(named)) {
      throw refusalError(RESIDENCY_UNKNOWN_REFUSAL, { server, residency: named, cells });
    }
    return { residency: named ?? (await this.askResidency(residencies)), residencies };
  }

  /**
   * Asks which cell keeps the project's data, none preferred: it cannot be
   * changed later.
   *
   * @param residencies - The server's cells.
   * @returns The cell's id.
   */
  private async askResidency(residencies: readonly Residency[]): Promise<string> {
    return this.ask.select({
      name: "residency",
      message: "Which region should keep the project's data? It cannot be changed later.",
      flag: "--residency",
      options: residencies.map((cell) => {
        return { value: cell.id, label: escapeControlCharacters(cellLabel(cell)) };
      }),
    });
  }

  /**
   * A create the server answered `421 cell.misdirected`, as the refusal that
   * names the cell the project belongs in: one the run's address does not
   * route to. Any other failure as it is.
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
    const named = typeof details?.cell_id === "string" ? details.cell_id : undefined;
    return refusalError(RESIDENCY_MISDIRECTED_REFUSAL, { cell: named ?? "another cell", server });
  }

  /**
   * The cells of the server when the run names none: none on a server
   * without cells, and none when the list cannot be read, since a server that
   * has cells refuses the create itself then.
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
   * `proj_<cell>_<ulid>` (ADR 104 §11), with the cell's jurisdiction, as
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
    const cell = cellOfProject(projectId);
    if (cell === undefined || residencies.length === 0) {
      return undefined;
    }
    const listed = residencies.find((residency) => {
      return residency.id === cell;
    });
    return { cell, label: listed === undefined ? cell : cellLabel(listed) };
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
   * Refuses `--team` to a run that creates the project without a person, as
   * the server would: only a person chooses the team that owns a project.
   * `--anonymous` beside it is refused by the parser.
   *
   * @param team - The team `--team` names, if any.
   * @param owner - The person's token the project is created with, if any.
   * @throws {@link ZitadelError} When `--team` is given and no person creates the project.
   */
  private refuseTeamWithoutPerson(team: string | undefined, owner: PersonToken | undefined): void {
    if (team !== undefined && owner === undefined) {
      throw refusalError(TEAM_SIGNED_OUT_REFUSAL, { server: this.meta.source ?? "" });
    }
  }

  /**
   * The id of the team `--team` names, which the create sends as `team_id`.
   * An id the server minted ({@link TEAM_ID}) is sent as it is, since the
   * server checks it and a lookup would need the team.read scope; a name is
   * looked up among the platform's teams as the person, as `platform team
   * member add` looks one up. A name such as `team_acme` could be an id of
   * another shape: it is looked up as both, and sent as it is when the
   * credential may not look it up.
   *
   * @param team - The team `--team` names, if any.
   * @param owner - The person's token the project is created with.
   * @param baseUrl - The address the CLI reaches the server at.
   * @returns The team's id, or undefined without `--team`.
   * @throws {@link ZitadelError} When no team has the name, or the credential may not look one up.
   */
  private async teamOf(
    team: string | undefined,
    owner: PersonToken | undefined,
    baseUrl: string,
  ): Promise<string | undefined> {
    if (team === undefined || owner === undefined) {
      return undefined;
    }
    if (TEAM_ID.test(team)) {
      return team;
    }
    const server = this.meta.source ?? "";
    const teams = new TeamService(
      onThePlatform(
        createZitadelClient({
          userAgent: Runtime.current().userAgent(),
          baseUrl,
          token: owner.token,
          signal: this.signal,
        }),
      ),
      "",
    );
    try {
      return (await teams.get(team)).id;
    } catch (error) {
      if (error instanceof BackendError && error.refused === "backend-team-unnamed") {
        throw refusalError(TEAM_UNNAMED_REFUSAL, { team, server });
      }
      if (error instanceof ForbiddenError) {
        if (team.startsWith("team_")) {
          return team;
        }
        throw refusalError(TEAM_UNREADABLE_REFUSAL, { team, server });
      }
      throw error;
    }
  }

  /**
   * A create the server refused for the team `--team` named, as the refusal
   * that says why; undefined for any other failure.
   *
   * @param error - What the create failed with.
   * @param server - The server it was sent to.
   * @param team - The team `--team` named, if any.
   * @returns The refusal, or undefined.
   */
  private refusedTeam(error: unknown, server: string, team: string | undefined): unknown {
    if (team === undefined || !(error instanceof BackendError)) {
      return undefined;
    }
    switch (error.serverCode) {
      case "team.team_not_found":
        return refusalError(TEAM_NOT_FOUND_REFUSAL, { team, server });
      case "team.admin_required":
        return refusalError(TEAM_ADMIN_REQUIRED_REFUSAL, { team, server });
      default:
        return undefined;
    }
  }

  /**
   * The projects of the server, created anonymously or as the person.
   *
   * @param baseUrl - The address the CLI reaches the server at.
   * @param token - The person's credential, when the run was given one.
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
   * A create the server refused as the person, as the refusal that says what
   * about the credential or its owner is missing, offering the same run with
   * `--anonymous`; any other failure as it is.
   *
   * @param error - What the create failed with.
   * @param server - The server it was sent to.
   * @param owner - The person's token the create was sent with.
   * @param team - The team `--team` named, if any.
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
      code !== "claim.no_personal_team" &&
      code !== "claim.personal_team_not_active"
    ) {
      return error;
    }
    const credential = owner.via === "ZITADEL_TOKEN" ? "ZITADEL_TOKEN" : "your sign-in";
    const { unowned, retry } = await this.withoutOwner(team);
    if (error instanceof UnauthorizedError) {
      return refusalError(OWNER_TOKEN_REJECTED_REFUSAL, { server, credential, unowned }, { retry });
    }
    switch (code) {
      case "auth.scope_insufficient":
        return owner.via === "ZITADEL_TOKEN"
          ? refusalError(OWNER_SCOPE_REFUSAL, { server, unowned }, { retry })
          : refusalError(
              SIGN_IN_SCOPE_REFUSAL,
              { server, unowned },
              { login: { id: "login", flags: { server } }, retry },
            );
      case "claim.no_personal_team":
        return refusalError(OWNER_WITHOUT_TEAM_REFUSAL, { server, credential, unowned }, { retry });
      default:
        return refusalError(
          OWNER_TEAM_INACTIVE_REFUSAL,
          { server, credential, unowned },
          { retry },
        );
    }
  }

  /**
   * What a refusal of the person's credential says about creating the project
   * without it. Nothing with `--team`: only a person has a team own a project,
   * so `--anonymous` does not go with it.
   *
   * @param team - The team `--team` names, if any.
   * @returns The end of the refusal's hint, and the same command with `--anonymous`.
   */
  private async withoutOwner(team: string | undefined) {
    return team === undefined
      ? {
          unowned: ", or pass --anonymous to create it without your credential",
          retry: await this.again("project:create", { with: { anonymous: true } }),
        }
      : { unowned: "", retry: [] };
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
   * @param team - The team `--team` named, if any.
   * @returns The refusal to throw.
   */
  private async signInRefused(
    error: SignInError,
    server: string,
    team: string | undefined,
  ): Promise<ZitadelError> {
    const { unowned, retry } = await this.withoutOwner(team);
    const login = { id: "login", flags: { server } } as const;
    switch (error.reason) {
      case "sign-in-insecure-transport":
        return this.worded(error);
      case "sign-in-ended":
        return refusalError(SIGN_IN_ENDED_REFUSAL, { server, unowned }, { login, retry });
      case "sign-in-unreachable":
        return refusalError(
          SIGN_IN_UNREACHABLE_REFUSAL,
          { server, cause: error.message, unowned },
          { again: await this.again("project:create", {}), retry },
        );
      default:
        return refusalError(
          SIGN_IN_UNUSABLE_REFUSAL,
          { server, cause: error.message, reason: error.reason, unowned },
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
   * Names the project's MCP endpoint in `.mcp.json`. The project and its files
   * are there already, and an agent can be connected by hand, so a failure,
   * a file that cannot be read as JSON, or one that names another endpoint,
   * is a warning.
   *
   * @param project - The folder's project.
   * @param server - The server it is on.
   * @param projectId - The project's id.
   * @param residency - The residency the project was created in, if any.
   * @returns Whether the file was written, and the warning, if any.
   */
  private async connectMcpClient(
    project: Project,
    server: string,
    projectId: string,
    residency: string | undefined,
  ): Promise<{ written: boolean; warning?: string }> {
    try {
      const written = await project.connectMcpClient(server, projectId, residency);
      const left = await project.unconnectedMcpClient(server, projectId, residency);
      if (left === undefined) {
        return { written };
      }
      return {
        written,
        warning: escapeControlCharacters(
          left.configured === undefined
            ? `.mcp.json is not a JSON object of MCP servers, so it was left as it is and no agent is connected to the project's MCP endpoint. Fix the file, then add a server "zitadel" with the url ${left.own}.`
            : `.mcp.json already points its "zitadel" server at ${left.configured}, so an agent started here talks to that endpoint rather than this project's. Change its url to ${left.own} if that is not meant.`,
        ),
      };
    } catch (error) {
      if (isCancellation(error) || this.signal.aborted) {
        throw error;
      }
      return {
        written: false,
        warning: `Could not write .mcp.json, so no agent is connected to the project's MCP endpoint: ${toZitadelError(error).message}`,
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
  private nameOf(flags: Pick<Admitted<typeof ProjectCreate>["flags"], "name">): string {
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
 * A cell as a person reads it: its id with its jurisdiction, as `us1 (US)`.
 *
 * @param cell - The cell, as the server lists it.
 * @returns The label.
 */
function cellLabel(cell: Residency): string {
  return cell.jurisdiction ? `${cell.id} (${cell.jurisdiction.toUpperCase()})` : cell.id;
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

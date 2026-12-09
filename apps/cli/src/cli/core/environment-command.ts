import { detectAgent } from "agent-cli-detector";

import { createZitadelClient } from "@/lib/backend";
import { DefaultProject } from "@/lib/default-project";
import { Environment, type ServerAddresses } from "@/lib/environment";
import { resolveCwd } from "@/lib/paths";
import { SignIn } from "@/lib/sign-in";
import { ZitadelRuntime } from "@/lib/server";
import { BaseCommand, type Facts, type MetaOptions } from "./base";
import {
  CREDENTIALS,
  type CredentialKind,
  personTokenEnv,
  projectOfSecret,
  refuseGivenTokenTo,
  refusePlatformProject,
} from "./credentials";
import { environmentFlags } from "./environment-flags";
import { byName } from "@/lib/names";
import { type Refusal, refusalError } from "./refusal";
import type { Connection, ConnectOptions, GlobalOptions } from "./types";

export type { Connection } from "./types";

import { Runtime } from "@/lib/runtime";

/**
 * How a project command is refused when it would act on a project as you, and
 * nobody signed in: the project came from `--project` or from
 * `zitadel project use`, and the folder holds no secret at all.
 */
const NOT_SIGNED_IN_FOR_PROJECT_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message: "You are not signed in to {server}, so {project} cannot be acted on as you",
  hint: "Run `zitadel login` in a terminal first, or set ZITADEL_TOKEN to a personal access token.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/**
 * How a project command is refused when the folder's secret is for another
 * project than the one it would act on, and nobody signed in to act as.
 */
const SECRET_FOR_ANOTHER_PROJECT_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message:
    "The project secret here is for {secretProject}, not {project}, and you are not signed in to {server}",
  hint: "Run `zitadel login` in a terminal to act on {project} as yourself, or set ZITADEL_TOKEN to a personal access token. The secret here acts on {secretProject} alone.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/**
 * How an agent is refused a project only `zitadel project use` named: the
 * choice is the person's, made for their own terminal, and an agent acting as
 * them names the project it acts on every time.
 */
const AGENT_NAMES_THE_PROJECT_REFUSAL = {
  code: "E_VALIDATION",
  message:
    "Name the project with --project: {project} is only the default chosen with `zitadel project use`",
  hint: "An agent acting as you names the project on every command, so a default chosen in another terminal never decides where it acts. Add `--project {project}` if that is the one.",
} as const satisfies Refusal;

/**
 * Whether a coding agent runs the command, as its variables say. A variable
 * set blank says nothing, so it is not read as a sign of one.
 *
 * @param env - The process environment.
 * @returns Whether an agent runs it.
 */
function ranByAgent(env: NodeJS.ProcessEnv): boolean {
  const set = Object.fromEntries(
    Object.entries(env).filter(([, value]) => {
      return value !== undefined && value !== "";
    }),
  );
  return detectAgent({ env: set }).detected;
}

/**
 * A command that talks to a project. The server, the project and the
 * credential all come from the environment it runs in — `--env`,
 * `--env-file`, the process environment and the `.env` files, then
 * `.zitadel/secret` — so every such command resolves them the same way and
 * fails the same way when one is missing.
 *
 * Which credential it authenticates with is `static credential`; the project
 * secret unless a subclass says otherwise.
 *
 * A command that takes `--project` (`static targetsProject`) may act on
 * another project than the folder's: the one `--project` names, else the one
 * the folder names, else the one `zitadel project use` chose. It sends the
 * folder's secret only to the project the secret is for, and acts as you
 * everywhere else: with `ZITADEL_TOKEN`, else with your sign-in.
 */
export abstract class EnvironmentCommand extends BaseCommand {
  static override baseFlags = { ...BaseCommand.baseFlags, ...environmentFlags };

  static credential: CredentialKind = "project";

  /**
   * Whether the command takes `--project`, and so may act on a project the
   * folder is not linked to, as you. Set by `OnAProject`, which adds the flag.
   */
  static targetsProject = false;

  private readonly connections = new Map<string, Promise<Connection>>();
  private credentialUsed: { credential: string; hasEnvFile: boolean } | undefined;

  /**
   * Which credential the run connected with, once it has tried one, and
   * whether an env file was named; never a token or a path.
   *
   * @returns The facts, with the layers below.
   */
  protected override describe(): Facts {
    return {
      ...super.describe(),
      credential: this.credentialUsed?.credential,
      has_env_file: this.credentialUsed?.hasEnvFile,
    };
  }

  /** What the invocation resolved to; set by {@link toMeta}. */
  protected environment!: Environment;

  /**
   * How a server address is read from a flag, an environment file or an answer.
   * A command that takes a server says; the mixin that makes one take it does.
   *
   * @returns What resolves, parses and normalises a server address.
   */
  protected abstract servers(): ServerAddresses;

  /**
   * Resolve the environment, then build the invocation context from its server.
   *
   * A missing server is not an error here: whether a command needs one is for
   * {@link connect} to say, so `zitadel env` can show an environment that
   * resolves to nothing. `options.source` stands in for `--server`, for the
   * commands that read the server from somewhere the chain does not know (the
   * local runtime metadata `status --server local` reads). A command that only
   * edits files in the project directory (`options.environment` is `false`)
   * resolves no environment: a stray ZITADEL_ENV must not stop it, and it names
   * no server or project.
   */
  protected override async toMeta(
    given: Record<string, unknown>,
    options: MetaOptions = {},
  ): Promise<GlobalOptions> {
    const flags = byName(given);
    const text = (value: unknown): string | undefined => {
      return typeof value === "string" ? value : undefined;
    };
    if (options.environment === false) {
      return super.toMeta(given, { source: options.source });
    }
    const { targetsProject } = this.constructor as typeof EnvironmentCommand;
    const projectFlag = targetsProject ? text(flags.project) : undefined;
    refusePlatformProject(projectFlag);
    const chosen = targetsProject ? await DefaultProject.of(process.env)?.read() : undefined;
    const resolve = (serverFlag: string | undefined): Promise<Environment> => {
      return Environment.resolve({
        servers: this.servers(),
        cwd: resolveCwd(text(flags.cwd)),
        env: process.env,
        serverFlag,
        envName: text(flags.env),
        envFile: text(flags.envFile),
        projectFlag,
        chosenProject:
          chosen === undefined
            ? undefined
            : { server: chosen.server, projectId: chosen.project_id },
      });
    };
    const serverFlag = options.source ?? text(flags.server);
    this.environment = await resolve(serverFlag);
    // A project named outright, in a folder that names no server, is on the
    // server of the project chosen with `zitadel project use`, else on the
    // cloud, as everything that acts as you is.
    if (projectFlag !== undefined && this.environment.values.ZITADEL_URL === undefined) {
      this.environment = await resolve(chosen?.server ?? ZitadelRuntime.DEFAULT);
    }
    const named = this.environment.values.ZITADEL_PROJECT_ID;
    if (named?.source === Environment.CHOSEN_PROJECT) {
      refusePlatformProject(named.value);
      // Refused here, before any command reads the project, so no command
      // acts on the choice for an agent, whether or not it connects.
      if (ranByAgent(process.env)) {
        throw refusalError(AGENT_NAMES_THE_PROJECT_REFUSAL, { project: named.value });
      }
    }

    return super.toMeta(given, {
      source: this.environment.values.ZITADEL_URL?.value ?? "",
    });
  }

  /**
   * The backend service for the project this run is about, on the connection
   * {@link connect} opens. It asks no consent; a destructive command asks first.
   *
   * @param Service - The service class, built from the client and the project's id.
   * @returns The service.
   */
  protected async service<Service>(
    Service: new (client: Connection["client"], projectId: string) => Service,
  ): Promise<Service> {
    const { client, projectId } = await this.connect();

    return new Service(client, projectId);
  }

  /**
   * The project this run is about and the server it is on, as a question names
   * them: `project prj_1 on example.com`.
   *
   * @returns The phrase.
   */
  protected async projectOnServer(): Promise<string> {
    const { projectId, server } = await this.connect();

    return `project ${projectId} on ${server.replace(/^https?:\/\//, "")}`;
  }

  /**
   * Open the platform connection, authenticated with this command's
   * credential. It fails, naming the variable, when the server, the project or
   * the credential is missing.
   *
   * Which project and server the command is about is recorded for its ending
   * to state once, at its foot; nothing is printed here.
   *
   * One connection is opened per set of options and shared by every caller,
   * a requirement that needs the project and the command's own `execute`
   * alike. `prompt: false` is for a best-effort probe that must never stop to ask
   * (or write `.env.<name>.local`): a missing value then fails as it would
   * non-interactively.
   *
   * The options are keyed for what they are, not in the order they were
   * written, so the same two asked for twice are one connection and not two
   * clients, two "Project/Server" lines and two credential prompts. A failed
   * connection is forgotten rather than kept: a credential given after the
   * first attempt was refused would otherwise never be tried.
   */
  protected connect(options: ConnectOptions = {}): Promise<Connection> {
    const key = JSON.stringify(
      Object.fromEntries(
        Object.entries(options).sort(([one], [other]) => {
          return one.localeCompare(other);
        }),
      ),
    );
    const already = this.connections.get(key);
    if (already !== undefined) {
      return already;
    }
    const open = this.openConnection(options).catch((error: unknown) => {
      this.connections.delete(key);
      throw error;
    });
    this.connections.set(key, open);

    return open;
  }

  /**
   * Resolves the server, the project and the credential, and builds the
   * connection from them. The credential is recorded in telemetry before
   * anything is required, so a run stopped for a missing value still says which
   * credential it was after.
   *
   * On a terminal a missing value is prompted for and persisted to
   * `.env.<name>.local`; non-interactively each still throws, naming the
   * sources consulted, so a scripted run stays deterministic. A dry run writes
   * nothing, and an answer is persisted to a file, so it never asks: a missing
   * value fails it exactly as a scripted run.
   *
   * @param options - How to connect, as {@link connect} takes them.
   * @returns The open connection.
   */
  private async openConnection(options: ConnectOptions): Promise<Connection> {
    const { credential } = this.constructor as typeof EnvironmentCommand;
    const { environment } = this;
    // Kept before anything is required, so a run stopped for a missing value
    // still says which credential it was after.
    this.credentialUsed = { credential, hasEnvFile: environment.envFile !== undefined };
    // On a terminal a missing value is prompted for and persisted to
    // `.env.<name>.local`; non-interactively each still throws, naming
    // the sources consulted, so a scripted run stays deterministic.
    // A dry run writes nothing, and an answer is persisted to a file, so it
    // never asks: a missing value fails it exactly as a scripted run.
    const ask = {
      cwd: this.cwd,
      interactive: !this.nonInteractive && !this.meta.dryRun && options.prompt !== false,
      ask: this.ui.questions(),
    };
    const server = await environment.requireInteractive("ZITADEL_URL", ask);
    const projectId = await environment.requireInteractive("ZITADEL_PROJECT_ID", ask);
    const token = await this.credentialFor(projectId, server, ask);
    this.ui.ranAgainst(projectId, server);

    return {
      client: createZitadelClient({
        userAgent: Runtime.current().userAgent(),
        baseUrl: server,
        token,
        signal: this.signal,
        ...(options.timeoutMs === undefined
          ? {}
          : {
              timeoutMs: options.timeoutMs,
            }),
      }),
      projectId,
      server,
      environment,
    };
  }

  /**
   * The token the run sends to `projectId`. The folder's secret goes only to
   * the project it is for: where the secret names its project, that one, and
   * where it names none, the project the folder itself names. Any other
   * project, a command that takes `--project` acts on as you, with
   * `ZITADEL_TOKEN` or your sign-in; so does one whose folder holds no secret,
   * once you signed in. `ZITADEL_TOKEN` goes only to a server named on the
   * command line, in the process environment or with `zitadel project use`,
   * never to one only a file in the folder names; your sign-in is kept per
   * server and goes to its own. With neither, a secret for another project is
   * refused, a project the folder names is asked for its secret as before,
   * and one only `--project` or `zitadel project use` named is refused: its
   * secret must never be asked for, nor kept, in a folder that is not its own.
   *
   * @param projectId - The project the run acts on.
   * @param server - The server it is on.
   * @param ask - How a missing secret is asked for.
   * @returns The token.
   * @throws {ZitadelError} When there is no credential for the project.
   */
  private async credentialFor(
    projectId: string,
    server: string,
    ask: Parameters<Environment["requireInteractive"]>[1],
  ): Promise<string> {
    const { credential, targetsProject } = this.constructor as typeof EnvironmentCommand;
    const { environment } = this;
    const key = CREDENTIALS[credential];
    if (!targetsProject || credential !== "project") {
      return environment.requireInteractive(key, ask);
    }
    const source = environment.values.ZITADEL_PROJECT_ID?.source;
    const namedElsewhere =
      source === Environment.PROJECT_FLAG || source === Environment.CHOSEN_PROJECT;
    const secret = environment.values[key]?.value;
    const secretProject = secret === undefined ? undefined : projectOfSecret(secret);
    const secretFits = secretProject === undefined ? !namedElsewhere : secretProject === projectId;
    if (secret !== undefined && secretFits) {
      return secret;
    }
    const serverSource = environment.values.ZITADEL_URL?.source;
    const lookIn = personTokenEnv(this.env, serverSource);
    const person = await SignIn.personToken(server, { env: lookIn.env, signal: this.signal });
    if (person !== undefined) {
      this.credentialUsed = { credential: "person", hasEnvFile: environment.envFile !== undefined };
      return person.token;
    }
    if (lookIn.withheld && serverSource !== undefined) {
      refuseGivenTokenTo(server, serverSource);
    }
    // A secret for another project is never sent, whatever named the project.
    if (secretProject !== undefined) {
      throw refusalError(SECRET_FOR_ANOTHER_PROJECT_REFUSAL, {
        secretProject,
        project: projectId,
        server,
      });
    }
    if (!namedElsewhere) {
      return environment.requireInteractive(key, ask);
    }
    throw refusalError(NOT_SIGNED_IN_FOR_PROJECT_REFUSAL, { server, project: projectId });
  }
}

/**
 * A command that runs in a pull-request build and talks to the project with one
 * credential, never falling back to the other: a missing one fails and names
 * the variable. The `preview` command adds the `--origin`/`--ttl` flag bag
 * itself; `preview list` and `preview rm` extend this for the credential alone.
 *
 * The reach the credential carries — the release/deployment/preview operations
 * these commands make — is granted and enforced by the server, not by the CLI:
 * the CLI only chooses which token to present.
 *
 * Which one that is, is {@link PREVIEW_CREDENTIAL}: the project secret for now,
 * because the server does not accept the narrower preview token yet.
 * Every message naming the variable derives it from there, so moving back to
 * `preview` is this one constant.
 */
export const PREVIEW_CREDENTIAL: CredentialKind = "project";

export abstract class PreviewCommand extends EnvironmentCommand {
  static override credential: CredentialKind = PREVIEW_CREDENTIAL;

  /**
   * Never prompts: a pull-request build has no one to ask, and a missing
   * value, the preview token above all, fails naming the variable rather
   * than being typed in and saved to `.env.<name>.local`.
   */
  protected override connect(options: ConnectOptions = {}): Promise<Connection> {
    return super.connect({ ...options, prompt: false });
  }
}

import { createZitadelClient } from "@/lib/backend";
import { LocalRuntime, ZitadelRuntime } from "@/lib/server";
import { Environment, type ServerAddresses } from "@/lib/environment";
import { resolveCwd } from "@/lib/paths";
import { SignIn } from "@/lib/sign-in";
import { BaseCommand, type Facts, type MetaOptions } from "./base";
import { CREDENTIALS, type CredentialKind, HOME_PROJECT_ID } from "./credentials";
import { EFFECT } from "./effect";
import { environmentFlags } from "./environment-flags";
import { byName } from "@/lib/names";
import { type Refusal, refusalError } from "./refusal";
import type { Connection, ConnectOptions, GlobalOptions } from "./types";

export type { Connection } from "./types";

import { Runtime } from "@/lib/runtime";
import { Folder } from "@/lib/folder";

/**
 * How a command is refused a project `--project` named when nobody signed in
 * to act on it as: the folder's secret, if it holds one, is for its own
 * project alone, and another project's secret is never asked for here, so it
 * never ends up in this folder's `.env.<name>.local`.
 */
const NOT_SIGNED_IN_FOR_PROJECT_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message: "You are not signed in to {server}, so {project} cannot be acted on as you",
  hint: "Sign in at {server} in a terminal first. A project secret in this folder is sent only to the project the folder names.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/**
 * How a change is refused when you are signed in but nothing names the
 * project: the home project is acted on unasked only by a read, so a command
 * run in the wrong folder never changes the platform project.
 */
const UNNAMED_PROJECT_REFUSAL = {
  code: "E_VALIDATION",
  message:
    "Nothing names the project to change on {server}, and a change acts as you only on a project you name",
  hint: "Pass --project with the project's id, such as --project proj_platform for your home project, or run in the folder of a project that holds its secret.",
} as const satisfies Refusal;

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
 * A command that takes `--project` (`static targetsProject`) also acts as the
 * person signed in with `zitadel login`: on the project `--project` names,
 * which the folder's secret never reaches unless it is the folder's own. A
 * read also acts as you on the folder's project when the folder holds no
 * secret and, where nothing names a project, on your home project, the
 * platform project your account lives in. A change acts as you only on a
 * project `--project` names. Without a sign-in it asks for the secret as
 * before.
 */
export abstract class EnvironmentCommand extends BaseCommand {
  static override baseFlags = { ...BaseCommand.baseFlags, ...environmentFlags };

  static credential: CredentialKind = "project";

  /**
   * Whether the command takes `--project`, and so may act on a project as the
   * signed-in person. Set by `OnAProject`, which adds the flag.
   */
  static targetsProject = false;

  /** The project `--project` named, for a command that takes it. */
  protected projectFlag: string | undefined;

  /**
   * Whether this run changes the project, which decides whether it may act
   * as you on a project only the folder, or nothing, names. A command that
   * changes anything is `Previewable`; one whose effect depends on what it
   * calls, as `api` does, says so itself.
   *
   * @returns Whether the run changes the project.
   */
  protected changesProject(): boolean {
    return (this as { readonly [EFFECT]?: string })[EFFECT] === "changes";
  }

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
    this.projectFlag = targetsProject ? text(flags.project) : undefined;
    this.environment = await Environment.resolve({
      servers: this.servers(),
      folder: Folder.of(resolveCwd(text(flags.cwd))),
      env: process.env,
      serverFlag: options.source ?? text(flags.server),
      envName: text(flags.env),
      envFile: text(flags.envFile),
    });

    // A project named outright, in a folder that names no server, is on the
    // cloud, as everything that acts as you is.
    return super.toMeta(given, {
      source:
        this.environment.values.ZITADEL_URL?.value ??
        (this.projectFlag === undefined ? "" : ZitadelRuntime.DEFAULT),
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
    const asYou = await this.connectAsYou(options);
    if (asYou !== undefined) {
      return asYou;
    }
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
    const named = await environment.requireInteractive("ZITADEL_URL", ask);
    const server = await LocalRuntime.addressFor(this.cwd, named);
    const projectId = await environment.requireInteractive("ZITADEL_PROJECT_ID", ask);
    const token = await environment.requireInteractive(CREDENTIALS[credential], ask);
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
   * The connection of a run that acts as the person signed in with
   * `zitadel login`, or undefined for one that uses the project secret.
   *
   * It acts as you only for a command that takes `--project` and
   * authenticates with the project secret, and only where the folder's
   * secret does not fit: `--project` names another project than the
   * folder's, or the folder holds no secret. The project is `--project`; for
   * a read, else the folder's, else your home project, the platform project
   * your account lives in. A change acts as you only on a project
   * `--project` names: without it, a folder that names its project asks for
   * the secret as before, and one that names none is refused. The server is
   * the one the environment names, else the cloud; the sign-in is kept per
   * server, so it only ever reaches its own.
   *
   * With nobody signed in there, a project only `--project` named is refused,
   * so no secret for it is asked for in a folder that is not its own; any
   * other run goes on to ask for the secret as before.
   *
   * @param options - How to connect, as {@link connect} takes them.
   * @returns The connection, or undefined when the run uses the project secret.
   * @throws {ZitadelError} When `--project` names a project and nobody signed in, or a change names none.
   */
  private async connectAsYou(options: ConnectOptions): Promise<Connection | undefined> {
    const { credential, targetsProject } = this.constructor as typeof EnvironmentCommand;
    if (!targetsProject || credential !== "project") {
      return undefined;
    }
    const { environment, projectFlag } = this;
    const folderProject = environment.values.ZITADEL_PROJECT_ID?.value;
    const secret = environment.values[CREDENTIALS[credential]]?.value;
    if (secret !== undefined && (projectFlag === undefined || projectFlag === folderProject)) {
      return undefined;
    }
    const named = environment.values.ZITADEL_URL?.value ?? ZitadelRuntime.DEFAULT;
    const token = await this.personToken(named);
    if (token === undefined) {
      if (projectFlag === undefined) {
        return undefined;
      }
      throw refusalError(NOT_SIGNED_IN_FOR_PROJECT_REFUSAL, {
        server: named,
        project: projectFlag,
      });
    }
    if (projectFlag === undefined && this.changesProject()) {
      if (folderProject !== undefined) {
        return undefined;
      }
      throw refusalError(UNNAMED_PROJECT_REFUSAL, { server: named });
    }
    this.credentialUsed = { credential: "person", hasEnvFile: environment.envFile !== undefined };
    // The run is about the server it acts on as you, the cloud included,
    // which the environment may not have named.
    this.meta.source ||= named;
    const server = await LocalRuntime.addressFor(this.cwd, named);
    const projectId = projectFlag ?? folderProject ?? HOME_PROJECT_ID;
    this.ui.ranAgainst(projectId, server);

    return {
      client: createZitadelClient({
        userAgent: Runtime.current().userAgent(),
        baseUrl: server,
        token,
        signal: this.signal,
        ...(options.timeoutMs === undefined ? {} : { timeoutMs: options.timeoutMs }),
      }),
      projectId,
      server,
      environment,
      asYou: true,
    };
  }

  /**
   * Your access token at `server`, from the sign-in `zitadel login` kept. A
   * dry run sends nothing, so it takes the token as it was stored rather than
   * refresh it; a machine with no config directory has nobody signed in.
   *
   * @param server - The server, as the environment names it.
   * @returns The token, or undefined when nobody signed in there.
   */
  protected async personToken(server: string): Promise<string | undefined> {
    const signIn = SignIn.findAt(server, { env: this.env, signal: this.signal });
    if (signIn === undefined) {
      return undefined;
    }
    return this.meta.dryRun ? (await signIn.stored())?.access_token : signIn.accessToken();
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

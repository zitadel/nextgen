import { createZitadelClient, type ZitadelClient } from "@/lib/backend";
import { Environment } from "@/lib/environment";
import { Runtime } from "@/lib/runtime";
import { ZitadelRuntime } from "@/lib/server";
import { PERSON_TOKEN_VARIABLE, SignIn } from "@/lib/sign-in";
import type { BaseCommand, EnvironmentCommand } from "@/cli/core";
import { personTokenEnv, refuseGivenTokenTo } from "@/cli/core/credentials";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import type { Connection, ConnectOptions } from "@/cli/core/types";
import type { CommandClass } from "@/lib/oclif/command-class";
import { ServerCommand } from "./server-command";

/** How a command that acts as you is refused when nobody signed in at the server. */
const NOT_SIGNED_IN_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message: "You are not signed in to {server}",
  hint: "Run `zitadel login` in a terminal first, or set ZITADEL_TOKEN to a personal access token. The sign-in is kept in the CLI's config directory.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/**
 * A command that acts as the person signed in at a server with
 * `zitadel login`, not as a project: it names no project, and the credential
 * is the person's own: a personal access token in `ZITADEL_TOKEN`, else the
 * sign-in, refreshed as it expires. The server comes from `--server`, else
 * the environment's `ZITADEL_URL`, else the cloud.
 *
 * @param Base - The command class to extend.
 * @returns The class to extend.
 */
export function SignedIn<
  TBase extends CommandClass<BaseCommand> &
    Pick<typeof BaseCommand, "baseFlags" | "enableJsonFlag">,
>(Base: TBase) {
  abstract class SignedInCommand extends ServerCommand(Base) {
    /**
     * Where the run's server came from, as {@link sourceOf} found it; undefined
     * for the cloud, which nothing named. `ZITADEL_TOKEN` is not sent to a
     * server only a file in the folder names.
     */
    private serverNamedBy: string | undefined;

    /**
     * The server the run acts on: `--server`, else the one the environment
     * names, else the cloud.
     *
     * @param flags - The run's flags.
     * @param cwd - The directory the run addresses.
     * @returns The server's URL.
     */
    protected override async sourceOf(
      flags: Record<string, unknown>,
      cwd: string,
    ): Promise<string> {
      const environment = await Environment.resolve({
        servers: ZitadelRuntime,
        cwd,
        env: process.env,
        serverFlag: typeof flags.server === "string" ? flags.server : undefined,
      });
      this.serverNamedBy = environment.values.ZITADEL_URL?.source;
      return environment.values.ZITADEL_URL?.value ?? ZitadelRuntime.DEFAULT;
    }

    /**
     * The person's sign-in at the run's server.
     *
     * @returns The sign-in.
     */
    protected signIn(): SignIn {
      return SignIn.at(this.meta.source, { env: this.env, signal: this.signal });
    }

    /**
     * The personal access token the run was given in `ZITADEL_TOKEN`, if it
     * was given one. It goes ahead of the sign-in, so a CI job or an agent acts
     * as the person who made the token whoever signed in on the machine.
     *
     * @returns The token, or `undefined` when the variable is unset or blank.
     */
    protected givenToken(): string | undefined {
      const token = this.env[PERSON_TOKEN_VARIABLE]?.trim();
      return token === undefined || token === "" ? undefined : token;
    }

    /**
     * A client that acts as the person: with `ZITADEL_TOKEN`, else with the
     * sign-in's access token.
     *
     * @param timeoutMs - How long one request may take, when not as long as the run.
     * @returns The client.
     * @throws {ZitadelError} When neither is there, or the sign-in ended.
     */
    protected async yourClient(timeoutMs?: number): Promise<ZitadelClient> {
      const server = this.meta.source;
      const lookIn = personTokenEnv(this.env, this.serverNamedBy);
      const person = await SignIn.personToken(server, { env: lookIn.env, signal: this.signal });
      if (person === undefined && lookIn.withheld && this.serverNamedBy !== undefined) {
        refuseGivenTokenTo(server, this.serverNamedBy);
      }
      if (person === undefined) {
        throw refusalError(NOT_SIGNED_IN_REFUSAL, { server });
      }
      return createZitadelClient({
        userAgent: Runtime.current().userAgent(),
        baseUrl: server,
        token: person.token,
        signal: this.signal,
        ...(timeoutMs === undefined ? {} : { timeoutMs }),
      });
    }

    /**
     * A backend service that acts as the signed-in person.
     *
     * @param Service - The service class, built from the client.
     * @returns The service.
     * @throws {ZitadelError} When nobody signed in at the server, or the sign-in ended.
     */
    protected async asYou<Service>(
      Service: new (client: ZitadelClient) => Service,
    ): Promise<Service> {
      return new Service(await this.yourClient());
    }
  }
  return SignedInCommand;
}

/**
 * A command built to talk to a project that talks to the platform as you
 * instead: the platform's own accounts (`zitadel platform user list`) belong
 * to no project, so its connection names none, carries your token rather than
 * a project secret, and is opened without `--env` or `--env-file`, which the
 * command does not take. `--server` stays, as it does for every command that
 * acts as you.
 *
 * @param Base - The project command class to extend.
 * @returns The class to extend.
 */
export function PlatformAsYou<
  TBase extends CommandClass<EnvironmentCommand> &
    Pick<typeof EnvironmentCommand, "baseFlags" | "enableJsonFlag">,
>(Base: TBase) {
  const SignedInBase = SignedIn(Base);
  const { env: _env, "env-file": _envFile, ...flags } = SignedInBase.baseFlags;
  abstract class OnThePlatform extends SignedInBase {
    static override baseFlags = flags;

    private readonly opened = new Map<number | undefined, Promise<Connection>>();

    /**
     * The connection as you, opened once per deadline and shared; a failed one
     * is forgotten, so a token given after a refusal is tried.
     *
     * @param options - How to connect; only `timeoutMs` applies, because
     *   nothing is asked.
     * @returns The connection, whose project is empty.
     */
    protected override connect(options: ConnectOptions = {}): Promise<Connection> {
      const { timeoutMs } = options;
      const already = this.opened.get(timeoutMs);
      if (already !== undefined) {
        return already;
      }
      const open = this.openAsYou(timeoutMs).catch((error: unknown) => {
        this.opened.delete(timeoutMs);
        throw error;
      });
      this.opened.set(timeoutMs, open);
      return open;
    }

    /**
     * Where a question says the command acts: the platform, on its server.
     *
     * @returns The phrase.
     */
    protected override async projectOnServer(): Promise<string> {
      const { server } = await this.connect();
      return `the platform on ${server.replace(/^https?:\/\//, "")}`;
    }

    /**
     * Builds the connection with your token, recording the server for the
     * run's foot; there is no project to record.
     *
     * @param timeoutMs - How long one request may take, when not as long as the run.
     * @returns The connection.
     */
    private async openAsYou(timeoutMs: number | undefined): Promise<Connection> {
      const server = this.meta.source;
      const client = await this.yourClient(timeoutMs);
      this.ui.ranAgainst(undefined, server);
      return { client, projectId: "", server, environment: this.environment };
    }
  }
  return OnThePlatform;
}

import { createZitadelClient, type ZitadelClient } from "@/lib/backend";
import { Environment } from "@/lib/environment";
import { Runtime } from "@/lib/runtime";
import { ZitadelRuntime } from "@/lib/server";
import { SignIn } from "@/lib/sign-in";
import type { BaseCommand } from "@/cli/core";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import type { CommandClass } from "@/lib/oclif/command-class";
import { ServerCommand } from "./server-command";
import { Folder } from "@/lib/folder";

/** How a command that acts as you is refused when nobody signed in at the server. */
const NOT_SIGNED_IN_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message: "You are not signed in to {server}",
  hint: "Run `zitadel login` in a terminal first. The sign-in is kept in the CLI's config directory.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/**
 * A command that acts as the person signed in at a server with
 * `zitadel login`, not as a project: it names no project, and the credential
 * is the person's own sign-in, refreshed as it expires. The server comes from
 * `--server`, else the environment's `ZITADEL_URL`, else the cloud.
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
        folder: Folder.of(cwd),
        env: process.env,
        serverFlag: typeof flags.server === "string" ? flags.server : undefined,
      });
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
     * A backend service that acts as the signed-in person.
     *
     * @param Service - The service class, built from the client.
     * @returns The service.
     * @throws {ZitadelError} When nobody signed in at the server, or the sign-in ended.
     */
    protected async asYou<Service>(
      Service: new (client: ZitadelClient) => Service,
    ): Promise<Service> {
      const server = this.meta.source;
      const token = await this.signIn().accessToken();
      if (token === undefined) {
        throw refusalError(NOT_SIGNED_IN_REFUSAL, { server });
      }
      return new Service(
        createZitadelClient({
          userAgent: Runtime.current().userAgent(),
          baseUrl: server,
          token,
          signal: this.signal,
        }),
      );
    }
  }
  return SignedInCommand;
}

import { readFileSync } from "node:fs";

import { z } from "zod";

import { signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

/** The sign-in file's shape, reduced to the one field telemetry reads from each sign-in. */
const SignInFileSchema = z.object({
  servers: z.record(z.string(), z.object({ user_id: z.string() })),
});

/**
 * The user signed in to a server, as the sign-in file keeps it. Telemetry reads it to tag a run, and
 * never sends the id itself.
 */
export class SignedInUser {
  private readonly server: string;
  private readonly env: NodeJS.ProcessEnv;

  private constructor(server: string, env: NodeJS.ProcessEnv) {
    this.server = server;
    this.env = env;
  }

  /**
   * The user signed in to `server` in this environment.
   *
   * @param server - The server the run talked to, as a URL, or empty when it talked to none.
   * @param env - The process environment, which names the config directory.
   * @returns The user, bound to the server and the environment.
   */
  static at(server: string, env: NodeJS.ProcessEnv): SignedInUser {
    return new SignedInUser(server, env);
  }

  /**
   * The id of the user signed in to the server, read from the sign-in file.
   *
   * @returns The user id, or `undefined` when no sign-in is kept for the server.
   */
  id(): string | undefined {
    const dir = telemetryConfigDir(this.env);
    if (dir === undefined || !URL.canParse(this.server)) {
      return undefined;
    }
    const parsed = SignInFileSchema.safeParse(SignedInUser.readFile(signInsPath(dir)));
    if (!parsed.success) {
      return undefined;
    }
    const userId = parsed.data.servers[new URL(this.server).origin]?.user_id;
    return userId === undefined || userId === "" ? undefined : userId;
  }

  /**
   * Reads the sign-in file as JSON.
   *
   * @param path - The sign-in file.
   * @returns The parsed value, or `undefined` when the file is missing or not JSON.
   */
  private static readFile(path: string): unknown {
    try {
      return JSON.parse(readFileSync(path, "utf8"));
    } catch {
      return undefined;
    }
  }
}

import { closeSync, constants, openSync, readFileSync } from "node:fs";

import { z } from "zod";

import { signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

/** The sign-in file's top level: its servers, each checked on its own. */
const SignInFileSchema = z.object({
  servers: z.record(z.string(), z.unknown()),
});

/** The one field telemetry reads from a sign-in. */
const SignInEntrySchema = z.object({ user_id: z.string() });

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
    const file = SignInFileSchema.safeParse(SignedInUser.readFile(signInsPath(dir)));
    if (!file.success) {
      return undefined;
    }
    const entry = SignInEntrySchema.safeParse(file.data.servers[new URL(this.server).origin]);
    if (!entry.success || entry.data.user_id.trim() === "") {
      return undefined;
    }
    return entry.data.user_id;
  }

  /**
   * Reads the sign-in file as JSON. The file holds credentials, so it is never read through a
   * link: it is opened with `O_NOFOLLOW`, and a link at the path counts as unreadable. It is
   * opened without waiting, so a named pipe there reads as nothing. `Folder` reads only
   * asynchronously, and this runs inside the synchronous `emit`.
   *
   * @param path - The sign-in file.
   * @returns The parsed value, or `undefined` when the file is missing, a link, unreadable or
   *   not JSON.
   */
  private static readFile(path: string): unknown {
    try {
      const fd = openSync(
        path,
        constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0) | (constants.O_NONBLOCK ?? 0),
      );
      try {
        return JSON.parse(readFileSync(fd, "utf8"));
      } finally {
        closeSync(fd);
      }
    } catch {
      return undefined;
    }
  }
}

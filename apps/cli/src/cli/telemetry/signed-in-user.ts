import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";

import { z } from "zod";

import { signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

/** The sign-in file's shape, reduced to the one field telemetry reads from each sign-in. */
const SignInFileSchema = z.object({
  servers: z.record(z.string(), z.object({ user_id: z.string() })),
});

/**
 * The SHA-256 of the user id of the sign-in kept for `server`, as the `user_hash` dimension sends it.
 * The id itself is never returned, and a run with no sign-in, or no config directory, has none.
 *
 * @param env - The process environment, which names the config directory.
 * @param server - The server the run talked to, as a URL, or empty when it talked to none.
 * @returns The hash, or `undefined` when no sign-in is kept for the server.
 */
export function signedInUserHash(env: NodeJS.ProcessEnv, server: string): string | undefined {
  const dir = telemetryConfigDir(env);
  if (dir === undefined || !URL.canParse(server)) {
    return undefined;
  }
  const parsed = SignInFileSchema.safeParse(readSignInFile(signInsPath(dir)));
  if (!parsed.success) {
    return undefined;
  }
  const stored = parsed.data.servers[new URL(server).origin];
  if (stored === undefined) {
    return undefined;
  }
  return createHash("sha256").update(stored.user_id).digest("hex");
}

/**
 * Reads the sign-in file as JSON, or `undefined` when it is missing or not JSON.
 *
 * @param path - The sign-in file.
 * @returns The parsed value, or `undefined`.
 */
function readSignInFile(path: string): unknown {
  try {
    return JSON.parse(readFileSync(path, "utf8"));
  } catch {
    return undefined;
  }
}

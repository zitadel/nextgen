import { mkdir, writeFile } from "node:fs/promises";
import { dirname } from "node:path";

import { signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

/**
 * Writes a sign-in for `userId` at `server` into the config home the CLI reads, as `zitadel login` keeps it.
 *
 * @param configHome - The test's XDG config home, a fresh directory.
 * @param server - The server the sign-in is for, as an origin.
 * @param userId - The user id the sign-in holds, exactly as stored; blank to test a blank id.
 */
export async function writeSignIn(
  configHome: string,
  server: string,
  userId: string,
): Promise<void> {
  const dir = telemetryConfigDir({ XDG_CONFIG_HOME: configHome });
  if (dir === undefined) {
    throw new Error("the test's config home does not resolve");
  }
  const path = signInsPath(dir);
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, JSON.stringify({ version: 1, servers: { [server]: { user_id: userId } } }));
}

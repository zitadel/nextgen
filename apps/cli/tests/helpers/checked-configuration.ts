import { aLoginFlow, aUserSchema } from "@tests/helpers/config";
import { write } from "@tests/helpers/git-repo";

/** The schema a checked configuration signs people up under, from its folder. */
export const CHECKED_SCHEMA = ".zitadel/schemas/default-human-user.json";

/** The login flow of a checked configuration, from its folder. */
const CHECKED_FLOW = ".zitadel/flows/default-login.json";

/**
 * Writes a configuration the checks can read into a folder that is no
 * project: the scaffolded login flow, signing people up with a password under
 * a schema that requires an email.
 *
 * A test of what the checks derive from the files needs this much; one that
 * answers for the engine gets by with any file under `.zitadel/`.
 *
 * @param dir - The folder.
 * @returns The folder.
 */
export async function aPasswordLoginIn(dir: string): Promise<string> {
  await write(dir, {
    [CHECKED_SCHEMA]: JSON.stringify(aUserSchema({ required: ["email"] })),
    [CHECKED_FLOW]: JSON.stringify(aLoginFlow()),
  });
  return dir;
}

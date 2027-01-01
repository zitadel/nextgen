import { aUserSchema } from "@tests/helpers/config";
import { write } from "@tests/helpers/git-repo";

/** The schema a checked configuration signs people up under, from its folder. */
export const CHECKED_SCHEMA = ".zitadel/schemas/default-human-user.json";

/**
 * Writes a configuration the checks can read into a folder that is no
 * project: a schema that signs people up with a password and requires an
 * email.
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
  });
  return dir;
}

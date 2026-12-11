import { compare, type Difference, inSync } from "../lib/compare.ts";
import { CliError } from "../lib/errors.ts";
import { type FileProblem, readFiles } from "../lib/files.ts";
import { type Live, type LoginConfigApi, readLive } from "../lib/live.ts";
import type { Resource } from "../lib/resources.ts";

export type DiffResult = Readonly<{
  /** The version live when the project was read. */
  version: string;
  in_sync: boolean;
  differences: readonly Difference[];
}>;

export function problemLines(problems: readonly FileProblem[]): string[] {
  return problems.map(({ file, message }) => `${file} ${message}`);
}

/** The files, or a refusal that lists what is wrong with them. */
async function usableFiles(configDir: string): Promise<readonly Resource[]> {
  const { resources, problems } = await readFiles(configDir);
  if (problems.length > 0) {
    throw new CliError("invalid_files", "The config files cannot be used as they are.", {
      details: problemLines(problems),
    });
  }
  if (resources.length === 0) {
    throw new CliError("no_files", `There are no config files under ${configDir}.`, {
      hint: "Run `zitadel pull` to write the project's live login config into files.",
    });
  }
  return resources;
}

export async function compareWithLive(
  api: LoginConfigApi,
  configDir: string,
): Promise<{ files: readonly Resource[]; live: Live; differences: Difference[] }> {
  const files = await usableFiles(configDir);
  const live = await readLive(api);
  return { files, live, differences: compare(files, live.resources, live.unreadable) };
}

/** What applying the files would change on the project. Writes nothing. */
export async function diff(api: LoginConfigApi, configDir: string): Promise<DiffResult> {
  const { live, differences } = await compareWithLive(api, configDir);
  return { version: live.version, in_sync: inSync(differences), differences };
}

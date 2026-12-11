import { writeFiles } from "../lib/files.ts";
import { type LoginConfigApi, readLive } from "../lib/live.ts";
import { type Kind, variablesIn } from "../lib/resources.ts";

export type PullResult = Readonly<{
  version: string;
  written: readonly string[];
  unchanged: readonly string[];
  deleted: readonly string[];
  /** The variables the config references, by name: each needs a value on every project. */
  variables: readonly string[];
  /** Kinds the project holds that the API cannot hand back; their files are left alone. */
  unreadable: readonly Kind[];
}>;

/** Makes the files equal to the project's live login config. */
export async function pull(api: LoginConfigApi, configDir: string): Promise<PullResult> {
  const live = await readLive(api);
  const files = await writeFiles(configDir, live.resources, live.unreadable);
  return {
    version: live.version,
    ...files,
    variables: variablesIn(live.resources),
    unreadable: live.unreadable,
  };
}

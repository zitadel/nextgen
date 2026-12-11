import { type Difference, nothingToSend } from "../lib/compare.ts";
import type { ApplyBody, LoginConfigApi } from "../lib/live.ts";
import { isListedKind, keyOf, type Resource, setKeyOf } from "../lib/resources.ts";
import { compareWithLive } from "./diff.ts";

export type ApplyOptions = Readonly<{
  /** Recorded with the version the change makes. */
  message: string;
  /** Compare and report, write nothing. */
  dryRun: boolean;
  /** Asked once the difference is known and before anything is written. */
  confirm: (differences: readonly Difference[]) => Promise<boolean>;
}>;

export type ApplyResult = Readonly<{
  /**
   * `applied`: a new version is live. `unchanged`: the change was sent and
   * the project already held it, so no version was made. `nothing`: the
   * files and the project agree. `dry_run` and `declined` sent nothing.
   */
  outcome: "applied" | "unchanged" | "nothing" | "dry_run" | "declined";
  /** Whether a new version is live. */
  applied: boolean;
  /** The version live after the command. */
  version: string;
  differences: readonly Difference[];
}>;

/**
 * The change that makes the project's login config equal to the files:
 * every resource that is new, differs or cannot be compared goes under `set`,
 * whole, and every live resource no file holds under `remove`.
 */
function changeFor(
  files: readonly Resource[],
  differences: readonly Difference[],
): Pick<ApplyBody, "set" | "remove"> {
  const byKey = new Map(files.map((resource) => [keyOf(resource), resource]));
  const set: Record<string, unknown> = {};
  const remove: NonNullable<ApplyBody["remove"]> = [];

  for (const difference of differences) {
    if (difference.change === "same") continue;
    if (difference.change === "remove") {
      remove.push({ kind: difference.kind, handle: difference.handle });
      continue;
    }
    const resource = byKey.get(keyOf(difference));
    if (!resource) continue;
    const key = setKeyOf(resource.kind);
    if (isListedKind(resource.kind)) {
      const list = (set[key] as unknown[] | undefined) ?? [];
      list.push(resource.document);
      set[key] = list;
    } else {
      set[key] = resource.document;
    }
  }

  return {
    ...(Object.keys(set).length > 0 ? { set } : {}),
    ...(remove.length > 0 ? { remove } : {}),
  };
}

/** Makes the project's login config equal to the files, in one change. */
export async function apply(
  api: LoginConfigApi,
  configDir: string,
  options: ApplyOptions,
): Promise<ApplyResult> {
  const { files, live, differences } = await compareWithLive(api, configDir);
  const unchanged = { applied: false, version: live.version, differences };
  if (nothingToSend(differences)) return { outcome: "nothing", ...unchanged };
  if (options.dryRun) return { outcome: "dry_run", ...unchanged };
  if (!(await options.confirm(differences))) return { outcome: "declined", ...unchanged };
  const applied = await api.applyLoginConfig({
    // Only while the version that was compared is still live: a change made
    // in between is refused, never overwritten unseen.
    expected_version: live.version,
    message: options.message,
    ...changeFor(files, differences),
  });
  // The server makes no new version of a change that changes nothing: a
  // resource that cannot be compared, or a file that leaves out a default.
  const made = applied.version !== live.version;
  return {
    outcome: made ? "applied" : "unchanged",
    applied: made,
    version: applied.version,
    differences,
  };
}

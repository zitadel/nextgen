import type { ZitadelConfig } from "@/lib/zitadel/config";
import { OAuthSettings } from "@/lib/zitadel/resources/oauth/oauth";
import type { ConfigStore } from "@/lib/zitadel/storage/types";

/**
 * Turns the local OAuth authorization-server switch on when it is off or
 * missing. Shared by `settings oauth enable` and `application create`.
 *
 * @param store - The project store.
 * @param config - Config that already loaded `oauth` (and refused broken /
 *   duplicate settings).
 * @param dryRun - When true, only check the write; when false, save it.
 * @returns The settings file path, whether the switch was turned on, and the
 *   project-relative paths written (or that would be) for the settings file.
 */
export async function ensureOauthEnabled(
  store: ConfigStore,
  config: ZitadelConfig,
  dryRun: boolean,
): Promise<{
  readonly file: string;
  readonly switched: boolean;
  readonly written: readonly string[];
}> {
  const existing = config.oauth.all[0];
  const edit = existing === undefined ? undefined : existing.withEnabled(true);
  const document = edit?.document ?? OAuthSettings.enabled();
  const switched = edit?.changed !== false;
  if (!switched) {
    return { file: document.path, switched: false, written: [] };
  }
  const change = config.oauth.put(document);
  if (dryRun) {
    await change.check(store);
    return { file: document.path, switched: true, written: [document.path] };
  }
  const written = await change.save(store);
  return { file: document.path, switched: true, written };
}

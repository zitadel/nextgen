import { Collection } from "@/lib/zitadel/resources/collection";
import type { ReleaseRetentionSettings } from "@/lib/zitadel/resources/release-retention/release-retention";

/**
 * The release retention settings: `.zitadel/releases/retention.json`, or
 * nothing.
 */
export class ReleaseRetentionSettingsCollection extends Collection<ReleaseRetentionSettings> {
  /**
   * The kind of file the collection owns.
   */
  readonly kinds = ["release-retention"] as const;
}

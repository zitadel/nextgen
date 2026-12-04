import { Collection } from "@/lib/zitadel/resources/collection";
import type { PinningSettings } from "@/lib/zitadel/resources/pinning/pinning";

/**
 * The pinning settings: `.zitadel/releases/pinning.json`, or nothing.
 */
export class PinningSettingsCollection extends Collection<PinningSettings> {
  /**
   * The kind of file the collection owns.
   */
  readonly kinds = ["pinning"] as const;
}

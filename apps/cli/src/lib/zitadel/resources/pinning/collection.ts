import { Collection } from "@/lib/zitadel/resources/collection";
import type { PinningSettings } from "@/lib/zitadel/resources/pinning/pinning";

/**
 * The pinning settings files under `.zitadel/pinning/`.
 *
 * @remarks
 * A deploy carries at most one, and refuses more; the collection holds every
 * file there so that refusal can name them.
 */
export class PinningSettingsCollection extends Collection<PinningSettings> {
  /**
   * The kind of file the collection owns.
   */
  readonly kinds = ["pinning"] as const;
}

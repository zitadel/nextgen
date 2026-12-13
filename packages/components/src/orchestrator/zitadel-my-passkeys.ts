import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { passkeysSection } from "./account/passkeys.js";
import type { AccountSection } from "./account/section.js";

/**
 * `<zitadel-my-passkeys>`: the passkeys the signed-in user can sign in with, with the adding and
 * removing of each one.
 *
 * Standalone it draws the page shell and a card with the heading "Passkeys". Embedded, it draws
 * only the list and the add button, as the passkeys tab of `<zitadel-my-profile>` does. Adding
 * asks the browser for a passkey, and removing asks first. The server refuses to remove the only
 * way the user can sign in.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The list of passkeys and the add button.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads the section again after a failure.
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - A passkey was added or removed.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-passkeys")
export class ZitadelMyPasskeys extends ZitadelMyElement {
  /**
   * The section this element draws: the passkeys of the signed-in user.
   *
   * @returns The passkeys section.
   */
  protected override get definition(): AccountSection {
    return passkeysSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-passkeys": ZitadelMyPasskeys;
  }
}

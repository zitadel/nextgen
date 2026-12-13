import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { connectedAppsSection } from "./account/connected-apps.js";
import type { AccountSection } from "./account/section.js";

/**
 * `<zitadel-my-apps>`: the apps the signed-in user let act for them, with the scopes each was
 * granted, and the revoking of one app or of all of them.
 *
 * Standalone it draws the page shell and a card with the heading "Connected apps". Embedded, it
 * draws only the list, as the apps tab of `<zitadel-my-profile>` does. Revoking asks first, and
 * the app has to ask the user again before it can reconnect.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The list of connected apps.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads the section again after a failure.
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - An app or all apps were revoked.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-apps")
export class ZitadelMyApps extends ZitadelMyElement {
  /**
   * The section this element draws: the apps connected to the account.
   *
   * @returns The connected apps section.
   */
  protected override get definition(): AccountSection {
    return connectedAppsSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-apps": ZitadelMyApps;
  }
}

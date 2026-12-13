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
 * @csspart group - The list and the button under it.
 * @csspart list - The list.
 * @csspart item - One entry of the list.
 * @csspart item-body - The text of an entry.
 * @csspart item-title - The name of an entry.
 * @csspart item-detail - A secondary line of an entry.
 * @csspart scopes - The granted scopes of an app.
 * @csspart scope - One granted scope.
 * @csspart action - The buttons.
 * @csspart actions - A row of buttons.
 * @csspart confirm - A question before an action runs.
 * @csspart confirm-question - The text of that question.
 * @csspart sign-in - The "Sign in again" link.
 * @slot heading - Replaces the text of the heading.
 * @slot empty - Replaces the message of an empty section.
 * @slot signed-out - Replaces the message shown when nobody is signed in.
 * @slot actions - Extra controls after the section, once its data is shown.
 * @cssstate loading - The identity or the section's data is being read.
 * @cssstate error - Loading or a write failed.
 * @cssstate empty - The section has nothing to show.
 * @cssstate signed-out - Nobody is signed in.
 * @cssstate confirming - A question or an inline edit is open.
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

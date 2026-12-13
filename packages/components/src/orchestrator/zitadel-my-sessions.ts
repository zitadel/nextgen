import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { sessionsSection } from "./account/sessions.js";
import type { AccountSection } from "./account/section.js";

/**
 * `<zitadel-my-sessions>`: the places the signed-in user is signed in, with a way to sign each of
 * them out.
 *
 * Standalone it draws the page shell and a card with the heading "Sessions". Embedded, it draws
 * only the list, as the sessions tab of `<zitadel-my-profile>` does. Signing out this browser
 * dispatches `zitadel-signout`; signing out another session only removes it from the list.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The list of sessions.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads the section again after a failure.
 * @csspart list - The list.
 * @csspart item - One entry of the list.
 * @csspart item-body - The text of an entry.
 * @csspart item-title - The name of an entry.
 * @csspart item-detail - A secondary line of an entry.
 * @csspart badge - The "This device" pill.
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
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - A session was signed out.
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The visitor signed out this browser in this section.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the sessions or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-sessions")
export class ZitadelMySessions extends ZitadelMyElement {
  /**
   * The section this element draws: the sessions of the signed-in user.
   *
   * @returns The sessions section.
   */
  protected override get definition(): AccountSection {
    return sessionsSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-sessions": ZitadelMySessions;
  }
}

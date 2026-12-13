import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { deletionSection } from "./account/deletion.js";
import type { AccountSection } from "./account/section.js";

/**
 * `<zitadel-my-deletion>`: the way for the signed-in user to delete their account.
 *
 * Standalone it draws the page shell and a card with the heading "Delete account". Embedded, it
 * draws only the note and the button, as the deletion tab of `<zitadel-my-profile>` does. Deleting
 * asks first and requires the visitor to type "Delete account", then reports the change and signs
 * the element out, with `zitadel-signout` fired once.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The note and the delete button.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads the section again after a failure.
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - The account was deleted, with the action `delete`.
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The account was deleted; carries the display and identifier.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-deletion")
export class ZitadelMyDeletion extends ZitadelMyElement {
  /**
   * The section this element draws: deleting the signed-in user's account.
   *
   * @returns The deletion section.
   */
  protected override get definition(): AccountSection {
    return deletionSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-deletion": ZitadelMyDeletion;
  }
}

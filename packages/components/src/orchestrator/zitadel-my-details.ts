import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { profileSection } from "./account/profile.js";
import type { AccountSection } from "./account/section.js";

/**
 * `<zitadel-my-details>`: the signed-in user's own attributes, as far as the user schema lets them
 * be edited.
 *
 * Standalone it draws the page shell and a card with the heading "Details". Embedded, it draws
 * only the form, as the details tab of `<zitadel-my-profile>` does. The form saves the attributes
 * that changed, and a refused save marks the fields the server names.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The form.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads the section again after a failure.
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - A save of the details succeeded.
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The visitor signed out in this section, or deleted the account.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-details")
export class ZitadelMyDetails extends ZitadelMyElement {
  /**
   * The section this element draws: the user's own attributes.
   *
   * @returns The details section.
   */
  protected override get definition(): AccountSection {
    return profileSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-details": ZitadelMyDetails;
  }
}

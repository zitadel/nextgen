import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { passwordSection } from "./account/password.js";
import type { AccountSection } from "./account/section.js";

/**
 * `<zitadel-my-password>`: the signed-in user's password, changed by giving the current one, or set
 * as a first one when the user has none.
 *
 * Standalone it draws the page shell and a card with the heading "Password". Embedded, it draws
 * only the form, as the password tab of `<zitadel-my-profile>` does. The form asks for the new
 * password twice, and asks the visitor to confirm the change, since it signs out other devices and
 * disconnects connected apps. When password sign-in is off for the user, the element says so and
 * draws no form.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The form.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads the section again after a failure.
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - The password was changed.
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The visitor signed out in this section, or deleted the account.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-password")
export class ZitadelMyPassword extends ZitadelMyElement {
  /**
   * The section this element draws: the change of the password.
   *
   * @returns The password section.
   */
  protected override get definition(): AccountSection {
    return passwordSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-password": ZitadelMyPassword;
  }
}

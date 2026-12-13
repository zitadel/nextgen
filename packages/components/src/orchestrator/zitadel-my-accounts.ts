import { customElement } from "lit/decorators.js";

import { accountsSection } from "./account/accounts.js";
import { ZitadelMyElement } from "./account/element.js";
import type { AccountSection } from "./account/section.js";

/**
 * `<zitadel-my-accounts>`: the identity provider accounts the signed-in user can sign in with, and
 * the unlinking of each one.
 *
 * Standalone it draws the page shell and a card with the heading "Accounts". Embedded, it draws
 * only the list, as the accounts tab of `<zitadel-my-profile>` does. Unlinking asks first, and the
 * server refuses to unlink the only way the user can sign in.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The list of linked accounts.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads the section again after a failure.
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - A linked account was unlinked.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-accounts")
export class ZitadelMyAccounts extends ZitadelMyElement {
  /**
   * The section this element draws: the linked identity provider accounts.
   *
   * @returns The accounts section.
   */
  protected override get definition(): AccountSection {
    return accountsSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-accounts": ZitadelMyAccounts;
  }
}

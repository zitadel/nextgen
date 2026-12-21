import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { apiKeysSection } from "./account/api-keys.js";
import type { AccountSection } from "./account/section.js";

/**
 * The My profile API keys section: the personal access tokens the signed-in user holds.
 */
@customElement("zitadel-my-api-keys")
export class ZitadelMyApiKeys extends ZitadelMyElement {
  /**
   * The section this element draws.
   */
  protected override get definition(): AccountSection {
    return apiKeysSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-api-keys": ZitadelMyApiKeys;
  }
}

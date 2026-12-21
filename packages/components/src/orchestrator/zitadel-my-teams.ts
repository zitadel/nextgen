import { customElement } from "lit/decorators.js";

import { ZitadelMyElement } from "./account/element.js";
import { teamsSection } from "./account/teams.js";
import type { AccountSection } from "./account/section.js";

/**
 * The My profile Teams section: the teams the signed-in user belongs to, view only.
 */
@customElement("zitadel-my-teams")
export class ZitadelMyTeams extends ZitadelMyElement {
  /**
   * The section this element draws.
   */
  protected override get definition(): AccountSection {
    return teamsSection;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-teams": ZitadelMyTeams;
  }
}

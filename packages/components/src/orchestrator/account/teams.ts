import type { ListMyTeams200TeamsItem } from "@zitadel/api/generated/model";
import { css, html, nothing } from "lit";

import { t } from "../../styles/index.js";
import { listTeams } from "../api-client.js";

import { breakableText, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * Draws one team the signed-in user belongs to, with the role the user holds in it.
 *
 * The team is named by its name. A team the user holds no role in shows no role line.
 *
 * @param team - The team the user belongs to.
 * @param context - The helpers that translate the text.
 * @returns The list entry.
 */
function renderTeam(team: ListMyTeams200TeamsItem, context: AccountSectionContext) {
  return html`
    <li part="item" class="account-item" data-team=${team.id}>
      <div part="item-body" class="account-item-body">
        <span part="item-title">${breakableText(team.name)}</span>
        ${
          team.role
            ? html`<span part="item-detail" class="account-item-detail">
                ${context.text("account.teams.role", { role: team.role })}
              </span>`
            : nothing
        }
      </div>
    </li>
  `;
}

/**
 * The teams the signed-in user belongs to. The section is view only: it offers no action that
 * leaves a team.
 */
export const teamsSection: AccountSection<readonly ListMyTeams200TeamsItem[]> = {
  id: "teams",
  title: "account.teams.title",
  emptyMessage: "account.teams.empty",
  styles: css`
    ${listStyles}
    .teams {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: ${t.spacing["4"]};
    }
    .teams > .account-list {
      align-self: stretch;
    }
  `,
  load(context) {
    return context.read((client, init) => {
      return listTeams(client, context.projectId, init);
    });
  },
  isEmpty(teams) {
    return teams.length === 0;
  },
  render(teams, context) {
    return html`
      <div part="group" class="teams">
        <ul part="list" class="account-list">
          ${teams.map((team) => {
            return renderTeam(team, context);
          })}
        </ul>
      </div>
    `;
  },
};

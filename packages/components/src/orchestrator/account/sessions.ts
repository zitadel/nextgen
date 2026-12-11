import type { ListMySessions200SessionsItem } from "@zitadel/api/generated/model";
import { html, nothing } from "lit";

import { getSession, listSessions, revokeOtherSession } from "../api-client.js";

import { formatTimestamp, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * What the sessions section reads.
 */
export interface SessionsData {
  /**
   * The session this browser holds, which the list does not mark by itself.
   */
  readonly currentSessionId: string;
  /**
   * Every session of the user, newest first.
   */
  readonly sessions: readonly ListMySessions200SessionsItem[];
}

/**
 * Draws one session: the browser it began in, where from and when, and the button that ends it.
 *
 * @param session - The session.
 * @param current - Whether this browser holds it.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 */
function renderSession(
  session: ListMySessions200SessionsItem,
  current: boolean,
  context: AccountSectionContext,
) {
  const userAgent = session.user_agent?.user_agent;
  const device = typeof userAgent === "string" && userAgent ? userAgent : "Unknown device";
  const details = [
    session.user_agent?.ip,
    `Signed in ${formatTimestamp(session.created_at)}`,
    session.state === "expired" ? "Expired" : undefined,
  ].filter(Boolean);
  return html`
    <li class="account-item" data-session=${session.session_id}>
      <div class="account-item-body">
        <span>${device}</span>
        <span class="account-item-detail">${details.join(" · ")}</span>
        ${current ? html`<zl-pill>This device</zl-pill>` : nothing}
      </div>
      <zl-button
        hierarchy="outline"
        size="small"
        label="Sign out"
        .disabled=${context.busy}
        @click=${() => {
          if (current) {
            void context.signOut();
            return;
          }
          void context.write((client, init) => {
            return revokeOtherSession(client, session.session_id, init);
          });
        }}
      ></zl-button>
    </li>
  `;
}

/**
 * Where the signed-in user is signed in, with a way to sign each of those sessions out.
 */
export const sessionsSection: AccountSection<SessionsData> = {
  id: "sessions",
  title: "Sessions",
  emptyMessage: "You have no sessions.",
  styles: listStyles,
  async load(context) {
    const [sessions, current] = await Promise.all([
      context.read((client, init) => {
        return listSessions(client, context.projectId, init);
      }),
      context.read((client) => {
        return getSession(client, context.projectId);
      }),
    ]);
    return { currentSessionId: current?.session_id ?? "", sessions };
  },
  isEmpty(data) {
    return data.sessions.length === 0;
  },
  render(data, context) {
    return html`
      <ul class="account-list">
        ${data.sessions.map((session) => {
          return renderSession(session, session.session_id === data.currentSessionId, context);
        })}
      </ul>
    `;
  },
};

import type { ListMySessions200SessionsItem } from "@zitadel/api/generated/model";
import { html, nothing } from "lit";

import { getSession, listSessions, revokeOtherSession } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { breakableText, formatTimestamp, listStyles } from "./list.js";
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
  /**
   * The browser and the operating system that each session's user agent names, by session ID. A
   * field is missing when the agent does not name it.
   */
  readonly devices: Readonly<Record<string, DeviceParts>>;
}

/**
 * The browser and the operating system a user agent names.
 */
interface DeviceParts {
  /**
   * The name of the browser, such as "Chrome".
   */
  readonly browser?: string;
  /**
   * The name of the operating system, such as "macOS".
   */
  readonly system?: string;
}

/**
 * Draws one session: the browser it began in, where from and when, and the button that ends it.
 *
 * @param session - The session.
 * @param current - Whether this browser holds it.
 * @param parts - The browser and the operating system the session's user agent names.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 */
function renderSession(
  session: ListMySessions200SessionsItem,
  current: boolean,
  parts: DeviceParts,
  context: AccountSectionContext,
) {
  const userAgent =
    typeof session.user_agent?.user_agent === "string" ? session.user_agent.user_agent : "";
  const device =
    parts.browser && parts.system
      ? context.text("account.sessions.device", { browser: parts.browser, os: parts.system })
      : userAgent || context.text("account.sessions.unknown_device");
  const details = [
    session.user_agent?.ip,
    context.text("account.sessions.signed_in", {
      time: formatTimestamp(session.created_at, context.language),
    }),
    session.state === "expired" ? context.text("account.sessions.expired") : undefined,
  ].filter(Boolean);
  return html`
    <li part="item" class="account-item" data-session=${session.session_id}>
      <div part="item-body" class="account-item-body">
        <span part="item-title" title=${userAgent}>${breakableText(device)}</span>
        <span part="item-detail" class="account-item-detail">${details.join(" · ")}</span>
        ${current ? html`<zl-pill part="badge">${context.text("account.sessions.this_device")}</zl-pill>` : nothing}
      </div>
      ${renderConfirmed(context, {
        key: session.session_id,
        label: context.text("account.sessions.sign_out"),
        item: device,
        question: current
          ? context.text("account.sessions.sign_out_this_device_question")
          : context.text("account.sessions.sign_out_question", { device }),
        run: () => {
          if (current) {
            void context.signOut();
            return;
          }
          void context.write(
            (client, init) => {
              return revokeOtherSession(client, context.projectId, session.session_id, init);
            },
            { action: "revoke", successMessage: context.text("account.sessions.signed_out") },
          );
        },
      })}
    </li>
  `;
}

/**
 * Where the signed-in user is signed in, with a way to sign each of those sessions out.
 */
export const sessionsSection: AccountSection<SessionsData> = {
  id: "sessions",
  title: "account.sessions.title",
  emptyMessage: "account.sessions.empty",
  styles: listStyles,
  async load(context) {
    const [sessions, current, { default: Bowser }] = await Promise.all([
      context.read((client, init) => {
        return listSessions(client, context.projectId, init);
      }),
      context.read((client) => {
        return getSession(client, { projectId: context.projectId });
      }),
      import("bowser"),
    ]);
    const devices = Object.fromEntries(
      sessions.map((session) => {
        const userAgent =
          typeof session.user_agent?.user_agent === "string" ? session.user_agent.user_agent : "";
        const parsed = userAgent ? Bowser.parse(userAgent) : undefined;
        return [session.session_id, { browser: parsed?.browser.name, system: parsed?.os.name }];
      }),
    );
    return { currentSessionId: current?.session_id ?? "", sessions, devices };
  },
  isEmpty(data) {
    return data.sessions.length === 0;
  },
  render(data, context) {
    const others = data.sessions.filter((session) => {
      return session.session_id !== data.currentSessionId;
    });
    const signOutOthers =
      others.length > 0
        ? html`<div part="actions" class="account-actions">
            ${renderConfirmed(context, {
              key: "others",
              label: context.text("account.sessions.sign_out_others"),
              question: context.text("account.sessions.sign_out_others_question"),
              run: () => {
                void context.write(
                  async (client, init) => {
                    const results = await Promise.allSettled(
                      others.map((session) => {
                        return revokeOtherSession(
                          client,
                          context.projectId,
                          session.session_id,
                          init,
                        );
                      }),
                    );
                    const failed = results.find((result) => {
                      return result.status === "rejected";
                    });
                    if (failed) {
                      throw failed.reason;
                    }
                  },
                  {
                    action: "revoke",
                    reload: "always",
                    successMessage: context.text("account.sessions.others_signed_out"),
                    errorMessage: () => {
                      return context.text("account.sessions.sign_out_others_error");
                    },
                  },
                );
              },
            })}
          </div>`
        : nothing;
    return html`
      <ul part="list" class="account-list">
        ${data.sessions.map((session) => {
          return renderSession(
            session,
            session.session_id === data.currentSessionId,
            data.devices[session.session_id] ?? {},
            context,
          );
        })}
      </ul>
      ${signOutOthers}
    `;
  },
};

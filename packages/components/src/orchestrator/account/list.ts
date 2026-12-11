import { css } from "lit";

import { t } from "../../styles/index.js";

/**
 * Styles of the lists the account sections show, such as the sessions: one row per entry, with its
 * text on the left and its actions on the right. Every section shares the element's shadow root,
 * so one section naming these styles is enough for all of them.
 */
export const listStyles = css`
  .account-list {
    display: flex;
    flex-direction: column;
    gap: ${t.spacing["4"]};
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .account-item {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: ${t.spacing["2"]};
    border-bottom: 1px solid ${t.theme.border};
    padding-bottom: ${t.spacing["4"]};
  }
  .account-item-body {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: ${t.spacing["0-5"]};
    min-width: 0;
    flex: 1;
    overflow-wrap: anywhere;
    font-family: ${t.font.family.sans};
    font-size: ${t.text.sm.size};
    line-height: ${t.text.sm.leading};
    color: ${t.theme.foreground};
  }
  .account-item-detail {
    color: ${t.theme.mutedForeground};
  }
  .account-note {
    margin: 0;
    font-family: ${t.font.family.sans};
    font-size: ${t.text.sm.size};
    line-height: ${t.text.sm.leading};
    color: ${t.theme.mutedForeground};
  }
  .account-actions {
    display: flex;
    flex-wrap: wrap;
    gap: ${t.spacing["2"]};
  }
  .account-confirm {
    display: flex;
    flex-direction: column;
    gap: ${t.spacing["2"]};
    font-family: ${t.font.family.sans};
    font-size: ${t.text.sm.size};
    line-height: ${t.text.sm.leading};
    color: ${t.theme.foreground};
  }
`;

/**
 * A timestamp of the API as the visitor's locale writes it.
 *
 * @param timestamp - An RFC 3339 timestamp.
 * @returns The date and time, or the input when it is no timestamp.
 */
export function formatTimestamp(timestamp: string): string {
  const parsed = new Date(timestamp);
  if (Number.isNaN(parsed.getTime())) {
    return timestamp;
  }
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(parsed);
}

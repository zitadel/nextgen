import { css, html } from "lit";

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
    container-type: inline-size;
  }
  .account-item {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: ${t.spacing["3"]};
    border-bottom: 1px solid ${t.theme.border};
    padding-bottom: ${t.spacing["4"]};
  }
  /* A divider separates a row from what follows it, so the last row of the section has none. */
  .account-list:nth-last-child(1 of :not(slot)) .account-item:last-child {
    border-bottom: 0;
    padding-bottom: 0;
  }
  .account-item-body {
    display: flex;
    flex: 1 1 12rem;
    flex-direction: column;
    align-items: flex-start;
    gap: ${t.spacing["1"]};
    min-width: 0;
    word-break: normal;
    overflow-wrap: anywhere;
    font-family: ${t.font.family.sans};
    font-size: ${t.text.sm.size};
    line-height: ${t.text.sm.leading};
    font-weight: ${t.font.weight.medium};
    color: ${t.theme.foreground};
  }
  .account-item-detail {
    font-weight: ${t.font.weight.normal};
    color: ${t.theme.mutedForeground};
  }
  .account-note {
    margin: 0;
    font-family: ${t.font.family.sans};
    font-size: ${t.text.sm.size};
    line-height: ${t.text.sm.leading};
    color: ${t.theme.mutedForeground};
  }
  @container (max-width: 28rem) {
    .account-item {
      flex-direction: column;
      align-items: stretch;
    }
    .account-item-body {
      flex: none;
      width: 100%;
    }
    .account-actions,
    .account-item > zl-button {
      align-self: flex-start;
    }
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
 * A value that may be a URL or a long token, such as a client ID or a user agent, with a line break
 * allowed after each `/` and `.`, so it breaks at a path segment before it breaks inside one.
 *
 * @param value - The text to show.
 * @returns The text with a break opportunity after each separator.
 */
export function breakableText(value: string) {
  const pieces = value.split(/(?<=[./])/);
  return pieces.map((piece, index) => (index === 0 ? piece : html`<wbr />${piece}`));
}

/**
 * A timestamp of the API as the visitor's locale writes it.
 *
 * @param timestamp - An RFC 3339 timestamp.
 * @param language - The BCP 47 tag of the element, or an empty string for the browser's own.
 * @returns The date and time, or the input when it is no timestamp.
 */
export function formatTimestamp(timestamp: string, language: string): string {
  const parsed = new Date(timestamp);
  if (Number.isNaN(parsed.getTime())) {
    return timestamp;
  }
  const options: Intl.DateTimeFormatOptions = {
    dateStyle: "medium",
    timeStyle: "short",
  };
  try {
    return new Intl.DateTimeFormat(language || undefined, options).format(parsed);
  } catch {
    return new Intl.DateTimeFormat(undefined, options).format(parsed);
  }
}

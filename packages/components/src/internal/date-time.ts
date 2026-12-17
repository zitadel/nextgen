/**
 * What a `date_time` field submits: `datetime-local` yields local time with no
 * offset (`2026-11-03T12:00`), which the server's `date-time` format refuses.
 * An empty or unparsable value goes as it is, for the server to judge.
 *
 * @param value - What the input holds.
 * @returns The RFC 3339 timestamp, or `value` unchanged.
 */
export function localDateTimeToRfc3339(value: string): string {
  const parsed = new Date(value);
  return value === "" || Number.isNaN(parsed.getTime()) ? value : parsed.toISOString();
}

/**
 * What a `date_time` field shows for a value the server prefills: an RFC 3339
 * timestamp is no valid `datetime-local` value, so the browser would blank it
 * and the next submit would clear it. Anything else goes as it is.
 *
 * @param value - What the server sent.
 * @returns The local date and time, or `value` unchanged.
 */
export function rfc3339ToLocalDateTime(value: string): string {
  const parsed = new Date(value);
  if (!/(?:Z|[+-]\d{2}:\d{2})$/i.test(value) || Number.isNaN(parsed.getTime())) {
    return value;
  }
  const shifted = new Date(parsed.getTime() - parsed.getTimezoneOffset() * 60_000);
  return shifted.toISOString().slice(0, -1);
}

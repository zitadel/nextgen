import { describe, expect, it } from "vitest";

import { formatTimestamp } from "./list.js";

const TIMESTAMP = "2026-12-01T09:30:00Z";

describe("formatTimestamp", () => {
  it.each(["en_US", ""])("writes the browser's own format for the tag %o", (language) => {
    const expected = new Intl.DateTimeFormat(undefined, {
      dateStyle: "medium",
      timeStyle: "short",
    }).format(new Date(TIMESTAMP));

    expect(formatTimestamp(TIMESTAMP, language)).toBe(expected);
  });
});

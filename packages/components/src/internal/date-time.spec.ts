import { describe, expect, it } from "vitest";

import { localDateTimeToRfc3339, rfc3339ToLocalDateTime } from "./date-time.js";

describe("localDateTimeToRfc3339", () => {
  it("writes a local date and time as an RFC 3339 timestamp in UTC", () => {
    expect(localDateTimeToRfc3339("2026-11-03T12:00")).toMatch(/^2026-11-0[23]T\d{2}:00:00\.000Z$/);
  });

  it("leaves an empty value as it is", () => {
    expect(localDateTimeToRfc3339("")).toBe("");
  });

  it("leaves an unparsable value as it is, for the server to refuse", () => {
    expect(localDateTimeToRfc3339("not a date")).toBe("not a date");
  });
});

describe("rfc3339ToLocalDateTime", () => {
  it("shows a timestamp as the local date and time it names", () => {
    expect(rfc3339ToLocalDateTime(localDateTimeToRfc3339("2026-11-03T12:00"))).toBe(
      "2026-11-03T12:00:00.000",
    );
  });

  it("leaves a value without an offset as it is", () => {
    expect(rfc3339ToLocalDateTime("2026-11-03T12:00")).toBe("2026-11-03T12:00");
  });

  it("leaves an unparsable value as it is", () => {
    expect(rfc3339ToLocalDateTime("2026-13-45T99:00Z")).toBe("2026-13-45T99:00Z");
  });
});

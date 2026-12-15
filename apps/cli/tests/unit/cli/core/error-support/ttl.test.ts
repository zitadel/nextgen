import { describe, expect, it } from "vitest";

import { TTL_WORDINGS } from "@/cli/core/error-support/ttl";

describe("TTL_WORDINGS", () => {
  it.each([
    {
      reason: "ttl-invalid" as const,
      hint: "Use a whole number followed by s, m, h or d, e.g. 7d, 12h or 90m.",
    },
  ])("advises on $reason", ({ reason, hint }) => {
    expect(TTL_WORDINGS[reason]).toEqual({ hint });
  });
});

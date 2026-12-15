import { describe, expect, it } from "vitest";

import { VARIABLE_WORDINGS } from "@/cli/core/error-support/variable";

describe("VARIABLE_WORDINGS", () => {
  it.each([
    {
      reason: "variable-not-boolean" as const,
      hint: "A boolean variable is exactly true or false.",
    },
    {
      reason: "variable-not-number" as const,
      hint: "Write it as a JSON number, such as 5, -1.5 or 1e3.",
    },
    {
      reason: "variable-number-too-large" as const,
      hint: "Store it as a string, which keeps every digit.",
    },
  ])("advises on $reason", ({ reason, hint }) => {
    expect(VARIABLE_WORDINGS[reason]).toEqual({ hint });
  });
});

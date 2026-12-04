import { describe, expect, it } from "vitest";

import SettingsReleaseRetention from "@/cli/commands/settings/release-retention";
import { parseFlag } from "@tests/helpers/inputs";

describe("--keep", () => {
  it.each([
    ["0", 0],
    ["2", 2],
    ["10", 10],
    [" 3 ", 3],
  ])("reads %j as %i deployments", async (input, keep) => {
    await expect(parseFlag(SettingsReleaseRetention.flags.keep, input, "keep")).resolves.toBe(keep);
  });

  it.each(["11", "-1", "1.5", "all", "1e1"])("refuses %j", async (input) => {
    await expect(
      parseFlag(SettingsReleaseRetention.flags.keep, input, "keep"),
    ).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: `${input} is not a valid keep`,
      hint: "Use a whole number from 0 to 10.",
    });
  });
});

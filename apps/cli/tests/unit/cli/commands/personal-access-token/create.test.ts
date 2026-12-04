import { describe, expect, it } from "vitest";

import PatCreate from "@/cli/commands/personal-access-token/create";
import { parseFlag } from "@tests/helpers/inputs";

describe("personal-access-token create", () => {
  describe("with --name", () => {
    it("takes a name, trimmed", async () => {
      await expect(parseFlag(PatCreate.flags.name, "  Deploy from CI ", "name")).resolves.toBe(
        "Deploy from CI",
      );
    });

    it("counts characters, not UTF-16 units, against the limit", async () => {
      const wide = "😀".repeat(200);

      await expect(parseFlag(PatCreate.flags.name, wide, "name")).resolves.toBe(wide);
    });

    it.each([
      ["a blank", "   "],
      ["a name over 200 characters", "x".repeat(201)],
    ])("refuses %s, saying how long a name may be", async (_, value) => {
      await expect(parseFlag(PatCreate.flags.name, value, "name")).rejects.toMatchObject({
        code: "E_VALIDATION",
        hint: "Pass a name of 1 to 200 characters that tells this token from your others.",
      });
    });
  });

  describe("with --expires-in", () => {
    it.each(["1", "90"])("takes %s days", async (value) => {
      await expect(parseFlag(PatCreate.flags["expires-in"], value, "expires-in")).resolves.toBe(
        Number(value),
      );
    });

    it.each([
      ["no day", "0"],
      ["more than 90 days", "91"],
      ["part of a day", "1.5"],
    ])("refuses %s, saying a token cannot be extended", async (_, value) => {
      await expect(
        parseFlag(PatCreate.flags["expires-in"], value, "expires-in"),
      ).rejects.toMatchObject({
        code: "E_VALIDATION",
        hint: "Use a whole number of days from 1 to 90; a token cannot be extended later.",
      });
    });
  });
});

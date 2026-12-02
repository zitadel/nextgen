import { describe, expect, it } from "vitest";

import PatRevoke from "@/cli/commands/personal-access-token/revoke";
import { parseArg } from "@tests/helpers/inputs";

const TOKEN = "tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E";

describe("personal-access-token revoke", () => {
  describe("with a token id", () => {
    it("takes it, trimmed", async () => {
      await expect(parseArg(PatRevoke.args.token_id, ` ${TOKEN}\n`, "token_id")).resolves.toBe(
        TOKEN,
      );
    });

    it.each([
      ["another resource's id", "inv_01JCQK5R7T9V1X3Z5B7D9F1H3J"],
      ["the token itself", "zpat_01JD3B7K2M9P4R6T8V0X2Z4C6E_secret"],
    ])("refuses %s, saying where to list tokens", async (_, value) => {
      await expect(parseArg(PatRevoke.args.token_id, value, "token_id")).rejects.toMatchObject({
        code: "E_VALIDATION",
        hint: "Find one with `zitadel personal-access-token list`.",
      });
    });
  });
});

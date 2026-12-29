import { describe, expect, it } from "vitest";

import type { Issue } from "@/lib/zitadel";
import { RETIRED_RULES } from "@/lib/zitadel/rules/retired";
import { aConfig, aStore, type ConfigDocuments } from "@tests/helpers/config";

/**
 * The login flow files an earlier CLI scaffolded, as a project may still hold
 * them.
 */
const FLOW_FILES = {
  ".zitadel/flows/default-login.json": "{}",
  ".zitadel/flows/staff-login.json": "{}",
  ".zitadel/flows/README.md": "# flows\n",
};

/**
 * Run the rules about files nothing reads any more.
 *
 * @param files - The files the project still holds.
 * @param documents - The project's documents.
 * @returns Every finding.
 */
function retiredIssues(
  files: Readonly<Record<string, string>>,
  documents: ConfigDocuments = {},
): readonly Issue[] {
  return RETIRED_RULES.flatMap((rule) => {
    return rule.check(aConfig(documents), { store: aStore(documents, files) });
  });
}

describe("RETIRED_RULES", () => {
  describe("retired/login-flows", () => {
    it("refuses a project that still holds login flows, once for all of them", () => {
      const issues = retiredIssues(FLOW_FILES);

      expect(issues).toMatchObject([
        { severity: "error", rule: "retired/login-flows", file: ".zitadel/flows" },
      ]);
    });

    it("says how to keep sign-up closed when no policy does", () => {
      const issues = retiredIssues(FLOW_FILES);

      expect(issues).toMatchObject([
        {
          message: expect.stringContaining(
            'set "open": false in the config of .zitadel/policies/sign_up.json first, or anyone can sign up',
          ),
        },
      ]);
    });

    it("asks only to delete the files when the sign-up policy already closes sign-up", () => {
      const issues = retiredIssues(FLOW_FILES, {
        policies: { "sign_up.json": { policy: "sign_up", config: { open: false } } },
      });

      expect(issues).toMatchObject([
        { message: expect.stringMatching(/decide how it looks\. Delete this directory\.$/) },
      ]);
    });

    it.each([
      ["there is no such directory", {}],
      ["it holds no JSON", { ".zitadel/flows/README.md": "# flows\n" }],
    ])("stays silent when %s", (_why, files) => {
      const issues = retiredIssues(files);

      expect(issues).toEqual([]);
    });

    it("is skipped when the run has no store to look in", () => {
      const issues = RETIRED_RULES.flatMap((rule) => {
        return rule.check(aConfig(), {});
      });

      expect(issues).toEqual([]);
    });
  });
});

import { describe, expect, it } from "vitest";

import { defineRule } from "@/lib/zitadel/rules/rule";
import { aConfig } from "@tests/helpers/config";

/**
 * What the rules in these tests look at: a provider in a file.
 */
type Fact = {
  readonly file: string;
  readonly provider: string;
  readonly bad: boolean;
};

/**
 * A fact about a provider.
 *
 * @param provider - The provider.
 * @param overrides - What to set in place of the defaults.
 * @returns The fact.
 */
function aFact(provider: string, overrides: Partial<Fact> = {}): Fact {
  return { file: "a.json", provider, bad: true, ...overrides };
}

describe("defineRule", () => {
  describe("when it has no condition", () => {
    it("reports every fact, one issue each, in order", () => {
      const rule = defineRule<Fact>({
        id: "sso/duplicate-slug",
        severity: "error",
        each: () => {
          return [aFact("one"), aFact("two")];
        },
        file: (fact) => {
          return fact.file;
        },
        says: (fact) => {
          return `about ${fact.provider}`;
        },
      });

      const issues = rule.check(aConfig(), {});

      expect(issues).toEqual([
        { severity: "error", rule: "sso/duplicate-slug", file: "a.json", message: "about one" },
        { severity: "error", rule: "sso/duplicate-slug", file: "a.json", message: "about two" },
      ]);
    });
  });

  describe("with a condition", () => {
    it("reports only the facts it holds for", () => {
      const rule = defineRule<Fact>({
        id: "sso/duplicate-slug",
        severity: "error",
        each: () => {
          return [aFact("kept"), aFact("dropped", { bad: false })];
        },
        when: (fact) => {
          return fact.bad;
        },
        file: (fact) => {
          return fact.file;
        },
        says: (fact) => {
          return fact.provider;
        },
      });

      const issues = rule.check(aConfig(), {});

      expect(issues).toMatchObject([{ message: "kept" }]);
    });
  });

  describe("with a slug", () => {
    it("names it in the issue", () => {
      const rule = defineRule<Fact>({
        id: "sso/duplicate-slug",
        severity: "error",
        each: () => {
          return [aFact("one")];
        },
        file: (fact) => {
          return fact.file;
        },
        slug: (fact) => {
          return fact.provider;
        },
        says: () => {
          return "m";
        },
      });

      const issues = rule.check(aConfig(), {});

      expect(issues).toEqual([
        {
          severity: "error",
          rule: "sso/duplicate-slug",
          file: "a.json",
          slug: "one",
          message: "m",
        },
      ]);
    });
  });
});

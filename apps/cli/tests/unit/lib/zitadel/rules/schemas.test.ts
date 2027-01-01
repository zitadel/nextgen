import { describe, expect, it } from "vitest";

import type { Issue } from "@/lib/zitadel";
import { SCHEMA_RULES } from "@/lib/zitadel/rules/schemas";
import type { JsonObject } from "@/lib/zitadel/types";
import { aConfig, aUserSchema } from "@tests/helpers/config";

/**
 * The properties every schema here defines, one of them inside another.
 */
const PROPERTIES = {
  email: { type: "string" },
  company: { type: "string" },
  address: { type: "object", properties: { street: { type: "string" } } },
};

/**
 * Run the rules about one user schema.
 *
 * @param schema - The schema's keywords beside its properties.
 * @returns Every finding.
 */
function schemaIssues(schema: JsonObject): readonly Issue[] {
  const config = aConfig({
    schemas: { "human.json": aUserSchema({ properties: PROPERTIES, ...schema }) },
  });
  return SCHEMA_RULES.flatMap((rule) => {
    return rule.check(config, {});
  });
}

describe("SCHEMA_RULES", () => {
  describe("schema/sign-up-field", () => {
    it("refuses a name the schema does not define, and names the likely typo", () => {
      const issues = schemaIssues({ "x-sign-up": ["email", "compnay"] });

      expect(issues).toEqual([
        {
          severity: "error",
          rule: "schema/sign-up-field",
          file: ".zitadel/schemas/human.json",
          message:
            'x-sign-up names "compnay", which the schema does not define under "properties". Did you mean "company"? Fix the name, define the property, or remove it from the list.',
        },
      ]);
    });

    it.each(["address.city", "company.name", "constructor"])("refuses the path %s", (path) => {
      const issues = schemaIssues({ "x-sign-up": [path] });

      expect(issues).toMatchObject([
        { message: expect.stringContaining(`x-sign-up names "${path}"`) },
      ]);
    });

    it.each([
      ["every name is defined", { "x-sign-up": ["company", "email", "address.street"] }],
      ["there is no list", {}],
    ])("stays silent when %s", (_why, schema) => {
      const issues = schemaIssues(schema);

      expect(issues).toEqual([]);
    });
  });
});

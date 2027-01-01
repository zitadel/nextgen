/**
 * The rules about one user schema file that its contract cannot check: a
 * keyword that names a property the schema does not define.
 */

import { defineRule, type Rule } from "@/lib/zitadel/rules/rule";
import { didYouMean } from "@/lib/zitadel/utils/spelling";

/**
 * The rules about one user schema.
 */
export const SCHEMA_RULES: readonly Rule[] = [
  /**
   * A schema's x-sign-up names a property the schema does not define.
   *
   * @remarks
   * Why it matters: The server refuses the release, so a dry run that says nothing promises a
   * deploy that fails. It usually means a mistyped property name.
   *
   * Reported once: One finding per name.
   *
   * Fix: Fix the name, define the property, or remove the name from the list.
   */
  defineRule({
    id: "schema/sign-up-field",
    severity: "error",
    each: (config) => {
      return config.schemas.all.flatMap((schema) => {
        return schema.undefinedSignUpFields.map((path) => {
          return { schema, path };
        });
      });
    },
    file: (fact) => {
      return fact.schema.path;
    },
    says: (fact) => {
      return `x-sign-up names "${fact.path}", which the schema does not define under "properties".${didYouMean(fact.path, fact.schema.propertyNames)} Fix the name, define the property, or remove it from the list.`;
    },
  }),
];

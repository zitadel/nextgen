import { defineRule, type Rule } from "@/lib/zitadel/rules/rule";
import { quote } from "@/lib/zitadel/rules/sso/shared";

/**
 * The providers a list names more than once, which offers their button twice.
 *
 * @param providers - The providers, as listed.
 * @returns Each repeated provider once, in the order first repeated.
 */
function repeatedProviders(providers: readonly string[]): readonly string[] {
  return [
    ...new Set(
      providers.filter((provider, index) => {
        return providers.indexOf(provider) !== index;
      }),
    ),
  ];
}

/**
 * A schema's sso.providers lists the same provider twice.
 *
 * @remarks
 * Why it matters: A duplicate entry is a mistake in the list the schema's sign-in methods are
 * built from.
 *
 * Reported once: Each repeated provider is reported once, however many times it repeats.
 *
 * Fix: List each provider once.
 *
 * Origin: #2889; docs/design/idp/2-auth-method-selection.md#validation-rules as Duplicate
 * Provider.
 */
export const DUPLICATE_PROVIDER: Rule = defineRule({
  id: "sso/duplicate-provider",
  severity: "error",
  each: (config) => {
    return config.schemas.all.flatMap((schema) => {
      return repeatedProviders(schema.providers).map((slug) => {
        return { schema, slug };
      });
    });
  },
  file: (fact) => {
    return fact.schema.path;
  },
  slug: (fact) => {
    return fact.slug;
  },
  says: (fact) => {
    return `sso.providers lists ${quote(fact.slug)} more than once. List each provider once.`;
  },
});

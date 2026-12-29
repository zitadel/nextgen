import type { ZitadelConfig } from "@/lib/zitadel/config";
import type { Issue, RuleId, Severity, ValidationContext } from "@/lib/zitadel/rules/types";

/**
 * One rule, stated declaratively: for each fact in the configuration, when the
 * condition holds, say this.
 *
 * @typeParam Fact - What the rule looks at.
 */
export type RuleSpec<Fact> = {
  /**
   * The rule's id.
   */
  readonly id: RuleId;

  /**
   * How serious the rule's findings are.
   */
  readonly severity: Severity;

  /**
   * The facts the rule looks at, given what the run knows beyond the files.
   */
  readonly each: (config: ZitadelConfig, context: ValidationContext) => readonly Fact[];

  /**
   * Whether a fact is a problem. Every fact is when there is no condition.
   */
  readonly when?: (fact: Fact) => boolean;

  /**
   * The file the problem is in.
   */
  readonly file: (fact: Fact) => string;

  /**
   * The connection slug the problem is about, when it is about one.
   */
  readonly slug?: (fact: Fact) => string;

  /**
   * What to say.
   */
  readonly says: (fact: Fact) => string;
};

/**
 * A rule ready to run: the check that finds its issues.
 */
export type Rule = {
  /**
   * Find the rule's issues in a configuration.
   */
  readonly check: (config: ZitadelConfig, context: ValidationContext) => readonly Issue[];
};

/**
 * Make a rule from its statement.
 *
 * @param spec - What the rule looks at, when it fires and what it says.
 * @returns The rule.
 */
export function defineRule<Fact>(spec: RuleSpec<Fact>): Rule {
  return {
    check: (config, context) => {
      return spec
        .each(config, context)
        .filter((fact) => {
          return spec.when === undefined || spec.when(fact);
        })
        .map((fact) => {
          return issueOf(spec, fact);
        });
    },
  };
}

/**
 * One issue, from the fact it is about.
 *
 * @param spec - The rule.
 * @param fact - The fact.
 * @returns The issue.
 */
function issueOf<Fact>(spec: RuleSpec<Fact>, fact: Fact): Issue {
  const found = { severity: spec.severity, rule: spec.id, file: spec.file(fact) };
  const slug = spec.slug?.(fact);
  if (slug === undefined) {
    return { ...found, message: spec.says(fact) };
  }
  return { ...found, slug, message: spec.says(fact) };
}

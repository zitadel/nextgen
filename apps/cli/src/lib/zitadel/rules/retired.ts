/**
 * The rule that finds files an earlier version of the product read and
 * nothing reads any more. Leaving them alone would change how the project
 * behaves without saying so.
 */

import { SignupPolicy } from "@/lib/zitadel/resources/policies";
import { defineRule, type Rule } from "@/lib/zitadel/rules/rule";
import { RETIRED_FLOWS_DIRECTORY } from "@/lib/zitadel/types";

/**
 * The rules about files nothing reads any more.
 */
export const RETIRED_RULES: readonly Rule[] = [
  /**
   * The project still has login flow files under .zitadel/flows/.
   *
   * @remarks
   * Why it matters: What a flow file says no longer holds. A flow could keep sign-up closed by
   * having no register step, and without the flow anyone can sign up unless the sign-up policy says
   * otherwise, so a deploy stops instead of opening it.
   *
   * Reported once: One finding on the directory, however many flow files it holds. A project whose
   * sign-up policy already closes sign-up is told only to delete the files. Not reported without a
   * store to look in.
   *
   * Fix: Close sign-up in the sign-up policy if a flow kept it closed, then delete the directory.
   */
  defineRule({
    id: "retired/login-flows",
    severity: "error",
    each: (config, context) => {
      const files = context.store?.listJsonFiles(RETIRED_FLOWS_DIRECTORY) ?? [];
      if (files.length === 0) {
        return [];
      }
      return [{ closed: config.policies.signup?.closesSignUp === true }];
    },
    file: () => {
      return RETIRED_FLOWS_DIRECTORY;
    },
    says: (fact) => {
      const gone =
        "login flows are gone, and nothing reads these files. Your user schemas, policies and connections now decide how people sign in, and the options of <zitadel-login> decide how it looks.";
      if (fact.closed) {
        return `${gone} Delete this directory.`;
      }
      return `${gone} If a flow kept sign-up closed by having no register step, set "open": false in the config of ${SignupPolicy.PATH} first, or anyone can sign up. Then delete this directory.`;
    },
  }),
];

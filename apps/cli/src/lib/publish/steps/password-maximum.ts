import { isCancellation } from "@/lib/errors";
import type { Step, StepContext, StepResult } from "@/lib/publish/pipeline";
import { PASSWORD_POLICY_NAME } from "@/lib/zitadel/resources/policies/types";

/**
 * Warn when the password policy allows longer passwords than the project
 * takes: a project that hashes passwords with bcrypt takes 72 bytes, whatever
 * its policy says.
 *
 * @remarks
 * The server is asked about a password of exactly the policy's maximum, since
 * only it knows the hashing method of a project that chose none.
 *
 * The server holds every password to its own limit, so a maximum that is too
 * high harms nobody. It is only a warning, and a check the server could not
 * answer is left out without one.
 */
export const passwordMaximumStep: Step = {
  name: "password-maximum",
  runsFor: ["deploy", "preview"],
  async run(ctx: StepContext): Promise<StepResult | undefined> {
    const policy = ctx.config.policies.password;
    const maximum = policy?.maxLength;
    if (policy === undefined || maximum === undefined) {
      return undefined;
    }
    try {
      const decision = await ctx.policies.evaluate({
        policy: PASSWORD_POLICY_NAME,
        config: { max_length: maximum },
        input: { password: "a".repeat(maximum) },
      });
      const accepted = decision.violations?.max_length;
      if (typeof accepted !== "number" || accepted >= maximum) {
        return undefined;
      }
      return {
        warnings: [
          `${policy.path}: config.max_length is ${maximum}, but this project takes passwords of at most ${accepted} characters because of its password hashing method. Longer passwords are refused.`,
        ],
      };
    } catch (error) {
      if (isCancellation(error)) {
        throw error;
      }
      return undefined;
    }
  },
};

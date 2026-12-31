import { describe, expect } from "vitest";

import { passwordMaximumStep } from "@/lib/publish/steps/password-maximum";
import { answering, refusal } from "@tests/helpers/api-answers";
import { aConfig, aPasswordPolicy } from "@tests/helpers/config";
import { aStepContext } from "@tests/helpers/step-context";
import { it } from "@tests/fixtures";
import type { JsonObject } from "@/lib/zitadel";

/**
 * The context of a deploy whose password policy has `settings`.
 *
 * @param settings - The policy's `config`.
 * @returns The context.
 */
function aDeployOf(settings: JsonObject) {
  return aStepContext({
    config: aConfig({ policies: { "password.json": aPasswordPolicy(settings) } }),
  });
}

describe("passwordMaximumStep", () => {
  it("warns when the project takes shorter passwords than the policy allows", async ({
    server,
  }) => {
    const asked = answering(server, "evaluatePolicy", {
      allowed: false,
      code: "user.password_policy_violation",
      violations: { max_length: 72 },
    });

    const result = await passwordMaximumStep.run(aDeployOf({ min_length: 12, max_length: 200 }));

    expect(result).toEqual({
      warnings: [
        ".zitadel/policies/password.json: config.max_length is 200, but this project takes passwords of at most 72 characters because of its password hashing method. Longer passwords are refused.",
      ],
    });
    expect(asked).toHaveLength(1);
    expect(asked[0]?.body).toEqual({
      policy: "password",
      config: { max_length: 200 },
      input: { password: "a".repeat(200) },
    });
  });

  it("says nothing when the project takes the policy's maximum", async ({ server }) => {
    answering(server, "evaluatePolicy", { allowed: true });

    const result = await passwordMaximumStep.run(aDeployOf({ max_length: 200 }));

    expect(result).toBeUndefined();
  });

  it("asks nothing when the policy sets no maximum", async ({ server }) => {
    const asked = answering(server, "evaluatePolicy", { allowed: true });

    const result = await passwordMaximumStep.run(aDeployOf({ min_length: 12 }));

    expect(result).toBeUndefined();
    expect(asked).toEqual([]);
  });

  it("does not stop the deploy when the server cannot answer", async ({ server }) => {
    answering(server, "evaluatePolicy", refusal(403, "auth.forbidden"));

    const result = await passwordMaximumStep.run(aDeployOf({ max_length: 200 }));

    expect(result).toBeUndefined();
  });
});

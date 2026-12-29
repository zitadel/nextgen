import { PublishError, type PublishReason } from "@/lib/publish/errors";
import type { Step, StepContext, StepResult } from "@/lib/publish/pipeline";
import { type Issue, type RuleId, UserSchema } from "@/lib/zitadel";

import { validateApplications } from "./application-checks";
import { brandingAssetWarnings } from "./asset-probe";
import { validateConnections } from "./idp-checks";

/**
 * The only rule whose advice depends on which connections the project already
 * has, and so is left out when they cannot be listed.
 */
export const DEPLOYED_DEPENDENT_RULE: RuleId = "sso/subject-claim-unstable";

/**
 * Validate the configuration the way the server does before it builds the
 * release, so a misconfiguration fails here with the file named rather than as
 * a bulk `rel.invalid` from the server.
 *
 * Every rule about the files lives in the configuration library and runs in one
 * pass: each file's contract, the variables the environment must hold, and how
 * the files agree. What stays here needs the server: the variables a connection
 * or a declared client names, and whether a branding asset URL serves an image.
 */
export const validateStep: Step = {
  name: "validate",
  runsFor: ["deploy", "preview"],
  async run(ctx: StepContext): Promise<StepResult> {
    const found = ctx.config.validate({ store: ctx.store, environment: ctx.env });
    // Without the connections the project has, the advice would be given for
    // every one of them, deployed ones included, which could not follow it.
    const issues = found.filter((issue) => {
      return !(ctx.deployedUnknown === true && issue.rule === DEPLOYED_DEPENDENT_RULE);
    });
    // The local findings are refused before the server is asked anything, so
    // a server that cannot be reached never hides them.
    refuseErrors(issues);
    await validateConnections(ctx);
    await validateApplications(ctx);
    const branding = ctx.bundle.branding;
    const brandings = branding === undefined ? [] : [branding];
    const assetWarnings = await brandingAssetWarnings(brandings);
    const warnings = issues
      .filter((issue) => {
        return issue.severity === "warning";
      })
      .map((issue) => {
        return `${issue.file}: ${issue.message}`;
      });
    return { warnings: [...warnings, ...assetWarnings] };
  },
};

/**
 * A finding as `--json` lists it under `details.issues`.
 */
type ReportedFinding = {
  readonly rule: string;
  readonly path: string;
  readonly message: string;
};

/**
 * One finding as `--json` lists it.
 *
 * @param finding - A rule's issue.
 * @returns Its rule, file and message.
 */
function reported(finding: Issue): ReportedFinding {
  return { rule: finding.rule, path: finding.file, message: finding.message };
}

/**
 * Which refusal a set of errors is: a secret written into a file needs
 * publishing, and a key the CLI does not know may come from a newer server.
 *
 * @param errors - The findings that are errors.
 * @returns The reason.
 */
function reasonFor(errors: readonly Issue[]): PublishReason {
  const literal = errors.some((finding) => {
    return finding.rule === "connection/literal-secret";
  });
  const newerKey = errors.some((finding) => {
    return UserSchema.refusesKey(finding);
  });
  if (literal) {
    return newerKey ? "publish-literal-secret-newer-key" : "publish-literal-secret";
  }

  return newerKey ? "publish-validation-failed-newer-key" : "publish-validation-failed";
}

/**
 * Stop the deploy on every error, named in one `E_VALIDATION`, before anything
 * is sent.
 *
 * @param findings - Every finding.
 * @throws {@link PublishError} `E_VALIDATION` when any finding is an error.
 */
function refuseErrors(findings: readonly Issue[]): void {
  const errors = findings.filter((finding) => {
    return finding.severity === "error";
  });
  if (errors.length === 0) {
    return;
  }
  const lines = errors.map((finding) => {
    return `  - ${finding.file}: ${finding.message}`;
  });
  throw new PublishError(
    `Configuration validation failed (${errors.length} ${new Intl.PluralRules("en").select(errors.length) === "one" ? "issue" : "issues"}):\n${lines.join("\n")}`,
    {
      code: "E_VALIDATION",
      reason: reasonFor(errors),
      details: {
        issues: errors.map(reported),
      },
    },
  );
}

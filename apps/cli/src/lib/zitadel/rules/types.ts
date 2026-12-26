/**
 * What the rules find, and what they need beyond the files.
 */

import type { ConfigStore } from "@/lib/zitadel/storage/types";

/**
 * Every severity a finding can have: an error stops a deploy, a warning does not.
 */
const SEVERITIES = ["error", "warning"] as const;

/**
 * How serious a finding is.
 */
export type Severity = (typeof SEVERITIES)[number];

/**
 * What some rules need beyond the files, and are skipped without.
 */
export type ValidationContext = {
  /**
   * Where branding's `$file` references are read from.
   */
  readonly store?: ConfigStore | undefined;

  /**
   * The environment a deploy runs in, which `${VAR}` references must resolve
   * against.
   */
  readonly environment?: { readonly [name: string]: string | undefined } | undefined;
};

/**
 * Every rule this library makes.
 */
const RULE_IDS = [
  "retired/login-flows",
  "schema/sign-up-field",
  "contract/schema",
  "contract/connection",
  "contract/policy",
  "contract/branding",
  "contract/application",
  "application/duplicate-slug",
  "application/duplicate-client-id",
  "application/shared-variable",
  "contract/oauth",
  "connection/literal-secret",
  "connection/endpoints",
  "branding/legacy-template-key",
  "branding/template-file",
  "branding/template",
  "environment/missing-variable",
  "sso/duplicate-slug",
  "sso/shared-variable",
  "sso/duplicate-provider",
  "sso/connection-resolves",
  "sso/empty-claim-mapping",
  "sso/unknown-connection-field",
  "sso/unmapped-verification-key",
  "sso/claim-needs-scope",
  "sso/verification-source-not-boolean",
  "sso/claim-name-whitespace",
  "sso/subject-claim-unstable",
  "sso/claim-type-mismatch",
  "sso/orphaned-mapping-target",
  "sso/orphaned-verification-key",
  "sso/inert-connection",
  "sso/unreferenced-typo-guard",
  "sso/missing-mapping-target",
  "sso/empty-verified-claims",
  "sso/impossible-auto-creation-data",
  "sso/impossible-auto-creation-verification",
] as const;

/**
 * One rule's id.
 */
export type RuleId = (typeof RULE_IDS)[number];

/**
 * A finding: what is wrong, where, and what to change.
 *
 * @remarks
 * The shape is what `--json` reports, so it keeps its optional keys.
 */
export type Issue = {
  /**
   * Whether the finding stops a deploy.
   */
  readonly severity: Severity;

  /**
   * The rule that found it.
   */
  readonly rule: RuleId;

  /**
   * The project-relative path of the file it is in.
   */
  readonly file: string;

  /**
   * The connection slug it is about, when it is about one.
   */
  readonly slug?: string;

  /**
   * What is wrong, and what to change.
   */
  readonly message: string;
};

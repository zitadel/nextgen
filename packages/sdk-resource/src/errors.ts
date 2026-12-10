/**
 * The errors `@zitadel/sdk-resource` throws, so a server can tell a caller who is not let in from
 * a call that Zitadel's rules refused or that waits for a person.
 *
 * @packageDocumentation
 */

/**
 * Thrown by {@link ZitadelResource.verify} when a request carries no access token Zitadel issued
 * for this API.
 *
 * Answer it with {@link ZitadelResource.unauthorized}, which tells the client where to get a
 * token. The message says what was wrong for logs; never show it to the caller, who learns nothing
 * from it that the `401` does not say.
 *
 * @example
 * ```ts
 * import { ZitadelUnauthorized } from "@zitadel/sdk-resource";
 *
 * try {
 *   const caller = await zitadel.verify(request);
 * } catch (error) {
 *   if (error instanceof ZitadelUnauthorized) {
 *     return zitadel.unauthorized();
 *   }
 *   throw error;
 * }
 * ```
 */
export class ZitadelUnauthorized extends Error {
  /**
   * Always `"ZitadelUnauthorized"`, so the error keeps its name in logs and across bundlers.
   */
  override readonly name = "ZitadelUnauthorized";

  /**
   * Whether the request carried a bearer token at all.
   *
   * RFC 6750 answers a request without one with no error code, and one with a token that does not
   * verify with `invalid_token`; {@link ZitadelResource.unauthorized} takes it as `error`.
   */
  readonly presented: boolean;

  /**
   * Creates the error.
   *
   * @param message - What was wrong, for logs.
   * @param presented - Whether the request carried a bearer token.
   */
  constructor(message: string, presented: boolean) {
    super(message);
    this.presented = presented;
  }
}

/**
 * Thrown by {@link ZitadelResource.decided} when the project's rules deny the action.
 *
 * The action did not run. Tell the caller it was refused; the rule's name says by what.
 *
 * @example
 * ```ts
 * import { ZitadelDenied } from "@zitadel/sdk-resource";
 *
 * try {
 *   await zitadel.decided(caller, "refund.create", { amount: 9000 }, refund);
 * } catch (error) {
 *   if (error instanceof ZitadelDenied) {
 *     return Response.json({ error: "denied", rule: error.rule }, { status: 403 });
 *   }
 *   throw error;
 * }
 * ```
 */
export class ZitadelDenied extends Error {
  /**
   * Always `"ZitadelDenied"`, so the error keeps its name in logs and across bundlers.
   */
  override readonly name = "ZitadelDenied";

  /**
   * The id of the decision, as the project's event history records it.
   */
  readonly decisionId: string;

  /**
   * The reason the decision gives, when it gives one.
   */
  readonly reason: string | undefined;

  /**
   * The name of the rule that denied, when a rule did.
   */
  readonly rule: string | undefined;

  /**
   * Creates the error.
   *
   * @param decisionId - The id of the decision.
   * @param reason - The reason the decision gives.
   * @param rule - The name of the rule that denied.
   */
  constructor(decisionId: string, reason?: string, rule?: string) {
    super(`denied${rule ? ` by rule ${rule}` : ""}${reason ? ` (${reason})` : ""}`);
    this.decisionId = decisionId;
    this.reason = reason;
    this.rule = rule;
  }
}

/**
 * Thrown by {@link ZitadelResource.decided} when a person must approve the action first.
 *
 * The action did not run. Send the person to {@link ZitadelApprovalPending.url}, and call
 * `decided` again with {@link ZitadelApprovalPending.decisionId} once they have approved it.
 *
 * @example
 * ```ts
 * import { ZitadelApprovalPending } from "@zitadel/sdk-resource";
 *
 * try {
 *   await zitadel.decided(caller, "refund.create", { amount: 600 }, refund);
 * } catch (error) {
 *   if (error instanceof ZitadelApprovalPending) {
 *     return Response.json({ approve_at: error.url, decision_id: error.decisionId }, { status: 202 });
 *   }
 *   throw error;
 * }
 * ```
 */
export class ZitadelApprovalPending extends Error {
  /**
   * Always `"ZitadelApprovalPending"`, so the error keeps its name in logs and across bundlers.
   */
  override readonly name = "ZitadelApprovalPending";

  /**
   * The id of the decision, which resumes it.
   */
  readonly decisionId: string;

  /**
   * The page on Zitadel where a person approves or declines the action.
   */
  readonly url: string;

  /**
   * Creates the error.
   *
   * @param decisionId - The id of the decision.
   * @param url - The approval page.
   */
  constructor(decisionId: string, url: string) {
    super(`a person must approve this first: ${url}`);
    this.decisionId = decisionId;
    this.url = url;
  }
}

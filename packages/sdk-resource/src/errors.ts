/**
 * The errors `@zitadel/sdk-resource` throws, so a server can tell a caller who is not let in from
 * a call that Zitadel's rules refused or that waits for a person, and a receipt or a webhook
 * delivery that does not verify.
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
   * The decision's receipt, a signed record of the denial that
   * {@link ZitadelResource.verifyReceipt} checks: present when Zitadel denied or the approval was
   * declined or expired, absent when this server refused a decision of another caller.
   */
  readonly receipt: string | undefined;

  /**
   * Creates the error.
   *
   * @param decisionId - The id of the decision.
   * @param reason - The reason the decision gives.
   * @param rule - The name of the rule that denied.
   * @param receipt - The decision's receipt.
   */
  constructor(decisionId: string, reason?: string, rule?: string, receipt?: string) {
    super(`denied${rule ? ` by rule ${rule}` : ""}${reason ? ` (${reason})` : ""}`);
    this.decisionId = decisionId;
    this.reason = reason;
    this.rule = rule;
    this.receipt = receipt;
  }
}

/**
 * Thrown by {@link ZitadelResource.verifyReceipt} when a receipt is not one Zitadel signed for this
 * API, or not for the context it is checked against.
 *
 * @example
 * ```ts
 * import { ZitadelInvalidReceipt } from "@zitadel/sdk-resource";
 *
 * try {
 *   await zitadel.verifyReceipt(stored.receipt, { context: stored.context });
 * } catch (error) {
 *   if (error instanceof ZitadelInvalidReceipt) {
 *     console.warn("refund ord_42 has no valid receipt", error.message);
 *   }
 * }
 * ```
 */
export class ZitadelInvalidReceipt extends Error {
  /**
   * Always `"ZitadelInvalidReceipt"`, so the error keeps its name in logs and across bundlers.
   */
  override readonly name = "ZitadelInvalidReceipt";
}

/**
 * Thrown by {@link ZitadelResource.decided} when an approver must approve the action first.
 *
 * The action did not run. Someone who approves for the service approves it, never the person it
 * acts for: share {@link ZitadelApprovalPending.url} with an approver, and call `decided` again
 * with {@link ZitadelApprovalPending.decisionId} once it is approved.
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
   * The page on Zitadel where an approver approves or declines the action.
   */
  readonly url: string;

  /**
   * What waits, in the words a person approves it in: the action, its context, the rule that
   * asked and how many approvals it needs. Empty when only the decision id and URL are known.
   */
  readonly approval: ZitadelApprovalDetails;

  /**
   * Creates the error.
   *
   * @param decisionId - The id of the decision.
   * @param url - The approval page.
   * @param approval - What waits for the approval.
   */
  constructor(decisionId: string, url: string, approval: ZitadelApprovalDetails = {}) {
    super(`an approver must approve this first: ${url}`);
    this.decisionId = decisionId;
    this.url = url;
    this.approval = approval;
  }
}

/**
 * What a decision that asked waits for, as {@link ZitadelApprovalPending.approval} carries it.
 *
 * @example
 * ```ts
 * const details: ZitadelApprovalDetails = {
 *   action: "refund.create",
 *   context: { amount: 600, currency: "USD" },
 *   rule: "medium",
 *   required: 1,
 *   given: 0,
 * };
 * ```
 */
export interface ZitadelApprovalDetails {
  /**
   * The action that waits.
   */
  readonly action?: string;
  /**
   * The facts the rules read, which the approver sees.
   */
  readonly context?: Readonly<Record<string, string | number | boolean>>;
  /**
   * The rule that asked.
   */
  readonly rule?: string;
  /**
   * How many people must approve.
   */
  readonly required?: number;
  /**
   * How many have approved so far.
   */
  readonly given?: number;
  /**
   * When the approval runs out, as an RFC 3339 time.
   */
  readonly expiresAt?: string;
}

/**
 * Thrown by {@link ZitadelResource.verifyEvents} when a webhook delivery is not signed with the
 * destination's secret, or was signed too long ago. Answer it with `401`, and act on nothing in
 * it.
 *
 * @example
 * ```ts
 * import { ZitadelInvalidSignature } from "@zitadel/sdk-resource";
 *
 * try {
 *   const events = await zitadel.verifyEvents(request, { secret });
 * } catch (error) {
 *   if (error instanceof ZitadelInvalidSignature) {
 *     return new Response(null, { status: 401 });
 *   }
 *   throw error;
 * }
 * ```
 */
export class ZitadelInvalidSignature extends Error {
  /**
   * Always `"ZitadelInvalidSignature"`, so the error keeps its name in logs and across bundlers.
   */
  override readonly name = "ZitadelInvalidSignature";
}

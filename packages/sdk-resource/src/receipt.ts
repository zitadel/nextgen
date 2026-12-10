/**
 * Decision receipts: the signed record of what Zitadel answered, which an API stores with what it
 * did and an auditor checks without calling Zitadel.
 *
 * @packageDocumentation
 */

import type { ZitadelActor } from "./resource";

/**
 * A decision's receipt, as {@link ZitadelResource.verifyReceipt} reads it once it verified.
 *
 * It records the answer, not a permission: it has no expiry and lets no one in.
 *
 * @example
 * ```ts
 * const receipt: ZitadelReceipt = await zitadel.verifyReceipt(stored.receipt, { context });
 * console.log(`${receipt.action} ${receipt.decision} by rule ${receipt.rule}`);
 * ```
 */
export interface ZitadelReceipt {
  /**
   * The decision's id (`jti`), as the project's event history records it.
   */
  readonly decisionId: string;
  /**
   * The project's issuer that signed it (`iss`).
   */
  readonly issuer: string;
  /**
   * The API it was decided for (`aud`), its identifier.
   */
  readonly api: string;
  /**
   * The action's name.
   */
  readonly action: string;
  /**
   * The answer it records: `allow`, or `deny` for a denial and for an approval that was declined
   * or expired.
   */
  readonly decision: "allow" | "deny";
  /**
   * Why: `rule` when a rule matched, `scope`, `delegation` or `no_rule` otherwise.
   */
  readonly reason: string;
  /**
   * The rule that matched, when one did.
   */
  readonly rule?: string;
  /**
   * Who called.
   */
  readonly caller: {
    /**
     * The user acted for; absent for a client acting as itself.
     */
    readonly userId?: string;
    /**
     * The client that called.
     */
    readonly clientId: string;
    /**
     * Who acts for the user, as the token's `act` named it.
     */
    readonly act?: ZitadelActor;
    /**
     * The delegation the token was issued under.
     */
    readonly delegationId?: string;
  };
  /**
   * The resource the action is on, when the call named one.
   */
  readonly resource?: string;
  /**
   * The SHA-256 of the context as RFC 8785 canonical JSON, base64url: the context itself never
   * travels in the receipt.
   */
  readonly contextSha256: string;
  /**
   * The approvers' answers, in the order they were given; empty when none was asked.
   */
  readonly approvals: readonly {
    /**
     * The approver.
     */
    readonly approverId: string;
    /**
     * `approve` or `decline`.
     */
    readonly answer: string;
    /**
     * How the approver signed in to answer: `passkey` or `sso`.
     */
    readonly method: string;
    /**
     * When.
     */
    readonly answeredAt: Date;
  }[];
  /**
   * When the decision was answered (`iat`).
   */
  readonly issuedAt: Date;
  /**
   * For an `allow`, until when the action could run.
   */
  readonly validUntil?: Date;
}

/**
 * The options of {@link ZitadelResource.verifyReceipt}.
 *
 * @example
 * ```ts
 * const options: ZitadelVerifyReceiptOptions = { context: { amount: 600, order_id: "ord_42" } };
 * ```
 */
export interface ZitadelVerifyReceiptOptions {
  /**
   * The context the decision was asked with. When given, the receipt must record its hash, so it
   * proves what was decided and not only that something was.
   */
  readonly context?: Readonly<Record<string, unknown>>;
}

/**
 * Writes a value as RFC 8785 canonical JSON: object keys sorted by their UTF-16 code units, no
 * whitespace, strings and numbers as ECMAScript's `JSON.stringify` writes them.
 *
 * @param value - The value.
 * @returns The canonical JSON.
 */
function canonicalJson(value: unknown): string {
  if (value === null || typeof value === "boolean" || typeof value === "string") {
    return JSON.stringify(value);
  }
  if (typeof value === "number") {
    if (!Number.isFinite(value)) {
      throw new TypeError("[zitadel] a context holds no NaN or Infinity");
    }
    return JSON.stringify(value);
  }
  if (Array.isArray(value)) {
    return `[${value.map(canonicalJson).join(",")}]`;
  }
  if (typeof value === "object") {
    const object = value as Record<string, unknown>;
    const members = Object.keys(object)
      .filter((key) => object[key] !== undefined)
      .sort()
      .map((key) => `${JSON.stringify(key)}:${canonicalJson(object[key])}`);
    return `{${members.join(",")}}`;
  }
  throw new TypeError(`[zitadel] a context holds no ${typeof value}`);
}

/**
 * The hash a receipt records of a context: SHA-256 of its RFC 8785 canonical JSON, base64url
 * without padding, as Zitadel computes it.
 *
 * @param context - The context.
 * @returns The hash.
 */
export async function contextSha256(context: Readonly<Record<string, unknown>>): Promise<string> {
  const digest = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(canonicalJson(context)),
  );
  return btoa(String.fromCharCode(...new Uint8Array(digest)))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
}

/**
 * A time in seconds since the epoch, as a `Date`.
 *
 * @param seconds - The time.
 * @returns The date.
 */
const fromSeconds = (seconds: unknown): Date => new Date(Number(seconds) * 1000);

/**
 * Reads a verified receipt's claims.
 *
 * @param claims - The claims.
 * @returns The receipt, or `undefined` when a claim it must have is missing.
 */
export function receiptOf(claims: Record<string, unknown>): ZitadelReceipt | undefined {
  const { iss, aud, jti, action, decision, reason, context_sha256: hash, iat } = claims;
  const caller = claims.caller as Record<string, unknown> | undefined;
  const api = Array.isArray(aud) ? aud[0] : aud;
  if (
    typeof iss !== "string" ||
    typeof api !== "string" ||
    typeof jti !== "string" ||
    typeof action !== "string" ||
    (decision !== "allow" && decision !== "deny") ||
    typeof reason !== "string" ||
    typeof hash !== "string" ||
    typeof iat !== "number" ||
    typeof caller?.client_id !== "string"
  ) {
    return undefined;
  }
  const approvals = Array.isArray(claims.approvals)
    ? (claims.approvals as Record<string, unknown>[])
    : [];
  return {
    decisionId: jti,
    issuer: iss,
    api,
    action,
    decision,
    reason,
    ...(typeof claims.rule === "string" && claims.rule ? { rule: claims.rule } : {}),
    caller: {
      ...(typeof caller.user_id === "string" && caller.user_id ? { userId: caller.user_id } : {}),
      clientId: caller.client_id,
      ...(caller.act !== null && typeof caller.act === "object"
        ? { act: caller.act as ZitadelActor }
        : {}),
      ...(typeof caller.delegation_id === "string" && caller.delegation_id
        ? { delegationId: caller.delegation_id }
        : {}),
    },
    ...(typeof claims.resource === "string" && claims.resource
      ? { resource: claims.resource }
      : {}),
    contextSha256: hash,
    approvals: approvals.map((approval) => ({
      approverId: String(approval.approver_id),
      answer: String(approval.answer),
      method: String(approval.method),
      answeredAt: fromSeconds(approval.answered_at),
    })),
    issuedAt: fromSeconds(iat),
    ...(typeof claims.valid_until === "number"
      ? { validUntil: fromSeconds(claims.valid_until) }
      : {}),
  };
}

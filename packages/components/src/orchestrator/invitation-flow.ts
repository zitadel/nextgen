/**
 * Invite redeem choreography for `<zitadel-login>`: keep the stored token in
 * step with the served flow, then auto-submit once when redeem is due.
 *
 * Token capture (fragment → storage) lives in {@link ./capture-invitation-token.ts}
 * and {@link ./invitation-token.ts}. This module owns sync + redeem only.
 */

import type { CreateFlow201 } from "@zitadel/api/generated/model";

import {
  clearLoginInvitationToken,
  INVITATION_FIELD,
  readLoginInvitationToken,
} from "./invitation-token.js";

/** Outcome of aligning stored invite state with a freshly served step. */
export type InvitationSyncResult = {
  /**
   * Token to place on the invitation field before redeem, or `undefined`
   * when sync cleared storage / there is nothing to redeem.
   */
  token?: string;
};

/**
 * Keeps the stored invite redeem token in step with the flow: forgets it when
 * the invite finishes, leaves `purpose=invite`, or the redeem is refused
 * permanently; otherwise returns the token when the step still collects it.
 *
 * Does not mutate form values — redeem owns seeding the field once.
 */
export function syncInvitationToken(
  wire: CreateFlow201,
  purposeFallback: string,
): InvitationSyncResult {
  const purpose = wire.step.purpose ?? purposeFallback;
  const hasInvitationField = (wire.step.fields ?? []).some(
    (field) => field.name === INVITATION_FIELD,
  );
  if (
    purpose !== "invite" ||
    wire.step.complete ||
    wire.step.error === "error.invalid_invitation"
  ) {
    clearLoginInvitationToken();
    return {};
  }
  // Redeem succeeded: the next step no longer collects the token.
  if (!hasInvitationField) {
    clearLoginInvitationToken();
    return {};
  }
  const token = readLoginInvitationToken();
  if (!token) return {};
  return { token };
}

/** Inputs the redeem helper needs from the orchestrator. */
export type InvitationRedeemHost = {
  preview: string;
  loading: boolean;
  alreadySubmitted: boolean;
  response: CreateFlow201 | null | undefined;
  purpose: string;
  findPrimaryAction: () => string | null;
  applyInvitationField: (token: string) => void;
  /**
   * Marks the one-shot redeem as claimed before `submit` is awaited, so a
   * re-entrant hydrate cannot start a second redeem while the first is in
   * flight.
   */
  claimSubmission: () => void;
  submit: (action: string) => Promise<void>;
};

/**
 * When `purpose=invite` and a stored token exists on a step that collects
 * `x-auth-methods#invitation`, seeds that field and submits the primary
 * action once so the visitor lands on the password (or passkey) step without
 * pasting the token.
 *
 * Returns whether a redeem was started. Callers pass `alreadySubmitted` and
 * implement `claimSubmission` for the one-shot flag. Sync must have run first;
 * this function re-reads storage and does not double-seed via sync.
 */
export async function maybeAutoRedeemInvitation(host: InvitationRedeemHost): Promise<boolean> {
  if (host.preview || host.loading || host.alreadySubmitted || !host.response) {
    return false;
  }
  const step = host.response.step;
  const purpose = step.purpose ?? host.purpose;
  if (purpose !== "invite") return false;
  if (!(step.fields ?? []).some((field) => field.name === INVITATION_FIELD)) return false;
  const token = readLoginInvitationToken();
  if (!token) return false;
  host.applyInvitationField(token);
  const primary =
    step.actions?.find((action) => action.primary)?.name ?? host.findPrimaryAction() ?? "submit";
  host.claimSubmission();
  await host.submit(primary);
  return true;
}

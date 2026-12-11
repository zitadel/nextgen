/**
 * The user-activation invitation token, between the invite link and the
 * redeem submit (`purpose=invite`).
 *
 * The link is `{login}?purpose=invite#token=…`. A fragment is never sent to a
 * server, but it sits in the address bar, where a script that reports the
 * page's URL would read it. So the token moves into `sessionStorage` and the
 * fragment is dropped before the flow starts (`capture-invitation-token.ts`,
 * imported with `<zitadel-login>`), and the orchestrator fills
 * `x-auth-methods#invitation` from there. `?purpose=invite` stays in the
 * query so the host page can still pass that purpose into the widget.
 *
 * `sessionStorage` lasts for the tab. When storage is blocked or full, an
 * in-memory fallback keeps the token for this document instead. The token is
 * cleared when the invite flow completes, leaves `purpose=invite`, or the
 * redeem is refused permanently (`error.invalid_invitation`). Reopening the
 * link stores it again.
 */

/** Wire field the invite redeem step collects. */
export const INVITATION_FIELD = "x-auth-methods#invitation";

const STORAGE_KEY = "zitadel.login.invitation_token";

/**
 * Same-document fallback when `sessionStorage` throws. Prefer this over a
 * stale stored value so a failed overwrite cannot redeem an older token.
 */
let memoryToken: string | undefined;

export type CaptureLoginInvitationOptions = {
  /**
   * A full navigation is about to follow this capture (hash-change reload).
   * When storage is unavailable the fragment must stay so the next document
   * can re-seed {@link memoryToken}; stripping it would drop the invite.
   */
  reloadFollows?: boolean;
};

/**
 * Moves the token from the fragment into storage and drops the fragment, on
 * an invite login URL only. `?purpose=invite` and anything else in the search
 * stay. Says whether there was a token to move.
 */
export function captureLoginInvitationToken(
  location: Pick<Location, "pathname" | "search" | "hash"> = window.location,
  history: Pick<History, "replaceState" | "state"> = window.history,
  options: CaptureLoginInvitationOptions = {},
): boolean {
  const purpose = new URLSearchParams(location.search).get("purpose");
  if (purpose !== "invite") return false;
  const token = new URLSearchParams(location.hash.replace(/^#/, "")).get("token");
  if (!token) return false;
  memoryToken = token;
  let durable = false;
  try {
    window.sessionStorage.setItem(STORAGE_KEY, token);
    durable = true;
  } catch {
    // Blocked or full: keep the token in memory for this document.
  }
  // Keep the fragment when a reload will follow and storage failed — the new
  // document re-runs capture and re-seeds the memory fallback from the hash.
  if (durable || !options.reloadFollows) {
    history.replaceState(history.state, "", `${location.pathname}${location.search}`);
  }
  return true;
}

/** The stored token, if an invite link left one. */
export function readLoginInvitationToken(): string | undefined {
  if (memoryToken !== undefined) return memoryToken;
  try {
    return window.sessionStorage.getItem(STORAGE_KEY) ?? undefined;
  } catch {
    return undefined;
  }
}

/** Forgets the token: the invite finished, left, or was refused. */
export function clearLoginInvitationToken(): void {
  memoryToken = undefined;
  try {
    window.sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Nothing was stored where nothing can be.
  }
}

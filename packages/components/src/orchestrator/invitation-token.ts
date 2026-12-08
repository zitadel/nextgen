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
 * `sessionStorage` lasts for the tab. It is cleared when the invite flow
 * completes, leaves `purpose=invite`, or the redeem is refused permanently
 * (`error.invalid_invitation`). Reopening the link stores it again.
 */

/** Wire field the invite redeem step collects. */
export const INVITATION_FIELD = "x-auth-methods#invitation";

const STORAGE_KEY = "zitadel.login.invitation_token";

/**
 * Moves the token from the fragment into storage and drops the fragment, on
 * an invite login URL only. `?purpose=invite` and anything else in the search
 * stay. Says whether there was a token to move.
 */
export function captureLoginInvitationToken(
  location: Pick<Location, "pathname" | "search" | "hash"> = window.location,
  history: Pick<History, "replaceState" | "state"> = window.history,
): boolean {
  const purpose = new URLSearchParams(location.search).get("purpose");
  if (purpose !== "invite") return false;
  const token = new URLSearchParams(location.hash.replace(/^#/, "")).get("token");
  if (!token) return false;
  try {
    window.sessionStorage.setItem(STORAGE_KEY, token);
  } catch {
    // No storage (blocked, or full): the flow has no token to redeem. The
    // fragment is still dropped so it does not linger in the address bar.
  }
  history.replaceState(history.state, "", `${location.pathname}${location.search}`);
  return true;
}

/** The stored token, if an invite link left one. */
export function readLoginInvitationToken(): string | undefined {
  try {
    return window.sessionStorage.getItem(STORAGE_KEY) ?? undefined;
  } catch {
    return undefined;
  }
}

/** Forgets the token: the invite finished, left, or was refused. */
export function clearLoginInvitationToken(): void {
  try {
    window.sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Nothing was stored where nothing can be.
  }
}

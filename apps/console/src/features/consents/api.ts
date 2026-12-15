import { TknPatOwnerNotPlatformError } from "@zitadel/api/generated/errors";
import { HttpNotFoundError } from "@zitadel/api/runtime/fetch";

import { api } from "@/api/zitadel";
import { consoleSessionProject } from "@/auth/session";
import { MAX_PAGE_SIZE, readAllPages } from "@/lib/paging";
import type { Consent, ConnectedApp, PersonalAccessToken } from "./model";

/**
 * The signed-in person's consents, the last answered first, read with the
 * session alone (`GET /users/me/consents`): no grant needed.
 */
export function fetchMyConsents(): Promise<Consent[]> {
  return readAllPages(async (pageToken) => {
    const page = await api.listMyConsents({
      limit: MAX_PAGE_SIZE,
      page_token: pageToken,
      ...consoleSessionProject(),
    });
    return { items: page.consents, next: page.next_page_token };
  });
}

/**
 * The signed-in person's personal access tokens, newest first
 * (`GET /users/me/personal_access_tokens`). Only a person homed in the
 * platform project holds any; anyone else is answered
 * `tkn.pat_owner_not_platform`, which reads as none.
 */
export async function fetchMyPersonalAccessTokens(): Promise<PersonalAccessToken[]> {
  try {
    return await readAllPages(async (pageToken) => {
      const page = await api.listMyPersonalAccessTokens({
        limit: MAX_PAGE_SIZE,
        page_token: pageToken,
      });
      return { items: page.personal_access_tokens, next: page.next_page_token };
    });
  } catch (cause) {
    if (cause instanceof TknPatOwnerNotPlatformError) return [];
    throw cause;
  }
}

/**
 * Revokes an app: each personal access token it created
 * (`DELETE /users/me/personal_access_tokens/{id}`), then each of its consents
 * (`DELETE /users/me/consents/{id}`), the first of which ends every refresh
 * token the client holds for the person. An access token the client already
 * holds lasts until it expires, within minutes.
 *
 * Tokens go first: should a call fail, the app keeps a consent and stays
 * listed, so Revoke can be tried again. One already gone (404) counts as
 * revoked.
 */
export async function revokeConnectedApp(app: ConnectedApp): Promise<void> {
  for (const token of app.tokens ?? []) {
    await goneIsDone(api.revokeMyPersonalAccessToken(token.id));
  }
  for (const consent of app.consents) {
    await goneIsDone(api.revokeMyConsent(consent.id, consoleSessionProject()));
  }
}

/**
 * Disconnects every app at once (`DELETE /users/me/consents`): every consent
 * ends, and every refresh token any client holds for the person, the
 * project's own apps that never asked for consent included. Personal access
 * tokens stay.
 */
export async function revokeAllConnectedApps(): Promise<void> {
  await api.revokeMyConsents(consoleSessionProject());
}

async function goneIsDone(call: Promise<void>): Promise<void> {
  try {
    await call;
  } catch (cause) {
    if (cause instanceof HttpNotFoundError) return;
    throw cause;
  }
}

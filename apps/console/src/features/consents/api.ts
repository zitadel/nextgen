import { api } from "@/api/zitadel";
import { consoleSessionProject } from "@/auth/session";
import { MAX_PAGE_SIZE, readAllPages } from "@/lib/paging";
import type { Consent } from "./model";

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
 * Revokes one of the person's consents (`DELETE /users/me/consents/{id}`),
 * which ends every refresh token its client holds for them. An access token
 * the client already holds lasts until it expires, within minutes.
 */
export async function revokeMyConsent(consentId: string): Promise<void> {
  await api.revokeMyConsent(consentId, consoleSessionProject());
}

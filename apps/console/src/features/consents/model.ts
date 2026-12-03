import type { ListMyConsents200ConsentsItem } from "@zitadel/api/generated/model";

/**
 * What the signed-in person allowed a client to do with an API, as
 * `GET /users/me/consents` lists it: one per client and API.
 */
export type Consent = ListMyConsents200ConsentsItem;

/**
 * How a connected app is named. A client that presents a client ID metadata
 * document is identified by that document's URL, and its host is what the
 * consent screen showed the person (ADR 082 §9); any other client by its
 * client ID, shown as it is.
 */
export function clientLabel(clientId: string): { name: string; url: boolean } {
  try {
    const url = new URL(clientId);
    if (url.protocol === "https:" || url.protocol === "http:") {
      return { name: url.host, url: true };
    }
  } catch {
    // Not a URL: a client ID.
  }
  return { name: clientId, url: false };
}

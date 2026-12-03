import type {
  ListMyConsents200ConsentsItem,
  ListMyPersonalAccessTokens200PersonalAccessTokensItem,
} from "@zitadel/api/generated/model";

/**
 * What the signed-in person allowed a client to do with an API, as
 * `GET /users/me/consents` lists it: one per client and API.
 */
export type Consent = ListMyConsents200ConsentsItem;

/**
 * A personal access token's record, as `GET /users/me/personal_access_tokens`
 * lists it. `client_id` names the OAuth client that created it, if one did.
 */
export type PersonalAccessToken = ListMyPersonalAccessTokens200PersonalAccessTokensItem;

/**
 * An app the person connected, as one row: every consent its client holds
 * (one per API it asked for), the scopes of all of them, when it was first
 * allowed, and the personal access tokens it created that still work.
 * `tokens` is `undefined` when the person's tokens could not be read.
 */
export type ConnectedApp = {
  clientId: string;
  consents: Consent[];
  scopes: string[];
  allowedAt: string;
  tokens: PersonalAccessToken[] | undefined;
};

/**
 * Groups the person's consents by client, in the order they are listed (the
 * last answered first): revoking an app has to end each of them, or the one
 * left skips the consent screen at its next sign-in.
 */
export function connectedApps(
  consents: Consent[],
  tokens: PersonalAccessToken[] | undefined,
  now: Date = new Date(),
): ConnectedApp[] {
  const apps = new Map<string, ConnectedApp>();
  for (const consent of consents) {
    let app = apps.get(consent.client_id);
    if (!app) {
      app = {
        clientId: consent.client_id,
        consents: [],
        scopes: [],
        allowedAt: consent.created_at,
        tokens: tokens?.filter(
          (token) =>
            token.client_id === consent.client_id && Date.parse(token.expires_at) > now.getTime(),
        ),
      };
      apps.set(consent.client_id, app);
    }
    app.consents.push(consent);
    for (const scope of consent.scopes) {
      if (!app.scopes.includes(scope)) app.scopes.push(scope);
    }
    if (Date.parse(consent.created_at) < Date.parse(app.allowedAt)) {
      app.allowedAt = consent.created_at;
    }
  }
  return [...apps.values()];
}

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

import type { CreateSignIn200ActionsItemOptions } from "@zitadel/api/generated/model";

import { toBase64url } from "../crypto.js";
import type { StoredCredential } from "../lib/authn/index.js";

/**
 * What the browser needs to ask for a passkey the person has.
 *
 * @param credentials - The passkeys of a person who is known. Without any, the
 *   options name none and the browser offers every passkey it has for the page.
 */
export function passkeyOptions(
  credentials: readonly StoredCredential[],
): CreateSignIn200ActionsItemOptions {
  return {
    challenge: "BBBBBBBBBBBBBBBBBBBBBB",
    rpId: "localhost",
    timeout: 60000,
    userVerification: "preferred",
    ...(credentials.length > 0
      ? {
          allowCredentials: credentials.map(({ credentialId, transports }) => ({
            type: "public-key",
            id: credentialId,
            transports,
          })),
        }
      : {}),
  };
}

/**
 * What the browser needs to make a new passkey.
 *
 * The user handle is derived from the email, so it stays the same for one
 * address and the browser's keychain does not mix two people up. A real server
 * uses an opaque id, which never tells the authenticator an address.
 *
 * @param email - Whose passkey it will be.
 * @param userVerification - Whether the device has to check who holds it.
 */
export function newPasskeyOptions(
  email: string,
  userVerification: "preferred" | "required" = "preferred",
): CreateSignIn200ActionsItemOptions {
  return {
    challenge: "AAAAAAAAAAAAAAAAAAAAAA",
    rp: { name: "Mock RP", id: "localhost" },
    user: { id: toBase64url(new TextEncoder().encode(email)), name: email, displayName: email },
    pubKeyCredParams: [
      { type: "public-key", alg: -7 },
      { type: "public-key", alg: -257 },
    ],
    timeout: 60000,
    attestation: "none",
    authenticatorSelection: { residentKey: "required", userVerification },
  };
}

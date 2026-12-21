import { cdp } from "vitest/browser";
import { describe, expect, it } from "vitest";

import { base64UrlToBuffer, bufferToBase64Url } from "./base64url.js";
import {
  createPasskeyCredential,
  getPasskeyCredential,
  serializePasskeyCredential,
} from "./webauthn.js";

/**
 * Real-browser checks of the passkey helpers. They need a browser, because only a browser builds
 * the credentials; a virtual authenticator, which the browser's DevTools protocol adds, answers the
 * requests in place of a security key.
 */

/**
 * The base64url form of a text, as the server sends the challenges and user IDs.
 *
 * @param text - The text to encode.
 * @returns The encoded text.
 */
function encode(text: string): string {
  return bufferToBase64Url(new TextEncoder().encode(text).buffer as ArrayBuffer);
}

/**
 * Adds a virtual authenticator, which resident keys and user verification are on, to the page.
 *
 * @returns The ID of the authenticator and a way to remove it.
 */
async function addAuthenticator(): Promise<{ readonly id: string; remove(): Promise<void> }> {
  const session = cdp();
  await session.send("WebAuthn.enable");
  const { authenticatorId } = await session.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
    },
  });
  return {
    id: authenticatorId,
    remove: async () => {
      await session.send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
    },
  };
}

describe("passkey helpers", () => {
  it("creates a passkey and serializes its registration", async () => {
    const authenticator = await addAuthenticator();
    try {
      const credential = await createPasskeyCredential({
        challenge: encode("register"),
        rp: { name: "Test", id: location.hostname },
        user: { id: encode("user_test"), name: "alice@acme.com", displayName: "Alice" },
        pubKeyCredParams: [{ type: "public-key", alg: -7 }],
      });

      const proof = serializePasskeyCredential(credential as PublicKeyCredential);

      expect(proof.id).toBe((credential as PublicKeyCredential).id);
      expect(proof.type).toBe("public-key");
      expect(proof.response.clientDataJSON).toBeTypeOf("string");
      expect(proof.response.attestationObject).toBeTypeOf("string");
    } finally {
      await authenticator.remove();
    }
  });

  it("gets the passkey it was given and serializes its assertion", async () => {
    const authenticator = await addAuthenticator();
    try {
      const created = (await createPasskeyCredential({
        challenge: encode("register"),
        rp: { name: "Test", id: location.hostname },
        user: { id: encode("user_test"), name: "alice@acme.com", displayName: "Alice" },
        pubKeyCredParams: [{ type: "public-key", alg: -7 }],
      })) as PublicKeyCredential;

      const assertion = await getPasskeyCredential({
        challenge: encode("sign in"),
        rpId: location.hostname,
        allowCredentials: [{ type: "public-key", id: bufferToBase64Url(created.rawId) }],
      });

      const proof = serializePasskeyCredential(assertion as PublicKeyCredential);

      expect(proof.id).toBe(created.id);
      expect(proof.response.authenticatorData).toBeTypeOf("string");
      expect(proof.response.signature).toBeTypeOf("string");
      expect(base64UrlToBuffer(proof.rawId).byteLength).toBeGreaterThan(0);
    } finally {
      await authenticator.remove();
    }
  });
});

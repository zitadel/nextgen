import { afterEach, describe, expect, it } from "vitest";

import {
  createPasskeyCredential,
  serializePasskeyCredential,
} from "../../resources/passkey-ceremony.js";

const BYTES = new Uint8Array([1, 2, 250, 251]).buffer;

const ENCODED = "AQL6-w";

const OPTIONS = {
  challenge: ENCODED,
  rp: { name: "Acme", id: "acme.test" },
  user: { id: ENCODED, name: "ada", displayName: "Ada" },
  pubKeyCredParams: [{ type: "public-key", alg: -7 }],
  excludeCredentials: [{ type: "public-key", id: ENCODED, transports: ["internal"] }],
};

/**
 * Puts a `navigator` on the page that hands every `create()` call to `answer`.
 *
 * @param answer - What `create()` resolves with for the options it got.
 */
function pageCreates(answer: (options: unknown) => unknown): void {
  Reflect.set(globalThis, "navigator", {
    credentials: { create: async (o: unknown) => answer(o) },
  });
}

afterEach(() => {
  Reflect.deleteProperty(globalThis, "navigator");
});

describe("createPasskeyCredential", () => {
  it("decodes the server's base64url fields for the browser", async () => {
    let seen: { publicKey: PublicKeyCredentialCreationOptions } | undefined;
    pageCreates((options) => {
      seen = options as { publicKey: PublicKeyCredentialCreationOptions };
      return null;
    });

    await createPasskeyCredential(OPTIONS);

    expect(new Uint8Array(seen?.publicKey.challenge as ArrayBuffer)).toEqual(new Uint8Array(BYTES));
    expect(seen?.publicKey.rp).toEqual({ name: "Acme", id: "acme.test" });
    expect(seen?.publicKey.attestation).toBe("none");
    expect(seen?.publicKey.excludeCredentials?.[0]?.transports).toEqual(["internal"]);
  });

  it("returns what the browser returned", async () => {
    pageCreates(() => null);

    await expect(createPasskeyCredential(OPTIONS)).resolves.toBeNull();
  });
});

describe("serializePasskeyCredential", () => {
  it("encodes every binary field of a registration as base64url", () => {
    const proof = serializePasskeyCredential({
      id: "cred-1",
      rawId: BYTES,
      authenticatorAttachment: "platform",
      response: { clientDataJSON: BYTES, attestationObject: BYTES },
    } as unknown as PublicKeyCredential);

    expect(proof).toEqual({
      id: "cred-1",
      rawId: ENCODED,
      type: "public-key",
      response: { clientDataJSON: ENCODED, attestationObject: ENCODED },
      authenticatorAttachment: "platform",
    });
  });

  it("encodes the fields of a sign-in answer", () => {
    const proof = serializePasskeyCredential({
      id: "cred-1",
      rawId: BYTES,
      response: {
        clientDataJSON: BYTES,
        authenticatorData: BYTES,
        signature: BYTES,
        userHandle: BYTES,
      },
    } as unknown as PublicKeyCredential);

    expect(proof.response).toEqual({
      clientDataJSON: ENCODED,
      authenticatorData: ENCODED,
      signature: ENCODED,
      userHandle: ENCODED,
    });
  });
});

/**
 * The browser side of a passkey ceremony, without any element: build the browser's options from the
 * server's JSON, run `navigator.credentials.create()` or `get()`, and serialize the answer to the
 * JSON the API takes.
 *
 * The `add()` action of `useMyPasskeys()` uses it, and `src/session.ts` does not export it.
 *
 * @module
 */

/**
 * Encodes an `ArrayBuffer` as base64url, without padding.
 *
 * @param buffer - The bytes.
 * @returns The base64url text.
 */
function bufferToBase64Url(buffer: ArrayBuffer): string {
  const binary = Array.from(new Uint8Array(buffer), (byte) => String.fromCharCode(byte)).join("");
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=/g, "");
}

/**
 * Decodes base64url text to an `ArrayBuffer`.
 *
 * @param base64url - The base64url text, with or without padding.
 * @returns The bytes.
 */
function base64UrlToBuffer(base64url: string): ArrayBuffer {
  const base64 = base64url.replace(/-/g, "+").replace(/_/g, "/");
  const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), "=");
  return Uint8Array.from(atob(padded), (char) => char.charCodeAt(0)).buffer;
}

/**
 * The server's WebAuthn options, as JSON with base64url binary fields.
 *
 * @internal
 */
export type ZitadelPasskeyOptions = Readonly<Record<string, unknown>>;

/**
 * A serialized `PublicKeyCredential`, in the JSON shape of the API's `passkey-proof` schema. Every
 * binary field is base64url, without padding.
 *
 * @internal
 */
export interface ZitadelPasskeyProof {
  /**
   * The credential id.
   */
  id: string;
  /**
   * The credential id as base64url bytes.
   */
  rawId: string;
  /**
   * Always `public-key`.
   */
  type: "public-key";
  /**
   * The authenticator's answer. A registration holds `attestationObject`; a sign-in holds
   * `authenticatorData`, `signature` and, when the authenticator gave one, `userHandle`.
   */
  response: {
    clientDataJSON: string;
    attestationObject?: string;
    authenticatorData?: string;
    signature?: string;
    userHandle?: string;
  };
  /**
   * Whether the authenticator is built into the device or roams, when the browser says.
   */
  authenticatorAttachment?: "platform" | "cross-platform";
}

/**
 * Decodes a list of credential descriptors from the server's base64url form to the browser's.
 *
 * @param descriptors - The server's descriptors, or `undefined` for none.
 * @returns The browser's descriptors.
 */
function decodeCredentialDescriptors(
  descriptors: Array<Record<string, unknown>> | undefined,
): PublicKeyCredentialDescriptor[] {
  if (!descriptors) {
    return [];
  }
  return descriptors.map((descriptor) => {
    return {
      type: descriptor.type as PublicKeyCredentialType,
      id: base64UrlToBuffer(descriptor.id as string),
      transports: descriptor.transports as AuthenticatorTransport[] | undefined,
    };
  });
}

/**
 * Runs the registration ceremony: `navigator.credentials.create()` with the server's options.
 *
 * @param options - The server's creation options, as JSON.
 * @param signal - Aborts the ceremony.
 * @returns The new credential, or `null` when the browser returned none.
 * @throws The browser's `DOMException` when the user dismisses or the ceremony times out.
 *
 * @internal
 */
export async function createPasskeyCredential(
  options: ZitadelPasskeyOptions,
  signal?: AbortSignal,
): Promise<PublicKeyCredential | null> {
  const rp = options.rp as { id?: string; name: string };
  const user = options.user as Record<string, unknown>;
  const pubKeyCredParams = options.pubKeyCredParams as Array<{ type: string; alg: number }>;
  const publicKeyOptions: PublicKeyCredentialCreationOptions = {
    challenge: base64UrlToBuffer(options.challenge as string),
    rp: { name: rp.name, ...(rp.id ? { id: rp.id } : {}) },
    user: {
      id: base64UrlToBuffer(user.id as string),
      name: user.name as string,
      displayName: user.displayName as string,
    },
    pubKeyCredParams: pubKeyCredParams.map((param) => {
      return { type: param.type as PublicKeyCredentialType, alg: param.alg };
    }),
    timeout: options.timeout as number | undefined,
    attestation: (options.attestation as AttestationConveyancePreference) ?? "none",
    authenticatorSelection: options.authenticatorSelection as
      | AuthenticatorSelectionCriteria
      | undefined,
    excludeCredentials: decodeCredentialDescriptors(
      options.excludeCredentials as Array<Record<string, unknown>> | undefined,
    ),
  };
  const result = await navigator.credentials.create({ publicKey: publicKeyOptions, signal });
  return result as PublicKeyCredential | null;
}

/**
 * Serializes a `PublicKeyCredential` to the JSON the API takes. Every `ArrayBuffer` becomes base64url.
 *
 * @param credential - The credential a ceremony returned.
 * @returns The proof to send to the API.
 *
 * @internal
 */
export function serializePasskeyCredential(credential: PublicKeyCredential): ZitadelPasskeyProof {
  const response = credential.response;
  const serialized: ZitadelPasskeyProof = {
    id: credential.id,
    rawId: bufferToBase64Url(credential.rawId),
    type: "public-key",
    response: { clientDataJSON: bufferToBase64Url(response.clientDataJSON) },
  };
  if ("attestationObject" in response) {
    const attestation = response as AuthenticatorAttestationResponse;
    serialized.response.attestationObject = bufferToBase64Url(attestation.attestationObject);
  }
  if ("authenticatorData" in response) {
    const assertion = response as AuthenticatorAssertionResponse;
    serialized.response.authenticatorData = bufferToBase64Url(assertion.authenticatorData);
    serialized.response.signature = bufferToBase64Url(assertion.signature);
    if (assertion.userHandle) {
      serialized.response.userHandle = bufferToBase64Url(assertion.userHandle);
    }
  }
  if (credential.authenticatorAttachment) {
    serialized.authenticatorAttachment = credential.authenticatorAttachment as
      | "platform"
      | "cross-platform";
  }
  return serialized;
}

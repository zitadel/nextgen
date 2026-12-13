/**
 * The two WebAuthn ceremonies and the wire shape of their results, shared by `<zl-passkey>` and
 * the passkeys element `<zitadel-my-passkeys>`. The server sends options with base64url strings
 * where the browser wants `ArrayBuffer`s, and takes the credential back the same way.
 */
import type { ZlPasskeyResultDetail } from "../atoms/zl-passkey.js";

import { base64UrlToBuffer, bufferToBase64Url } from "./base64url.js";

/**
 * Asks the browser to use a passkey (`navigator.credentials.get()`).
 *
 * @param options - The server's `PublicKeyCredentialRequestOptions`.
 * @param signal - Aborts the browser's prompt.
 * @returns The assertion, or `null` when the browser gave none.
 * @throws DOMException when the visitor dismisses the prompt or the ceremony fails.
 */
export async function getPasskeyCredential(
  options: Record<string, unknown>,
  signal?: AbortSignal,
): Promise<PublicKeyCredential | null> {
  const publicKeyOptions: PublicKeyCredentialRequestOptions = {
    challenge: base64UrlToBuffer(options.challenge as string),
    rpId: options.rpId as string | undefined,
    timeout: options.timeout as number | undefined,
    userVerification: options.userVerification as UserVerificationRequirement | undefined,
    allowCredentials: decodeCredentialDescriptors(
      options.allowCredentials as Array<Record<string, unknown>> | undefined,
    ),
  };

  const result = await navigator.credentials.get({
    publicKey: publicKeyOptions,
    signal,
  });

  return result as PublicKeyCredential | null;
}

/**
 * Asks the browser to make a new passkey (`navigator.credentials.create()`).
 *
 * @param options - The server's `PublicKeyCredentialCreationOptions`.
 * @param signal - Aborts the browser's prompt.
 * @returns The new credential, or `null` when the browser gave none.
 * @throws DOMException when the visitor dismisses the prompt or the ceremony fails.
 */
export async function createPasskeyCredential(
  options: Record<string, unknown>,
  signal?: AbortSignal,
): Promise<PublicKeyCredential | null> {
  const rp = options.rp as { id?: string; name: string };
  const user = options.user as Record<string, unknown>;
  const pubKeyCredParams = options.pubKeyCredParams as Array<{
    type: string;
    alg: number;
  }>;

  const publicKeyOptions: PublicKeyCredentialCreationOptions = {
    challenge: base64UrlToBuffer(options.challenge as string),
    rp: { name: rp.name, ...(rp.id ? { id: rp.id } : {}) },
    user: {
      id: base64UrlToBuffer(user.id as string),
      name: user.name as string,
      displayName: user.displayName as string,
    },
    pubKeyCredParams: pubKeyCredParams.map((p) => {
      return {
        type: p.type as PublicKeyCredentialType,
        alg: p.alg,
      };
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

  const result = await navigator.credentials.create({
    publicKey: publicKeyOptions,
    signal,
  });

  return result as PublicKeyCredential | null;
}

/**
 * Serializes a `PublicKeyCredential` to the JSON shape defined in `passkey-proof.yaml`. All
 * `ArrayBuffer` fields are base64url-encoded.
 *
 * @param credential - What a ceremony resolved to.
 * @returns The credential as the API takes it.
 */
export function serializePasskeyCredential(
  credential: PublicKeyCredential,
): ZlPasskeyResultDetail["proof"] {
  const response = credential.response;

  const serialized: ZlPasskeyResultDetail["proof"] = {
    id: credential.id,
    rawId: bufferToBase64Url(credential.rawId),
    type: "public-key",
    response: {
      clientDataJSON: bufferToBase64Url(response.clientDataJSON),
    },
  };

  // Attestation response (registration)
  if ("attestationObject" in response) {
    const attestation = response as AuthenticatorAttestationResponse;
    serialized.response.attestationObject = bufferToBase64Url(attestation.attestationObject);
  }

  // Assertion response (authentication)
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

/**
 * Decodes a list of credential descriptors from the server's base64url format to the browser's
 * `ArrayBuffer` format.
 *
 * @param descriptors - The descriptors of the server's options.
 * @returns The descriptors the browser takes, empty when the server sent none.
 */
function decodeCredentialDescriptors(
  descriptors: Array<Record<string, unknown>> | undefined,
): PublicKeyCredentialDescriptor[] {
  if (!descriptors) {
    return [];
  }
  return descriptors.map((d) => {
    return {
      type: d.type as PublicKeyCredentialType,
      id: base64UrlToBuffer(d.id as string),
      transports: d.transports as AuthenticatorTransport[] | undefined,
    };
  });
}

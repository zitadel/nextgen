import type { URI } from '../../brand.js';

/**
 * Options for the createMyPlatformPasskeyRegistration operation.
 */
export interface CreateMyPlatformPasskeyRegistrationOptions {
  /** Standard browser `Origin` header. The WebAuthn relying-party ID and the allowed origin of the ceremony are derived from it, and it must be an origin of the project. Browsers send it on every `POST`. */
  readonly origin: URI;
}

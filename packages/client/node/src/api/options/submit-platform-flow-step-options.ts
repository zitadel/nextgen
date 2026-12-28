import type { URI } from '../../brand.js';

/**
 * Options for the submitPlatformFlowStep operation.
 */
export interface SubmitPlatformFlowStepOptions {
  /** Standard browser `Origin` header. When a step issues a passkey challenge, the server derives the WebAuthn relying-party ID and the allowed origin from this value. A `return_target` is bound to it as well: it must be on this origin, and the callback route is built under it (see External sign-in above). Browsers send it automatically on the fetch POST; no client action is required. */
  readonly origin?: URI;
}

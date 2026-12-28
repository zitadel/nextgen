/**
 * Options for the createPlatformAuthAttemptHandoff operation.
 */
export interface CreatePlatformAuthAttemptHandoffOptions {
  /** Optional retry key. The server accepts it but does not use it: a retry after a successful handoff answers `409 att.already_handed_off`. Retries carrying the same key within the exchange window return the same handoff token without re-completing the attempt or minting a new token. */
  readonly idempotencyKey?: string;
}

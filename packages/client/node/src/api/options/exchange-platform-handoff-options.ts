/**
 * Options for the exchangePlatformHandoff operation.
 */
export interface ExchangePlatformHandoffOptions {
  /** Optional retry key. The server accepts it but does not use it: a handoff token exchanges once, and a retry with the same key answers `400 sess.invalid_handoff_token`. */
  readonly idempotencyKey?: string;
}

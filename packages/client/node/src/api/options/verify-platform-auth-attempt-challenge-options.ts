/**
 * Options for the verifyPlatformAuthAttemptChallenge operation.
 */
export interface VerifyPlatformAuthAttemptChallengeOptions {
  /** Optional retry key for safe retries of the verification request. If a request with the same key has already been processed, the original response is returned. This prevents the same proof from being processed twice after a network issue or client retry. */
  readonly idempotencyKey?: string;
}

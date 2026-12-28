/**
 * Options for the deleteMyPlatformPasskey operation.
 */
export interface DeleteMyPlatformPasskeyOptions {
  /** The auth attempt on this session that proves the removal with a check of another passkey, with user verification. */
  readonly authAttemptId?: string;
}

/**
 * Unified mock authentication store for the sign-in calls.
 *
 * A real RP splits authentication into two concerns backed by separate
 * database tables: a **user-account table** (does this address exist? is the
 * credential valid?) and a **WebAuthn credential table** (which authenticators
 * has this user enrolled?). `AuthnStore` models both in memory so the mock
 * server can reproduce every error the calls answer and the full passkey
 * enrol-then-login journey without any database or network calls.
 *
 * **User accounts** — a fixed set of "known addresses" that produce
 * deterministic error responses, and the accounts that were listed or created.
 *
 * **WebAuthn credentials** — a mutable store keyed on both user handle and
 * credential ID, matching the two lookup paths the W3C WebAuthn spec
 * mandates. Sign-count is incremented on every `authenticate()` call
 * (spec §7.2 step 17). Credentials outlive the sign-in they were made in,
 * as in a real system; they are
 * wiped when the caller invokes `MockHandle.reset()`.
 *
 * One `AuthnStore` instance is created per `setupMockHandlers()` closure so
 * parallel test suites never share state.
 */

/**
 * Subset of `AuthenticatorTransport` values from the W3C WebAuthn spec.
 *
 * Stored alongside each credential and echoed back in `allowCredentials` so
 * the browser can skip authenticators that are not currently reachable (e.g.
 * hiding a USB security-key entry on a device without USB ports).
 */
export type AuthenticatorTransport = "usb" | "nfc" | "ble" | "smart-card" | "hybrid" | "internal";

/**
 * A single registered WebAuthn credential, mirroring the columns a production
 * RP would persist after successful attestation verification.
 */
export type StoredCredential = {
  /** base64url credential ID as returned by `PublicKeyCredential.id`. */
  readonly credentialId: string;
  /**
   * Opaque user identifier — the email address in this mock.
   */
  readonly userHandle: string;
  /**
   * COSE public key extracted from the attestation object.
   *
   * The mock never verifies assertion signatures, so this is a static
   * placeholder rather than the real encoded key bytes. A real RP would store
   * the output of `AuthenticatorAttestationResponse.getPublicKey()` here.
   */
  readonly publicKey: string;
  /**
   * Signature counter. Starts at `0` on registration; incremented by one on
   * every successful `authenticate()` call.
   *
   * A real RP rejects any assertion whose counter does not exceed this stored
   * value (replay-attack protection, W3C WebAuthn §7.2 step 17).
   */
  signCount: number;
  /**
   * Transport hints for this authenticator, used to populate
   * `PublicKeyCredentialDescriptor.transports` in `allowCredentials` on
   * future challenges.
   *
   * The mock infers these from `authenticatorAttachment` in the proof because
   * `AuthenticatorAttestationResponse.getTransports()` is not included in the
   * serialised proof shape that `<zl-passkey>` emits.
   */
  readonly transports: readonly AuthenticatorTransport[];
  /** ISO 8601 timestamp when the credential was first registered. */
  readonly createdAt: string;
  /**
   * ISO 8601 timestamp of the most recent successful assertion, or `null` if
   * the credential has never been used for authentication.
   */
  lastUsedAt: string | null;
};

/**
 * The relevant fields from the serialised `PublicKeyCredential` that the
 * browser returns after a WebAuthn ceremony and the login sends as `passkey`.
 *
 * This is intentionally narrower than `ZlPasskeyResultDetail["proof"]` —
 * `AuthnStore` only needs the credential ID and attachment hint.
 */
export type PasskeyProof = {
  /**
   * base64url credential ID (`PublicKeyCredential.id`).
   * Absent when the browser returned no credential.
   */
  id?: string;
  /**
   * Whether the authenticator is bound to the device (`"platform"`) or
   * external (`"cross-platform"`).
   *
   * Used to infer transport hints during registration because
   * `getTransports()` is not exposed in the serialised proof.
   */
  authenticatorAttachment?: string;
};

function nowIso(): string {
  return new Date().toISOString();
}

/** An address that has an account, so that a sign-up with it is refused. */
const TAKEN_EMAIL = "exists@example.com";

/** An address whose password is always wrong (Figma `6602:180268`). */
const WRONG_EMAIL = "wrong@example.com";

/** An address whose sign-in ends in a server error (Figma `6594:125237`). */
const SERVER_ERROR_EMAIL = "server@example.com";

/**
 * Unified mock authentication store.
 *
 * Combines user-account error fixtures and WebAuthn credential storage into a
 * single object. See the module-level JSDoc for the full design rationale.
 */
export class AuthnStore {
  readonly #byUser = new Map<string, StoredCredential[]>();
  readonly #byId = new Map<string, StoredCredential>();
  readonly #listed: boolean;
  readonly #seededAccounts: ReadonlySet<string>;
  readonly #accounts: Set<string>;

  /**
   * @param accounts - Emails that already have an account, as
   *   `setupMockHandlers({ accounts })` lists them. `clear()` restores this
   *   list. Without one, everybody who signs in has an account.
   */
  constructor(accounts?: readonly string[]) {
    this.#listed = accounts !== undefined;
    this.#seededAccounts = new Set((accounts ?? []).map((email) => email.toLowerCase()));
    this.#accounts = new Set(this.#seededAccounts);
  }

  /** Record an account the mock just created, so a later sign-in finds it. */
  addAccount(email: string): void {
    this.#accounts.add(email.toLowerCase());
  }

  /**
   * Whether somebody has an account with this email: they were listed or
   * signed up here, enrolled a passkey, or it is the fixture that always has
   * one.
   */
  hasAccount(email: string): boolean {
    const normalized = email.toLowerCase();
    return (
      normalized === TAKEN_EMAIL ||
      this.#accounts.has(normalized) ||
      this.getByUser(email).length > 0
    );
  }

  /**
   * What the server says to a password for this email. Any password is right,
   * so tests type what they like, and only the fixtures and, when the caller
   * listed the accounts there are, an email without one are turned away. As on
   * the server, nothing tells the two apart.
   */
  checkPassword(email: string): "ok" | "refused" | "server_error" {
    const normalized = email.toLowerCase();
    if (normalized === SERVER_ERROR_EMAIL) return "server_error";
    if (normalized === WRONG_EMAIL) return "refused";
    return this.#listed && !this.hasAccount(email) ? "refused" : "ok";
  }

  /**
   * Persist a new WebAuthn credential for `userHandle`.
   *
   * In a real RP this is called after verifying the attestation object and
   * confirming the credential ID is not already registered. The mock stores
   * unconditionally — if `credentialId` already exists for this user, the old
   * entry is replaced in both indexes (no duplicates in `getByUser()` results).
   *
   * @param userHandle   - Opaque user identifier (email in this mock).
   * @param credentialId - base64url credential ID from `PublicKeyCredential.id`.
   * @param transports   - Transport hints; defaults to `["internal"]`.
   * @returns The newly stored credential record.
   */
  register(
    userHandle: string,
    credentialId: string,
    transports: readonly AuthenticatorTransport[] = ["internal"],
  ): StoredCredential {
    const cred: StoredCredential = {
      credentialId,
      userHandle,
      publicKey: "mock-public-key",
      signCount: 0,
      transports,
      createdAt: nowIso(),
      lastUsedAt: null,
    };
    const existing = (this.#byUser.get(userHandle) ?? []).filter(
      (c) => c.credentialId !== credentialId,
    );
    this.#byUser.set(userHandle, [...existing, cred]);
    this.#byId.set(credentialId, cred);
    return cred;
  }

  /**
   * Register a credential directly from the serialised passkey proof that the
   * browser returns after a successful `navigator.credentials.create()`
   * ceremony.
   *
   * Transport hints are inferred from `proof.authenticatorAttachment` because
   * `AuthenticatorAttestationResponse.getTransports()` is not present in the
   * serialised proof shape emitted by `<zl-passkey>`:
   *
   * - `"platform"` (Touch ID, Windows Hello) → `["internal"]`
   * - `"cross-platform"` (USB security key)   → `["usb", "ble", "nfc"]`
   * - absent                                  → `["internal"]` (safe default)
   *
   * The `"hybrid"` transport (synced passkey via phone) is not inferred here
   * because the spec does not distinguish it from `"cross-platform"` via the
   * `authenticatorAttachment` field at registration time. Callers may use
   * `register()` directly and supply `["hybrid"]` if needed.
   *
   * @param userHandle - Opaque user identifier (email in this mock).
   * @param proof      - Serialised proof from the browser ceremony.
   * @returns The newly stored credential, or `null` when `proof.id` is absent.
   */
  registerFromProof(userHandle: string, proof: PasskeyProof): StoredCredential | null {
    if (!proof.id) {
      return null;
    }
    const transports: AuthenticatorTransport[] =
      proof.authenticatorAttachment === "cross-platform" ? ["usb", "ble", "nfc"] : ["internal"];
    return this.register(userHandle, proof.id, transports);
  }

  /**
   * Return all credentials registered for `userHandle`, in registration
   * order.
   *
   * Used to build `allowCredentials` on authentication challenges — supplying
   * the list tells the browser exactly which authenticators to surface, giving
   * the user a tighter, less-confusing picker.
   *
   * @param userHandle - Opaque user identifier (email in this mock).
   * @returns Zero or more credential records; never throws.
   */
  getByUser(userHandle: string): readonly StoredCredential[] {
    return this.#byUser.get(userHandle) ?? [];
  }

  /**
   * Look up a single credential by its base64url ID.
   *
   * @param credentialId - base64url credential ID from `PublicKeyCredential.id`.
   * @returns The matching credential, or `undefined` if not found.
   */
  getById(credentialId: string): StoredCredential | undefined {
    return this.#byId.get(credentialId);
  }

  /**
   * Record a successful assertion for `credentialId`.
   *
   * Increments `signCount` by one (replay-attack protection, W3C WebAuthn
   * §7.2 step 17) and stamps `lastUsedAt` with the current time.
   *
   * Both indexes (`byId` and `byUser`) hold a reference to the same object, so
   * the mutation is visible through either lookup path — no secondary update
   * is required.
   *
   * @param credentialId - base64url credential ID from the assertion.
   * @returns The updated credential record, or `undefined` if the ID is not
   *   registered.
   */
  authenticate(credentialId: string): StoredCredential | undefined {
    const cred = this.#byId.get(credentialId);
    if (!cred) {
      return undefined;
    }
    cred.signCount += 1;
    cred.lastUsedAt = nowIso();
    return cred;
  }

  /**
   * Record authentication from the serialised passkey proof returned by
   * `navigator.credentials.get()`.
   *
   * Extracts `proof.id` and delegates to {@link authenticate}. Returns `null`
   * when the proof carries no ID or the ID is not registered.
   *
   * @param proof - Serialised proof from the browser assertion ceremony.
   * @returns The updated credential record, or `null`.
   */
  authenticateFromProof(proof: PasskeyProof): StoredCredential | null {
    if (!proof.id) {
      return null;
    }
    return this.authenticate(proof.id) ?? null;
  }

  /**
   * Wipe all stored credentials and the accounts created since construction.
   *
   * Invoked by `MockHandle.reset()` so each test suite starts from a clean
   * state. The accounts passed to the constructor stay: they are the caller's
   * setup.
   */
  clear(): void {
    this.#byUser.clear();
    this.#byId.clear();
    this.#accounts.clear();
    for (const email of this.#seededAccounts) this.#accounts.add(email);
  }
}

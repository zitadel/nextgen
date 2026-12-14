import { html, LitElement, nothing } from "lit";
import { customElement, property, state } from "lit/decorators.js";

import { emit } from "../internal/emit.js";
import { parseJsonAttribute } from "../internal/json-attribute.js";
import {
  createPasskeyCredential,
  getPasskeyCredential,
  serializePasskeyCredential,
} from "../internal/webauthn.js";
import type { AtomManifest } from "../manifest.js";

import "./zl-alert.js";
import "./zl-button.js";

/**
 * Detail shape emitted by the `zl-passkey-result` event.
 *
 * Mirrors the `passkey-proof.yaml` schema (serialized PublicKeyCredential)
 * plus the `challenge_id` the orchestrator needs for the submit body.
 */
export type ZlPasskeyResultDetail = {
  challenge_id: string;
  method: string;
  proof: {
    id: string;
    rawId: string;
    type: "public-key";
    response: {
      clientDataJSON: string;
      attestationObject?: string;
      authenticatorData?: string;
      signature?: string;
      userHandle?: string;
    };
    authenticatorAttachment?: "platform" | "cross-platform";
  };
};

/**
 * Detail shape emitted by the `zl-passkey-error` event.
 *
 * `aborted` covers both programmatic aborts and the browser's
 * `NotAllowedError` (user dismissed the prompt — or the ceremony timed
 * out, which browsers report identically). `timed_out` refines that:
 * true when the rejection arrived at/after the server's `options.timeout`,
 * so callers can show timeout copy instead of "cancelled".
 */
export type ZlPasskeyErrorDetail = {
  challenge_id: string;
  error: string;
  aborted: boolean;
  timed_out: boolean;
};

/**
 * Detail shape emitted by the `zl-passkey-started` event, fired when the
 * WebAuthn ceremony actually begins (after the support/options guards).
 */
export type ZlPasskeyStartedDetail = {
  challenge_id: string;
  method: string;
};

/**
 * Slack subtracted from `options.timeout` when classifying a
 * `NotAllowedError` as a timeout: browsers clamp and fire the deadline
 * slightly early, so an exact comparison would label real timeouts as
 * user cancellations.
 */
const TIMEOUT_GRACE_MS = 1000;

/**
 * Atom: `<zl-passkey>` — WebAuthn ceremony handler.
 *
 * It is mounted by the Liquid template when
 * `step.challenge.type === "passkey"`. On mount, it reads the challenge
 * options from attributes, triggers the appropriate `navigator.credentials`
 * ceremony, and emits the result.
 *
 * While the ceremony is in flight it renders a small pending UI (status
 * line + cancel button) into its light DOM — light DOM so the markup the
 * orchestrator renders through `unsafeHTML` stays byte-identical and the
 * step subtree is never rebuilt mid-ceremony (a rebuild would reconnect
 * this atom and restart the ceremony). Set `silent` to suppress the
 * pending UI entirely.
 *
 * The orchestrator listens for `zl-passkey-result` to auto-submit the
 * proof via `challenge_response` on the flow submit body.
 *
 * Two modes:
 * - `ceremony="authenticate"` → `navigator.credentials.get()` (login)
 * - `ceremony="register"` → `navigator.credentials.create()` (registration)
 *
 * The options are passed as a JSON string via the `options` attribute (or
 * as a JS object via the `.options` property). These are the
 * `PublicKeyCredentialRequestOptions` or `PublicKeyCredentialCreationOptions`
 * straight from the server's challenge response.
 *
 * Spec: ADR 011 — Passkey Action Contract
 *
 * @fires {CustomEvent<ZlPasskeyStartedDetail>} zl-passkey-started - The WebAuthn ceremony began.
 * @fires {CustomEvent<ZlPasskeyResultDetail>} zl-passkey-result - The ceremony produced a credential.
 * @fires {CustomEvent<ZlPasskeyErrorDetail>} zl-passkey-error - The ceremony failed; carries the error.
 */
@customElement("zl-passkey")
export class ZlPasskey extends LitElement {
  /**
   * Which WebAuthn ceremony to perform.
   * - `authenticate` → `navigator.credentials.get()` (default, login)
   * - `register` → `navigator.credentials.create()` (passkey enrollment)
   */
  @property() accessor ceremony: "authenticate" | "register" = "authenticate";

  /**
   * Server-side challenge identifier. Echoed back in the result event
   * so the orchestrator can include it in `challenge_response.challenge_id`.
   */
  @property({ attribute: "challenge-id" }) accessor challengeId = "";

  /**
   * WebAuthn options from the server. Accepts either:
   * - A JSON string (via HTML attribute)
   * - A JS object (via property binding)
   *
   * For `ceremony="authenticate"`: `PublicKeyCredentialRequestOptions`
   * For `ceremony="register"`: `PublicKeyCredentialCreationOptions`
   */
  @property({
    attribute: "options",
    converter: {
      fromAttribute(value: string | null) {
        return (parseJsonAttribute(value) ?? null) as Record<string, unknown> | null;
      },
      toAttribute(value: Record<string, unknown> | null) {
        return value ? JSON.stringify(value) : null;
      },
    },
  })
  accessor options: Record<string, unknown> | null = null;

  /**
   * Challenge method echoed back in the result event so the orchestrator
   * can include it in `challenge_response.method`. Defaults to `"passkey"`.
   */
  @property() accessor method = "passkey";

  /**
   * When true, the ceremony is not started automatically on mount.
   * The consumer must call `startCeremony()` manually.
   */
  @property({ type: Boolean }) accessor manual = false;

  /** Status line shown while the ceremony is in flight. Template-owned copy. */
  @property({ attribute: "pending-label" }) accessor pendingLabel = "Waiting for your passkey…";

  /** Label of the cancel button shown while the ceremony is in flight. */
  @property({ attribute: "cancel-label" }) accessor cancelLabel = "Cancel";

  /** Suppresses the built-in pending UI (headless / custom-template use). */
  @property({ type: Boolean }) accessor silent = false;

  /** True from ceremony start until it resolves, rejects, or is aborted. */
  @state() accessor pending = false;

  private abortController: AbortController | null = null;

  /** `Date.now()` at ceremony start, for timeout classification on reject. */
  private startedAt = 0;

  override connectedCallback(): void {
    super.connectedCallback();
    if (!this.manual && this.options) {
      void this.startCeremony();
    }
  }

  override disconnectedCallback(): void {
    this.abort();
    super.disconnectedCallback();
  }

  /**
   * Abort any in-flight WebAuthn ceremony. Called automatically when the
   * component disconnects (step change, page navigation) and by the
   * pending UI's cancel button. Clears `pending` immediately — the
   * ceremony's own `finally` no longer owns it (its controller is gone).
   */
  abort(): void {
    this.abortController?.abort();
    this.abortController = null;
    this.pending = false;
  }

  /**
   * Trigger the WebAuthn ceremony. Resolves when the ceremony completes
   * or rejects on error/abort.
   */
  async startCeremony(): Promise<void> {
    if (!this.options) {
      this.emitError("No WebAuthn options provided.", false);
      return;
    }

    if (!window.PublicKeyCredential) {
      this.emitError("WebAuthn is not supported in this browser.", false);
      return;
    }

    this.abort();
    const controller = new AbortController();
    this.abortController = controller;
    this.pending = true;
    this.startedAt = Date.now();
    this.emitStarted();

    try {
      const ceremony =
        this.ceremony === "register" ? createPasskeyCredential : getPasskeyCredential;
      const credential = await ceremony(this.options, controller.signal);

      if (!credential) {
        this.emitError("No credential returned by the browser.", false);
        return;
      }

      this.emitResult(serializePasskeyCredential(credential));
    } catch (error) {
      const aborted =
        error instanceof DOMException &&
        (error.name === "AbortError" || error.name === "NotAllowedError");
      // Browsers report a ceremony timeout as `NotAllowedError`, identical
      // to a user dismissal. Only elapsed time tells them apart; a
      // programmatic `AbortError` is never a timeout.
      const timeoutMs = typeof this.options?.timeout === "number" ? this.options.timeout : null;
      const timedOut =
        error instanceof DOMException &&
        error.name === "NotAllowedError" &&
        timeoutMs !== null &&
        Date.now() - this.startedAt >= timeoutMs - TIMEOUT_GRACE_MS;

      this.emitError(
        error instanceof Error ? error.message : "WebAuthn ceremony failed.",
        aborted,
        timedOut,
      );
    } finally {
      // A restarted ceremony (manual `startCeremony()` while one is in
      // flight) aborts the old run; its late `finally` must not clear the
      // new run's pending state.
      if (this.abortController === controller) {
        this.pending = false;
      }
    }
  }

  private handleCancelSubmit = (event: Event): void => {
    // The cancel button's `zl-submit` must not reach the orchestrator's
    // shadow-root listener — it would be treated as a step submission.
    event.stopPropagation();
    this.abort();
  };

  override render() {
    if (!this.pending || this.silent) {
      return nothing;
    }
    return html`
      <div class="zl-passkey-pending" data-testid="zitadel-passkey-pending">
        <zl-alert severity="info">${this.pendingLabel}</zl-alert>
        <zl-button
          hierarchy="secondary"
          type="button"
          block
          data-testid="zitadel-passkey-cancel"
          label=${this.cancelLabel}
          @zl-submit=${this.handleCancelSubmit}
        ></zl-button>
      </div>
    `;
  }

  private emitResult(proof: ZlPasskeyResultDetail["proof"]): void {
    const detail: ZlPasskeyResultDetail = {
      challenge_id: this.challengeId,
      method: this.method,
      proof,
    };
    // The WebAuthn proof is a credential, and only the widget consumes it.
    emit(this, "zl-passkey-result", detail, { composed: false });
  }

  private emitError(message: string, aborted: boolean, timedOut = false): void {
    const detail: ZlPasskeyErrorDetail = {
      challenge_id: this.challengeId,
      error: message,
      aborted,
      timed_out: timedOut,
    };
    emit(this, "zl-passkey-error", detail);
  }

  private emitStarted(): void {
    const detail: ZlPasskeyStartedDetail = {
      challenge_id: this.challengeId,
      method: this.method,
    };
    emit(this, "zl-passkey-started", detail);
  }

  /**
   * Light DOM on purpose: the pending UI must land inside the
   * orchestrator's shadow root (where the step's adopted styles apply)
   * without altering the `unsafeHTML` step markup — runtime children don't
   * participate in its string comparison, so the ceremony never restarts.
   */
  override createRenderRoot(): this {
    return this;
  }
}

/**
 * The manifest of `<zl--passkey>`: its attributes, parts, slots and events.
 */
export const zlPasskeyManifest: AtomManifest = {
  tag: "zl-passkey",
  consumes: {},
  attrs: [
    "ceremony",
    "method",
    "challenge-id",
    "options",
    "manual",
    "pending-label",
    "cancel-label",
    "silent",
  ],
  parts: [],
  slots: [],
  events: ["zl-passkey-result", "zl-passkey-error", "zl-passkey-started"],
} as const;

declare global {
  interface HTMLElementTagNameMap {
    "zl-passkey": ZlPasskey;
  }
}

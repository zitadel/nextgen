import { emit } from "../internal/emit.js";

/**
 * The options of one sign-out. All of them are optional.
 */
export interface SignOutOptions {
  /**
   * Where to go once signed out. The caller decides that the URL is safe to open. When unset or
   * empty, the page stays where it is.
   */
  readonly redirectTo?: string | undefined;
  /**
   * Where `zitadel-signout` fires. An element that has left the page is replaced by `document`.
   * Defaults to `document`.
   */
  readonly target?: EventTarget | undefined;
  /**
   * The detail of `zitadel-signout`, next to `waitUntil`.
   */
  readonly detail?: { readonly display: string; readonly identifier: string } | undefined;
  /**
   * Fires `zitadel-signout` also when there was no session to end, as the sign-out buttons do.
   */
  readonly always?: boolean | undefined;
}

/**
 * What one call to {@link SignOutRound.join} came to.
 */
interface SignOutCall {
  readonly ended: boolean;
  readonly redirectTo: string;
}

/**
 * What a whole round of sign-outs came to.
 */
export interface SignOutOutcome {
  /**
   * Whether any call in the round ended a session.
   */
  readonly ended: boolean;
  /**
   * Where to go: the last `redirectTo` of a call that succeeded, or `""`.
   */
  readonly redirectTo: string;
}

/**
 * The sign-outs that overlap in time.
 *
 * A second click, or a `signOut()` from a `zitadel-signout` listener, joins the round that is
 * running, so the page changes and navigates once, after the last listener is done. Calls share the
 * request that ends the session while it is in flight.
 */
export class SignOutRound {
  private readonly revoke: () => Promise<boolean>;

  private calls: readonly Promise<SignOutCall>[] = [];

  private revoking: Promise<boolean> | null = null;

  /**
   * @param revoke - Ends the session on the server.
   */
  constructor(revoke: () => Promise<boolean>) {
    this.revoke = revoke;
  }

  /**
   * Adds one sign-out to the round: ends the session and fires `zitadel-signout`.
   *
   * @param options - Where to fire the event and where to go afterwards.
   * @returns Once the listeners of this call are done.
   * @throws When the session could not be ended.
   */
  join(options: SignOutOptions): Promise<SignOutCall> {
    const started = this.revoking === null;
    const revoking =
      this.revoking ??
      this.revoke().finally(() => {
        this.revoking = null;
      });
    this.revoking = revoking;
    const call = revoking.then(async (revoked) => {
      const ended = revoked && started;
      if (ended || options.always) {
        const { target } = options;
        const host = !target || (target instanceof Node && !target.isConnected) ? document : target;
        const detail = options.detail ?? { display: "", identifier: "" };
        await emit(host, "zitadel-signout", detail, { waitForListeners: true });
      }
      return {
        ended,
        redirectTo: options.redirectTo ?? "",
      };
    });
    this.calls = [...this.calls, call];
    return call;
  }

  /**
   * Waits until every call in the round is done, including calls that join while waiting.
   *
   * @returns What the round came to, or `null` when every call failed.
   */
  async outcome(): Promise<SignOutOutcome | null> {
    for (;;) {
      const calls = this.calls;
      const results = await Promise.allSettled(calls);
      if (calls === this.calls) {
        const succeeded = results
          .filter((result) => result.status === "fulfilled")
          .map((result) => result.value);
        if (succeeded.length === 0) {
          return null;
        }
        return {
          ended: succeeded.some((call) => call.ended),
          redirectTo: succeeded.filter((call) => call.redirectTo !== "").at(-1)?.redirectTo ?? "",
        };
      }
    }
  }
}

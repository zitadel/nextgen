/**
 * The name of the `BroadcastChannel` that tells the tabs of a site that the session changed.
 */
export const SESSION_CHANNEL_NAME = "zitadel-session";

/**
 * The event the components fire on the document when another tab changed the session.
 *
 * @remarks
 * The session elements and the SDK stores listen for it and read the session again. It carries a
 * {@link SessionChangeDetail}, except where the browser has no `BroadcastChannel`: then it fires
 * with no detail when the tab becomes visible again.
 */
export const SESSION_CHANGED_EVENT = "zitadel-session-changed";

/**
 * What happened to the session in the tab that sent the message.
 */
export type SessionChange = "signed-in" | "signed-out";

/**
 * The detail of a {@link SESSION_CHANGED_EVENT}.
 */
export interface SessionChangeDetail {
  /**
   * What changed in the other tab.
   */
  readonly change: SessionChange;
}

/**
 * Where the page's one channel is kept, under a {@link Symbol.for} key on `globalThis`.
 *
 * @remarks
 * Every copy of this module in one page, such as a bundled copy in the standalone components and
 * one in an app's own bundle, resolves the same key. They share one channel and one listener, so
 * a change reaches the page once.
 */
const CHANNEL_SLOT = Symbol.for("@zitadel/components/session-channel");

/**
 * Returns the page's one channel, creating it and its listener on first use.
 *
 * @returns The channel, or `null` on a server and where the browser has no `BroadcastChannel`.
 */
function sessionChannel(): BroadcastChannel | null {
  const slots = globalThis as Record<symbol, BroadcastChannel | null | undefined>;
  const existing = slots[CHANNEL_SLOT];
  if (existing !== undefined) {
    return existing;
  }
  if (typeof document === "undefined") {
    return null;
  }
  if (typeof BroadcastChannel === "undefined") {
    slots[CHANNEL_SLOT] = null;
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        document.dispatchEvent(new CustomEvent(SESSION_CHANGED_EVENT));
      }
    });
    return null;
  }
  const channel = new BroadcastChannel(SESSION_CHANNEL_NAME);
  channel.addEventListener("message", (message: MessageEvent<unknown>) => {
    const data = message.data as Partial<SessionChangeDetail> | null;
    if (data?.change === "signed-in" || data?.change === "signed-out") {
      document.dispatchEvent(
        new CustomEvent(SESSION_CHANGED_EVENT, { detail: { change: data.change } }),
      );
    }
  });
  slots[CHANNEL_SLOT] = channel;
  return channel;
}

/**
 * Tells the other tabs of this site that the session changed, so they read it again.
 *
 * @remarks
 * Call it only after the server has accepted the change: the other tabs read the session at once,
 * and a read before then answers with the old session. The message carries no token and no
 * identity. It does nothing on a server and where the browser has no `BroadcastChannel`.
 *
 * @param change - What changed in this tab.
 */
export function announceSessionChange(change: SessionChange): void {
  sessionChannel()?.postMessage({ change });
}

sessionChannel();

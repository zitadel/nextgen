/**
 * The name of the channel that tells the other tabs of a site that the session changed.
 *
 * @remarks
 * A browser `BroadcastChannel` with this name carries one kind of message, a {@link SessionChange}.
 * It is named after the product, never the codename, so it is the same for every SDK.
 */
export const SESSION_CHANNEL_NAME = "zitadel-session";

/**
 * What happened to the session in the tab that sent the message.
 *
 * @remarks
 * `signed-in` is sent once the handoff exchange has set the session cookie. `signed-out` is sent once
 * the server has ended the session. A listener reads the session again on either, so the kind is for
 * reading the traffic, not for branching on.
 */
export type SessionChange = "signed-in" | "signed-out";

/**
 * The message a tab posts on {@link SESSION_CHANNEL_NAME}.
 *
 * @remarks
 * It carries no token and no identity. The session cookie is the only authority, so a receiving tab
 * reads the session again rather than trusting the message.
 */
export interface SessionChangeMessage {
  /**
   * What changed.
   */
  readonly change: SessionChange;
}

/**
 * The browser channel, created the first time a page asks for it. `null` when there is no window or
 * the browser has no `BroadcastChannel`, which is the case on a server and in runtimes without one.
 */
const channel: { value?: BroadcastChannel | null } = {};

/**
 * Returns the page's one channel, creating it on first use.
 *
 * @remarks
 * One channel object serves both sending and listening. A `BroadcastChannel` never delivers a message
 * to the object that posted it, so a tab does not hear its own change twice.
 *
 * @returns The channel, or `null` where none exists.
 */
function sessionChannel(): BroadcastChannel | null {
  if (channel.value === undefined) {
    channel.value =
      typeof window !== "undefined" && typeof BroadcastChannel !== "undefined"
        ? new BroadcastChannel(SESSION_CHANNEL_NAME)
        : null;
  }
  return channel.value;
}

/**
 * Tells the other tabs of this site that the session changed, so they read it again.
 *
 * @remarks
 * Call it only after the server has accepted the change: the other tabs read the session at once, and
 * a read before the server has changed it answers with the old session. It does nothing on a server
 * and where the browser has no `BroadcastChannel`.
 *
 * @param change - What changed in this tab.
 *
 * @example
 * ```ts
 * import { announceSessionChange } from "@zitadel/api/runtime/session-channel";
 *
 * await exchangeSession(client, { handoff_token });
 * announceSessionChange("signed-in");
 * ```
 */
export function announceSessionChange(change: SessionChange): void {
  const message: SessionChangeMessage = { change };
  sessionChannel()?.postMessage(message);
}

/**
 * Calls the listener whenever another tab of this site changes the session, and returns the function
 * that stops listening.
 *
 * @remarks
 * Where the browser has no `BroadcastChannel`, the listener runs when the tab becomes visible again,
 * so a tab that was in the background reads the session when the user returns to it. The listener
 * receives no change in that case.
 *
 * @param listener - Called with the change, or with `undefined` on the visibility fallback.
 * @returns The function that stops listening.
 *
 * @example
 * ```ts
 * import { onSessionChange } from "@zitadel/api/runtime/session-channel";
 *
 * const stop = onSessionChange(() => {
 *   void refreshSession();
 * });
 * ```
 */
export function onSessionChange(listener: (change: SessionChange | undefined) => void): () => void {
  const open = sessionChannel();
  if (open === null) {
    if (typeof document === "undefined") {
      return () => {};
    }
    const onVisible = (): void => {
      if (document.visibilityState === "visible") {
        listener(undefined);
      }
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      document.removeEventListener("visibilitychange", onVisible);
    };
  }
  const onMessage = (event: MessageEvent<unknown>): void => {
    const data = event.data as Partial<SessionChangeMessage> | null;
    if (data?.change === "signed-in" || data?.change === "signed-out") {
      listener(data.change);
    }
  };
  open.addEventListener("message", onMessage);
  return () => {
    open.removeEventListener("message", onMessage);
  };
}

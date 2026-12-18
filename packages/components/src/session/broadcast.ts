import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";

/**
 * The name of the `BroadcastChannel` that tells the tabs of a site that the session changed.
 */
export const SESSION_CHANNEL_NAME = "zitadel-session";

/**
 * The changes one tab tells the others about.
 */
const SESSION_CHANGES = ["signed-in", "signed-out"] as const;

/**
 * What happened to the session in the tab that sent the message.
 */
export type SessionChange = (typeof SESSION_CHANGES)[number];

/**
 * The detail of a {@link ZITADEL_SESSION_CHANGED_EVENT} that another tab sent.
 *
 * @remarks
 * The event fires with no detail when the Back button restores the page from the browser's cache,
 * which heard nothing while it was cached. A browser with no `BroadcastChannel` hears no other tab.
 * This is intentional: there is no fallback.
 */
export interface SessionChangeDetail {
  /**
   * What changed in the other tab.
   */
  readonly change: SessionChange;
}

declare global {
  /**
   * The events a `document` receives, with the one the session broadcast adds.
   */
  interface DocumentEventMap {
    /**
     * Another tab signed in or out, or the Back button restored the page (a `null` detail).
     */
    "zitadel-session-changed": CustomEvent<SessionChangeDetail | null>;
  }
}

/**
 * The parts a {@link SessionBroadcast} works with.
 */
export interface SessionBroadcastOptions {
  /**
   * The channel to post on and listen to, or `null` where the browser has none.
   */
  readonly channel: BroadcastChannel | null;
  /**
   * The event target that receives {@link ZITADEL_SESSION_CHANGED_EVENT}. A page passes its `document`.
   */
  readonly target: EventTarget;
  /**
   * The page's window, watched for a restore from the back-forward cache. A page passes `window`.
   */
  readonly view?: EventTarget;
}

/**
 * Where the page's one broadcast is kept, under a {@link Symbol.for} key on `globalThis`.
 *
 * @remarks
 * Every copy of this module in one page, such as a bundled copy in the standalone components and
 * one in an app's own bundle, resolves the same key. They share one broadcast, so a change
 * reaches the page once.
 */
const SHARED_SLOT = Symbol.for("@zitadel/components/session-broadcast");

/**
 * The page's globals, read as the slots that hold the shared broadcast.
 */
const slots = globalThis as Record<symbol, SessionBroadcast | undefined>;

/**
 * Opens the session channel, or returns `null` where the browser cannot. Some browsers have no
 * `BroadcastChannel`, and Firefox refuses one when the site's storage is blocked. Either way the
 * tab works as before and only misses other tabs' changes. Under Node, as in a test run with a
 * DOM shim, the channel does not keep the process running.
 *
 * @returns The open channel, or `null`.
 */
function openChannel(): BroadcastChannel | null {
  if (typeof BroadcastChannel === "undefined") {
    return null;
  }
  let channel: BroadcastChannel & { unref?: () => void };
  try {
    channel = new BroadcastChannel(SESSION_CHANNEL_NAME);
  } catch {
    return null;
  }
  // Node keeps a process running while a channel is open; a browser has no `unref`.
  channel.unref?.();
  return channel;
}

/**
 * Carries session changes between the tabs of a site.
 *
 * @remarks
 * A tab that signs in or out calls {@link SessionBroadcast.announce}. In every other tab the
 * broadcast turns the message into a {@link ZITADEL_SESSION_CHANGED_EVENT} on its target. The message
 * carries no token and no identity, so a receiving tab reads the session from the server.
 *
 * @example
 * ```ts
 * const broadcast = new SessionBroadcast({
 *   channel: new BroadcastChannel(SESSION_CHANNEL_NAME),
 *   target: document,
 * });
 * broadcast.announce("signed-out");
 * ```
 */
export class SessionBroadcast {
  /**
   * The channel to post on and listen to, or `null` where the browser has none. It is replaced by a
   * new one when the page comes back from the back-forward cache.
   */
  private channel: BroadcastChannel | null;

  /**
   * Where the changed event fires.
   */
  private readonly target: EventTarget;

  /**
   * The window watched for a restore from the back-forward cache, if any.
   */
  private readonly view?: EventTarget;

  /**
   * Starts listening on the channel. Where the browser has none, other tabs' changes go unheard.
   *
   * @param options - The channel and the event target to work with.
   */
  constructor(options: SessionBroadcastOptions) {
    this.channel = options.channel;
    this.target = options.target;
    this.view = options.view;
    this.view?.addEventListener("pagehide", this.onPageHide);
    this.view?.addEventListener("pageshow", this.onPageShow);
    this.channel?.addEventListener("message", this.onMessage);
  }

  /**
   * Returns the page's one broadcast, creating it on first use.
   *
   * @returns The broadcast, or `null` on a server.
   */
  static shared(): SessionBroadcast | null {
    if (typeof document === "undefined") {
      return null;
    }
    slots[SHARED_SLOT] ??= new SessionBroadcast({
      channel: openChannel(),
      target: document,
      view: document.defaultView ?? undefined,
    });
    return slots[SHARED_SLOT] ?? null;
  }

  /**
   * Tells the other tabs of this site that the session changed, so they read it again.
   *
   * @remarks
   * Call it only after the server has accepted the change: the other tabs read the session at
   * once, and a read before then answers with the old session. It does nothing where there is no
   * channel, or while it is closed because the page sits in the back-forward cache: the change has
   * already happened on the server, so telling the other tabs must not fail it. A channel never
   * delivers to the object that posted, so this tab does not hear it.
   *
   * @param change - What changed in this tab.
   */
  announce(change: SessionChange): void {
    try {
      this.channel?.postMessage({ change });
    } catch {
      return;
    }
  }

  /**
   * Stops listening and closes the channel. The page's shared broadcast is forgotten too, so the
   * next {@link SessionBroadcast.shared} makes a new one instead of handing out a closed channel.
   */
  close(): void {
    if (slots[SHARED_SLOT] === this) {
      slots[SHARED_SLOT] = undefined;
    }
    this.channel?.removeEventListener("message", this.onMessage);
    this.channel?.close();
    this.view?.removeEventListener("pagehide", this.onPageHide);
    this.view?.removeEventListener("pageshow", this.onPageShow);
  }

  /**
   * Turns a message from another tab into the changed event, and ignores anything that is not a
   * {@link SessionChangeDetail}.
   *
   * @param message - The message the channel delivered.
   */
  private readonly onMessage = (message: MessageEvent<unknown>): void => {
    const change = (message.data as Partial<SessionChangeDetail> | null)?.change;
    if (SESSION_CHANGES.some((known) => known === change)) {
      this.target.dispatchEvent(
        new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT, { detail: { change } }),
      );
    }
  };

  /**
   * Closes the channel while the page sits in the back-forward cache.
   *
   * @remarks
   * Chrome throws a cached page away when its open channel receives a message. The Back button
   * then loads the page again instead of restoring it, and a fresh load does not leave a page whose
   * session is gone. With the channel closed, the message never arrives, the page stays cached, and
   * {@link SessionBroadcast.onPageShow} reads the session when it comes back.
   *
   * @param event - The `pagehide` event; `persisted` is set when the page goes into the cache.
   */
  private readonly onPageHide = (event: Event): void => {
    if (!(event as PageTransitionEvent).persisted || this.channel === null) {
      return;
    }
    this.channel.removeEventListener("message", this.onMessage);
    this.channel.close();
  };

  /**
   * Opens the channel again and fires the changed event, with no detail, when the Back or Forward
   * button restores the page from the back-forward cache. The page heard nothing while it was
   * cached, so it reads the session.
   *
   * @param event - The `pageshow` event; `persisted` is set for a restore from the cache.
   */
  private readonly onPageShow = (event: Event): void => {
    if (!(event as PageTransitionEvent).persisted) {
      return;
    }
    if (this.channel !== null) {
      this.channel = openChannel();
      this.channel?.addEventListener("message", this.onMessage);
    }
    this.target.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
  };
}

// Open the page's channel as soon as the components load, not at the first sign-in or sign-out:
// a tab hears another tab's change, and a Back-button restore, before any element has read.
SessionBroadcast.shared();

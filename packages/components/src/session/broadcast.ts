import {
  SESSION_CHANNEL_NAME,
  SessionBroadcast,
  type SessionBroadcastOptions,
  type SessionChange,
  type SessionChangeDetail,
} from "@zitadel/api/runtime/session-broadcast";

export { SESSION_CHANNEL_NAME, SessionBroadcast };
export type { SessionBroadcastOptions, SessionChange, SessionChangeDetail };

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

// Open the page's channel as soon as the components load, not at the first sign-in or sign-out:
// a tab hears another tab's change, and a Back-button restore, before any element has read.
SessionBroadcast.shared();

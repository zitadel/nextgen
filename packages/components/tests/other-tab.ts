import { SESSION_CHANNEL_NAME } from "../src/session/broadcast.js";

/**
 * The message {@link OtherTab.caughtUp} posts and waits for; never one the page sends.
 */
const CAUGHT_UP = "other-tab-caught-up";

/**
 * Another tab of the site, open on the session channel.
 */
export interface OtherTab {
  /**
   * Every message this tab has heard on the channel so far, in order.
   */
  readonly heard: readonly unknown[];

  /**
   * Posts a message on the channel, as another tab does.
   *
   * @param message - The message to post.
   */
  post(message: unknown): void;

  /**
   * Waits until every message posted so far has reached this tab, so that a test can check what
   * was not sent. A channel delivers a moment after the post, in the order the posts were made, so
   * this tab posts a marker from a channel of its own and waits for the marker.
   *
   * @returns Once the marker has arrived.
   */
  caughtUp(): Promise<void>;
}

/**
 * The fixture a spec adds with `test.extend` to talk to the page as another tab would.
 */
export interface OtherTabFixtures {
  /**
   * Another tab of the site, open on the session channel for the length of the test, and closed
   * once the test is done.
   */
  otherTab: OtherTab;
}

/**
 * Opens another tab's end of the session channel for one test, collects what it hears, and closes
 * it once the test is done, whether the test passed or not.
 *
 * @param fixtures - The other fixtures, of which it needs none; Vitest requires the empty pattern.
 * @param use - Hands the open tab to the test.
 * @returns Once the tab is closed.
 *
 * @example
 * ```ts
 * const it = base.extend<OtherTabFixtures>({ otherTab });
 * ```
 */
// biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
export async function otherTab({}: object, use: (tab: OtherTab) => Promise<void>): Promise<void> {
  const channel = new BroadcastChannel(SESSION_CHANNEL_NAME);
  const marker = new BroadcastChannel(SESSION_CHANNEL_NAME);
  const heard: unknown[] = [];
  const waiting = new Set<() => void>();
  channel.addEventListener("message", (message) => {
    if (message.data === CAUGHT_UP) {
      for (const resolve of waiting) {
        resolve();
      }
      waiting.clear();
      return;
    }
    heard.push(message.data);
  });
  await use({
    heard,
    post: (message) => {
      channel.postMessage(message);
    },
    caughtUp: () => {
      return new Promise<void>((resolve) => {
        waiting.add(resolve);
        marker.postMessage(CAUGHT_UP);
      });
    },
  });
  marker.close();
  channel.close();
}

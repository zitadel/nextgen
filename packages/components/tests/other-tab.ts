import { SESSION_CHANNEL_NAME } from "../src/session/broadcast.js";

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
 * @param _ - The other fixtures, of which it needs none.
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
  const heard: unknown[] = [];
  channel.addEventListener("message", (message) => {
    heard.push(message.data);
  });
  await use({
    heard,
    post: (message) => {
      channel.postMessage(message);
    },
  });
  channel.close();
}

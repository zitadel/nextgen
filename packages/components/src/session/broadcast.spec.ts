import { it as base, describe, expect, vi } from "vitest";

import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";

import { SESSION_CHANNEL_NAME, SessionBroadcast, type SessionChangeDetail } from "./broadcast.js";

/**
 * Builds a target that stands in for the page's document.
 *
 * @returns The target.
 */
function page(): EventTarget {
  return new EventTarget();
}

/**
 * Collects the changed events a target receives.
 *
 * @param target - The target to listen on.
 * @returns The details heard so far, `null` for an event with none.
 */
function heardOn(target: EventTarget): (SessionChangeDetail | null)[] {
  const heard: (SessionChangeDetail | null)[] = [];
  target.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, (event) => {
    heard.push((event as CustomEvent<SessionChangeDetail | null>).detail);
  });
  return heard;
}

/**
 * Starts a broadcast on a real channel of its own.
 *
 * @param target - The target the broadcast fires on.
 * @param view - The window the broadcast watches for the back-forward cache, if any.
 * @returns The broadcast.
 */
type Listening = (target: EventTarget, view?: EventTarget) => SessionBroadcast;

/**
 * Another tab of the site, open on the session channel.
 */
interface OtherTab {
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
 * The fixtures of this spec.
 */
interface BroadcastFixtures {
  /**
   * Another tab of the site, open on the session channel for the length of the test, and closed
   * once the test is done.
   */
  otherTab: OtherTab;

  /**
   * Starts broadcasts on real channels, and closes every one of them once the test is done.
   */
  listening: Listening;
}

const it = base.extend<BroadcastFixtures>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  otherTab: async ({}, use) => {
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
  },
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  listening: async ({}, use) => {
    const started: SessionBroadcast[] = [];
    await use((target, view) => {
      const broadcast = new SessionBroadcast({
        channel: new BroadcastChannel(SESSION_CHANNEL_NAME),
        target,
        view,
      });
      started.push(broadcast);
      return broadcast;
    });
    for (const broadcast of started) {
      broadcast.close();
    }
  },
});

describe("SessionBroadcast", () => {
  it("fires the changed event with the kind when another tab announces", async ({
    listening,
    otherTab,
  }) => {
    const target = page();
    const heard = heardOn(target);
    listening(target);

    otherTab.post({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(heard).toEqual([{ change: "signed-out" }]);
    });
  });

  it("ignores a message that is not a session change", async ({ listening, otherTab }) => {
    const target = page();
    const heard = heardOn(target);
    listening(target);

    otherTab.post(null);
    otherTab.post({ change: "signed-sideways" });
    otherTab.post("signed-in");
    otherTab.post({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(heard).toEqual([{ change: "signed-out" }]);
    });
  });

  it("posts the kind and nothing else for the other tabs", async ({ listening, otherTab }) => {
    listening(page()).announce("signed-in");

    await vi.waitFor(() => {
      expect(otherTab.heard).toEqual([{ change: "signed-in" }]);
    });
  });

  it("does not fire the changed event in the tab that announced", async ({
    listening,
    otherTab,
  }) => {
    const target = page();
    const heard = heardOn(target);
    const broadcast = listening(target);

    broadcast.announce("signed-in");
    otherTab.post({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(heard).toEqual([{ change: "signed-out" }]);
    });
  });

  it("stops firing once closed", async ({ listening, otherTab }) => {
    const closedTarget = page();
    const closedHeard = heardOn(closedTarget);
    listening(closedTarget).close();
    const liveTarget = page();
    const liveHeard = heardOn(liveTarget);
    listening(liveTarget);

    otherTab.post({ change: "signed-in" });

    await vi.waitFor(() => {
      expect(liveHeard).toEqual([{ change: "signed-in" }]);
    });
    expect(closedHeard).toEqual([]);
  });

  it("announces nothing and throws nothing when there is no channel", async ({
    listening,
    otherTab,
  }) => {
    new SessionBroadcast({ channel: null, target: page() }).announce("signed-out");
    listening(page()).announce("signed-in");

    await vi.waitFor(() => {
      expect(otherTab.heard).toEqual([{ change: "signed-in" }]);
    });
  });

  it.each([
    [true, [null]],
    [false, []],
  ])(
    "fires the changed event with no kind when a page show has persisted %s",
    (persisted, heard) => {
      const target = page();
      const view = new EventTarget();
      new SessionBroadcast({ channel: null, target, view });
      const events = heardOn(target);

      view.dispatchEvent(Object.assign(new Event("pageshow"), { persisted }));

      expect(events).toEqual(heard);
    },
  );

  it("hears no message while the page sits in the back-forward cache", async ({
    listening,
    otherTab,
  }) => {
    const cachedTarget = page();
    const cachedHeard = heardOn(cachedTarget);
    const view = new EventTarget();
    listening(cachedTarget, view);
    const liveTarget = page();
    const liveHeard = heardOn(liveTarget);
    listening(liveTarget);

    view.dispatchEvent(Object.assign(new Event("pagehide"), { persisted: true }));
    otherTab.post({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(liveHeard).toEqual([{ change: "signed-out" }]);
    });
    expect(cachedHeard).toEqual([]);
  });

  it("hears messages again once the page comes back from the back-forward cache", async ({
    listening,
    otherTab,
  }) => {
    const target = page();
    const heard = heardOn(target);
    const view = new EventTarget();
    listening(target, view);

    view.dispatchEvent(Object.assign(new Event("pagehide"), { persisted: true }));
    view.dispatchEvent(Object.assign(new Event("pageshow"), { persisted: true }));
    otherTab.post({ change: "signed-in" });

    await vi.waitFor(() => {
      expect(heard).toEqual([null, { change: "signed-in" }]);
    });
  });

  it("keeps hearing messages when the page hides without going into the cache", async ({
    listening,
    otherTab,
  }) => {
    const target = page();
    const heard = heardOn(target);
    const view = new EventTarget();
    listening(target, view);

    view.dispatchEvent(Object.assign(new Event("pagehide"), { persisted: false }));
    otherTab.post({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(heard).toEqual([{ change: "signed-out" }]);
    });
  });

  it("shares one broadcast per page", () => {
    expect(SessionBroadcast.shared()).toBe(SessionBroadcast.shared());
  });

  it("makes a new shared broadcast once the shared one is closed", () => {
    const first = SessionBroadcast.shared();
    first?.close();

    const second = SessionBroadcast.shared();

    expect(second).not.toBe(first);
    expect(() => {
      second?.announce("signed-in");
    }).not.toThrow();
  });
});

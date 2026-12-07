import { afterEach, describe, expect, it, vi } from "vitest";

import {
  SESSION_CHANGED_EVENT,
  SESSION_CHANNEL_NAME,
  SessionBroadcast,
  type SessionBroadcastTarget,
  type SessionChangeDetail,
} from "./broadcast.js";

/**
 * Builds a target that behaves like a page: a real event target with a visibility state.
 *
 * @param visibilityState - Whether the page is shown.
 * @returns The target.
 */
function page(visibilityState: DocumentVisibilityState = "visible"): SessionBroadcastTarget & {
  visibilityState: DocumentVisibilityState;
} {
  return Object.assign(new EventTarget(), { visibilityState });
}

/**
 * Collects the changed events a target receives.
 *
 * @param target - The target to listen on.
 * @returns The details heard so far, `undefined` for an event with none.
 */
function heardOn(target: EventTarget): (SessionChangeDetail | undefined)[] {
  const heard: (SessionChangeDetail | undefined)[] = [];
  target.addEventListener(SESSION_CHANGED_EVENT, (event) => {
    heard.push((event as CustomEvent<SessionChangeDetail | undefined>).detail ?? undefined);
  });
  return heard;
}

const open: SessionBroadcast[] = [];
const outside: BroadcastChannel[] = [];

/**
 * Starts a broadcast on a real channel, and closes it after the test.
 *
 * @param target - The target the broadcast fires on.
 * @returns The broadcast.
 */
function listening(target: SessionBroadcastTarget, view?: EventTarget): SessionBroadcast {
  const broadcast = new SessionBroadcast({
    channel: new BroadcastChannel(SESSION_CHANNEL_NAME),
    target,
    view,
  });
  open.push(broadcast);
  return broadcast;
}

/**
 * Opens a channel the way another tab does, and closes it after the test.
 *
 * @returns The channel.
 */
function otherTab(): BroadcastChannel {
  const channel = new BroadcastChannel(SESSION_CHANNEL_NAME);
  outside.push(channel);
  return channel;
}

afterEach(() => {
  for (const broadcast of open.splice(0)) {
    broadcast.close();
  }
  for (const channel of outside.splice(0)) {
    channel.close();
  }
});

describe("SessionBroadcast", () => {
  it("fires the changed event with the kind when another tab announces", async () => {
    const target = page();
    const heard = heardOn(target);
    listening(target);

    otherTab().postMessage({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(heard).toEqual([{ change: "signed-out" }]);
    });
  });

  it("ignores a message that is not a session change", async () => {
    const target = page();
    const heard = heardOn(target);
    listening(target);

    const sender = otherTab();
    sender.postMessage(null);
    sender.postMessage({ change: "signed-sideways" });
    sender.postMessage("signed-in");
    sender.postMessage({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(heard).toEqual([{ change: "signed-out" }]);
    });
  });

  it("posts the kind and nothing else for the other tabs", async () => {
    const posted = new Promise<unknown>((resolve) => {
      otherTab().addEventListener("message", (message) => {
        resolve(message.data);
      });
    });

    listening(page()).announce("signed-in");

    expect(await posted).toEqual({ change: "signed-in" });
  });

  it("does not fire the changed event in the tab that announced", async () => {
    const target = page();
    const heard = heardOn(target);
    const broadcast = listening(target);

    broadcast.announce("signed-in");
    otherTab().postMessage({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(heard).toEqual([{ change: "signed-out" }]);
    });
  });

  it("stops firing once closed", async () => {
    const closedTarget = page();
    const closedHeard = heardOn(closedTarget);
    listening(closedTarget).close();
    const liveTarget = page();
    const liveHeard = heardOn(liveTarget);
    listening(liveTarget);

    otherTab().postMessage({ change: "signed-in" });

    await vi.waitFor(() => {
      expect(liveHeard).toEqual([{ change: "signed-in" }]);
    });
    expect(closedHeard).toEqual([]);
  });

  it("fires the changed event with no kind when the tab becomes visible and there is no channel", () => {
    const target = page("visible");
    const heard = heardOn(target);
    open.push(new SessionBroadcast({ channel: null, target }));

    target.dispatchEvent(new Event("visibilitychange"));

    expect(heard).toEqual([undefined]);
  });

  it("does not fire while the tab is hidden and there is no channel", () => {
    const target = page("hidden");
    const heard = heardOn(target);
    open.push(new SessionBroadcast({ channel: null, target }));

    target.dispatchEvent(new Event("visibilitychange"));

    expect(heard).toEqual([]);
  });

  it("announces nothing and throws nothing when there is no channel", () => {
    const broadcast = new SessionBroadcast({ channel: null, target: page() });
    open.push(broadcast);

    expect(() => {
      broadcast.announce("signed-out");
    }).not.toThrow();
  });

  it.each([
    [true, [undefined]],
    [false, []],
  ])(
    "fires the changed event with no kind when a page show has persisted %s",
    (persisted, heard) => {
      const target = page();
      const view = new EventTarget();
      const broadcast = new SessionBroadcast({ channel: null, target, view });
      open.push(broadcast);
      const events = heardOn(target);

      view.dispatchEvent(Object.assign(new Event("pageshow"), { persisted }));

      expect(events).toEqual(heard);
    },
  );

  it("hears no message while the page sits in the back-forward cache", async () => {
    const cachedTarget = page();
    const cachedHeard = heardOn(cachedTarget);
    const view = new EventTarget();
    listening(cachedTarget, view);
    const liveTarget = page();
    const liveHeard = heardOn(liveTarget);
    listening(liveTarget);

    view.dispatchEvent(Object.assign(new Event("pagehide"), { persisted: true }));
    otherTab().postMessage({ change: "signed-out" });

    await vi.waitFor(() => {
      expect(liveHeard).toEqual([{ change: "signed-out" }]);
    });
    expect(cachedHeard).toEqual([]);
  });

  it("hears messages again once the page comes back from the back-forward cache", async () => {
    const target = page();
    const heard = heardOn(target);
    const view = new EventTarget();
    listening(target, view);

    view.dispatchEvent(Object.assign(new Event("pagehide"), { persisted: true }));
    view.dispatchEvent(Object.assign(new Event("pageshow"), { persisted: true }));
    otherTab().postMessage({ change: "signed-in" });

    await vi.waitFor(() => {
      expect(heard).toEqual([undefined, { change: "signed-in" }]);
    });
  });

  it("keeps hearing messages when the page hides without going into the cache", async () => {
    const target = page();
    const heard = heardOn(target);
    const view = new EventTarget();
    listening(target, view);

    view.dispatchEvent(Object.assign(new Event("pagehide"), { persisted: false }));
    otherTab().postMessage({ change: "signed-out" });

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

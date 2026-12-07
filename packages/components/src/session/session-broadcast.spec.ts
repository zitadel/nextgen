import { afterEach, describe, expect, it } from "vitest";

import {
  SESSION_CHANGED_EVENT,
  SessionBroadcast,
  SESSION_CHANNEL_NAME,
  type SessionBroadcastTarget,
  type SessionChangeDetail,
} from "./session-broadcast.js";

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

/**
 * Waits for the channel's message queue to deliver.
 *
 * @returns A promise that settles after a macrotask.
 */
async function delivered(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 20));
}

const open: SessionBroadcast[] = [];
const outside: BroadcastChannel[] = [];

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
    open.push(
      new SessionBroadcast({ channel: new BroadcastChannel(SESSION_CHANNEL_NAME), target }),
    );

    const otherTab = new BroadcastChannel(SESSION_CHANNEL_NAME);
    outside.push(otherTab);
    otherTab.postMessage({ change: "signed-out" });
    await delivered();

    expect(heard).toEqual([{ change: "signed-out" }]);
  });

  it("ignores a message that is not a session change", async () => {
    const target = page();
    const heard = heardOn(target);
    open.push(
      new SessionBroadcast({ channel: new BroadcastChannel(SESSION_CHANNEL_NAME), target }),
    );

    const otherTab = new BroadcastChannel(SESSION_CHANNEL_NAME);
    outside.push(otherTab);
    otherTab.postMessage(null);
    otherTab.postMessage({ change: "signed-sideways" });
    otherTab.postMessage("signed-in");
    await delivered();

    expect(heard).toEqual([]);
  });

  it("posts the kind and nothing else for the other tabs", async () => {
    const otherTab = new BroadcastChannel(SESSION_CHANNEL_NAME);
    outside.push(otherTab);
    const posted = new Promise<unknown>((resolve) => {
      otherTab.addEventListener("message", (message) => {
        resolve(message.data);
      });
    });
    const broadcast = new SessionBroadcast({
      channel: new BroadcastChannel(SESSION_CHANNEL_NAME),
      target: page(),
    });
    open.push(broadcast);

    broadcast.announce("signed-in");

    expect(await posted).toEqual({ change: "signed-in" });
  });

  it("does not fire the changed event in the tab that announced", async () => {
    const target = page();
    const heard = heardOn(target);
    const broadcast = new SessionBroadcast({
      channel: new BroadcastChannel(SESSION_CHANNEL_NAME),
      target,
    });
    open.push(broadcast);

    broadcast.announce("signed-in");
    await delivered();

    expect(heard).toEqual([]);
  });

  it("stops firing once closed", async () => {
    const target = page();
    const heard = heardOn(target);
    const broadcast = new SessionBroadcast({
      channel: new BroadcastChannel(SESSION_CHANNEL_NAME),
      target,
    });
    broadcast.close();

    const otherTab = new BroadcastChannel(SESSION_CHANNEL_NAME);
    outside.push(otherTab);
    otherTab.postMessage({ change: "signed-in" });
    await delivered();

    expect(heard).toEqual([]);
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

  it("shares one broadcast per page", () => {
    expect(SessionBroadcast.shared()).toBe(SessionBroadcast.shared());
  });
});

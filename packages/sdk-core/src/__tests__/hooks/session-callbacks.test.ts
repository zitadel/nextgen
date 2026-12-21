import {
  configureZitadel,
  ZITADEL_CONFIGURED_EVENT,
  ZITADEL_SESSION_CHANGED_EVENT,
  type ZitadelProject,
} from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { describe, expect, vi } from "vitest";

import {
  createSessionStore,
  onSignedIn,
  onSignedOut,
  sessionStore,
  watchSessionTransition,
  type ZitadelSessionStore,
} from "../../session.js";

const PROJECT = configureZitadel({ projectId: "callbacks-proj" });

const BOB = {
  project_id: "callbacks-proj",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

/**
 * Records what a callback was called with.
 *
 * @returns The callback, and the arguments of each call in order.
 */
function recorder(): { (...args: unknown[]): void; seen: unknown[] } {
  const seen: unknown[] = [];
  const record = (...args: unknown[]): void => {
    seen.push(args[0]);
  };
  return Object.assign(record, { seen });
}

/**
 * `it` with a store of the test's own, so a test starts with no answer whatever the others did, and a
 * store that knows no project yet, with the step that supplies one as `configureZitadel()` does.
 */
const test = it.extend<{
  events: EventTarget;
  store: ZitadelSessionStore;
  unconfigured: { store: ZitadelSessionStore; configure: () => void };
}>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  events: async ({}, use) => {
    await use(new EventTarget());
  },
  store: async ({ events }, use) => {
    await use(createSessionStore({ config: () => PROJECT, events }));
  },
  unconfigured: async ({ events }, use) => {
    const known: { project: ZitadelProject | null } = { project: null };
    await use({
      store: createSessionStore({ config: () => known.project, events }),
      configure: () => {
        known.project = PROJECT;
        events.dispatchEvent(new Event(ZITADEL_CONFIGURED_EVENT));
      },
    });
  },
});

describe("onSignedIn() and onSignedOut()", () => {
  test("call onSignedIn when the user signs in after the first answer", async ({ store }) => {
    applySession(null);
    await store.settled();
    const seen: string[] = [];
    const stop = watchSessionTransition(store, "signed-in", (snapshot) => {
      seen.push(snapshot.session?.userId ?? "");
    });

    applySession(BOB);
    await store.refresh();
    stop();

    expect(seen).toEqual(["user-1"]);
  });

  test("call onSignedOut when the user signs out after the first answer", async ({ store }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-out", calls);

    applySession(null);
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("call neither for a page that loads signed in", async ({ store }) => {
    applySession(BOB);
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [
      watchSessionTransition(store, "signed-in", signedIn),
      watchSessionTransition(store, "signed-out", signedOut),
    ];

    await store.settled();
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedIn.seen).toHaveLength(0);
    expect(signedOut.seen).toHaveLength(0);
  });

  test("call neither for a page that loads signed out", async ({ store }) => {
    applySession(null);
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [
      watchSessionTransition(store, "signed-in", signedIn),
      watchSessionTransition(store, "signed-out", signedOut),
    ];

    await store.settled();
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedIn.seen).toHaveLength(0);
    expect(signedOut.seen).toHaveLength(0);
  });

  test("call neither while the session is loading or in error", async ({ store, mock }) => {
    applySession(BOB);
    await store.settled();
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [
      watchSessionTransition(store, "signed-in", signedIn),
      watchSessionTransition(store, "signed-out", signedOut),
    ];

    mock.refuseNextSessionRead(502, { error: "boom" });
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(store.getSnapshot().error).not.toBeNull();
    expect(signedIn.seen).toHaveLength(0);
    expect(signedOut.seen).toHaveLength(0);
  });

  test("stop calling once unsubscribed", async ({ store }) => {
    applySession(null);
    await store.settled();
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-in", calls);
    stop();

    applySession(BOB);
    await store.refresh();

    expect(calls.seen).toHaveLength(0);
  });

  test("keep calling the other callbacks when one throws", async ({ store }) => {
    applySession(null);
    await store.settled();
    const calls = recorder();
    const stops = [
      watchSessionTransition(store, "signed-in", () => {
        throw new Error("boom");
      }),
      watchSessionTransition(store, "signed-in", calls),
    ];

    applySession(BOB);
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(calls.seen).toHaveLength(1);
    expect(store.getSnapshot().status).toBe("authenticated");
  });

  test("start listening once configureZitadel() supplies the project", async ({ unconfigured }) => {
    applySession(null);
    const { store, configure } = unconfigured;
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-in", calls);
    await vi.waitFor(() => {
      expect(store.getSnapshot().error?.code).toBe("session.no_project");
    });

    configure();
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
    applySession(BOB);
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("hear a change made in another tab", async ({ store, events }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-out", calls);

    applySession(null);
    events.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await vi.waitFor(() => {
      expect(calls.seen).toHaveLength(1);
    });
    stop();
  });

  test("call both callbacks when one user turns straight into another", async ({ store }) => {
    applySession(BOB);
    await store.settled();
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [
      watchSessionTransition(store, "signed-in", signedIn),
      watchSessionTransition(store, "signed-out", signedOut),
    ];

    applySession({ project_id: "callbacks-proj", user_id: "user-2" });
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedOut.seen).toHaveLength(1);
    expect(signedIn.seen).toMatchObject([{ session: { userId: "user-2" } }]);
  });

  test("call the signed-out callbacks before the signed-in ones when a user switches", async ({
    store,
  }) => {
    applySession(BOB);
    await store.settled();
    const order: string[] = [];
    const stops = [
      watchSessionTransition(store, "signed-in", () => {
        order.push("in");
      }),
      watchSessionTransition(store, "signed-out", () => {
        order.push("out");
      }),
    ];

    applySession({ project_id: "callbacks-proj", user_id: "user-2" });
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(order).toEqual(["out", "in"]);
  });

  test("call onSignedOut once for a sign-out that leaves the page", async ({ store, events }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-out", calls, events);

    events.dispatchEvent(new CustomEvent("zitadel-signout", { bubbles: true }));
    applySession(null);
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("ignore a sign-out that a widget of another project fires", async ({ store }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-out", calls);
    const widget = document.createElement("div");
    widget.setAttribute("project-id", "other-project");
    document.body.append(widget);

    widget.dispatchEvent(new CustomEvent("zitadel-signout", { bubbles: true }));
    stop();
    widget.remove();

    expect(calls.seen).toHaveLength(0);
  });

  test("call onSignedOut for a sign-out that a widget of the page's project fires", async ({
    store,
  }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watchSessionTransition(
      store,
      "signed-out",
      calls,
      document,
      () => "callbacks-proj",
    );
    const widget = document.createElement("div");
    document.body.append(widget);

    widget.dispatchEvent(new CustomEvent("zitadel-signout", { bubbles: true }));
    stop();
    widget.remove();

    expect(calls.seen).toHaveLength(1);
  });

  test("call onSignedIn when the same user signs back in after a leaving sign-out", async ({
    store,
    events,
  }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-in", calls, events);

    events.dispatchEvent(new CustomEvent("zitadel-signout"));
    events.dispatchEvent(new CustomEvent("zitadel-flow-complete"));
    applySession({ project_id: "callbacks-proj", user_id: "user-1" });
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("call onSignedIn for a sign-in that finishes after a failed first read", async ({
    store,
    events,
    mock,
  }) => {
    applySession(null);
    mock.refuseNextSessionRead(502, { error: "boom" });
    const calls = recorder();
    const stop = watchSessionTransition(store, "signed-in", calls, events);
    await store.settled();

    events.dispatchEvent(new CustomEvent("zitadel-flow-complete"));
    applySession(BOB);
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("call the page's callbacks once for each change", async () => {
    applySession(null);
    await sessionStore().refresh();
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [onSignedIn(signedIn), onSignedOut(signedOut)];

    applySession(BOB);
    await sessionStore().refresh();
    applySession(null);
    await sessionStore().refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedIn.seen).toMatchObject([{ userId: "user-1" }]);
    expect(signedOut.seen).toHaveLength(1);
  });
});

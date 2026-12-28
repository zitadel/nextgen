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
  signOut,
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
 * A session end that a test raises by hand.
 *
 * @returns The `ends` listener the watcher takes, and the step that ends the session.
 */
function endingPage(): { ends: (listener: () => void) => () => void; end: () => void } {
  const heard = new Set<() => void>();
  return {
    ends: (listener) => {
      heard.add(listener);
      return () => {
        heard.delete(listener);
      };
    },
    end: () => {
      for (const listener of heard) {
        listener();
      }
    },
  };
}

/**
 * `it` with a store of the test's own, so a test starts with no answer whatever the others did, and a
 * store that knows no project yet, with the step that supplies one as `configureZitadel()` does.
 */
const test = it.extend<{
  watch: typeof watchSessionTransition;
  keep: (stop: () => void) => () => void;
  events: EventTarget;
  stay: string;
  store: ZitadelSessionStore;
  unconfigured: { store: ZitadelSessionStore; configure: () => void };
}>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  keep: async ({}, use) => {
    const stops: (() => void)[] = [];
    await use((stop) => {
      stops.push(stop);
      return stop;
    });
    for (const stop of stops) {
      stop();
    }
  },
  watch: async ({ keep }, use) => {
    await use((...args) => keep(watchSessionTransition(...args)));
  },
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  events: async ({}, use) => {
    await use(new EventTarget());
  },
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  stay: async ({}, use) => {
    const cancel = (event: Event): void => {
      event.preventDefault();
    };
    window.navigation.addEventListener("navigate", cancel);
    await use("/goodbye");
    window.navigation.removeEventListener("navigate", cancel);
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
  test("call onSignedIn when the user signs in after the first answer", async ({
    watch,
    store,
  }) => {
    applySession(null);
    await store.settled();
    const seen: string[] = [];
    const stop = watch(store, "signed-in", (snapshot) => {
      seen.push(snapshot.session?.userId ?? "");
    });

    applySession(BOB);
    await store.refresh();
    stop();

    expect(seen).toEqual(["user-1"]);
  });

  test("call onSignedOut when the user signs out after the first answer", async ({
    watch,
    store,
  }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watch(store, "signed-out", calls);

    applySession(null);
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("call neither for a page that loads signed in", async ({ watch, store }) => {
    applySession(BOB);
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [watch(store, "signed-in", signedIn), watch(store, "signed-out", signedOut)];

    await store.settled();
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedIn.seen).toHaveLength(0);
    expect(signedOut.seen).toHaveLength(0);
  });

  test("call neither for a page that loads signed out", async ({ watch, store }) => {
    applySession(null);
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [watch(store, "signed-in", signedIn), watch(store, "signed-out", signedOut)];

    await store.settled();
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedIn.seen).toHaveLength(0);
    expect(signedOut.seen).toHaveLength(0);
  });

  test("call neither while the session is loading or in error", async ({ watch, store, mock }) => {
    applySession(BOB);
    await store.settled();
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [watch(store, "signed-in", signedIn), watch(store, "signed-out", signedOut)];

    mock.refuseNextSessionRead(502, { error: "boom" });
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(store.getSnapshot().error).not.toBeNull();
    expect(signedIn.seen).toHaveLength(0);
    expect(signedOut.seen).toHaveLength(0);
  });

  test("stop calling once unsubscribed", async ({ watch, store }) => {
    applySession(null);
    await store.settled();
    const calls = recorder();
    const stop = watch(store, "signed-in", calls);
    stop();

    applySession(BOB);
    await store.refresh();

    expect(calls.seen).toHaveLength(0);
  });

  test("keep calling the other callbacks when one throws", async ({ watch, store }) => {
    applySession(null);
    await store.settled();
    const calls = recorder();
    const stops = [
      watch(store, "signed-in", () => {
        throw new Error("boom");
      }),
      watch(store, "signed-in", calls),
    ];

    applySession(BOB);
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(calls.seen).toHaveLength(1);
    expect(store.getSnapshot().status).toBe("authenticated");
  });

  test("start listening once configureZitadel() supplies the project", async ({
    watch,
    unconfigured,
  }) => {
    applySession(null);
    const { store, configure } = unconfigured;
    const calls = recorder();
    const stop = watch(store, "signed-in", calls);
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

  test("hear a change made in another tab", async ({ watch, store, events }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const stop = watch(store, "signed-out", calls);

    applySession(null);
    events.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await vi.waitFor(() => {
      expect(calls.seen).toHaveLength(1);
    });
    stop();
  });

  test("call both callbacks when one user turns straight into another", async ({
    watch,
    store,
  }) => {
    applySession(BOB);
    await store.settled();
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [watch(store, "signed-in", signedIn), watch(store, "signed-out", signedOut)];

    applySession({ project_id: "callbacks-proj", user_id: "user-2" });
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedOut.seen).toHaveLength(1);
    expect(signedIn.seen).toMatchObject([{ session: { userId: "user-2" } }]);
  });

  test("call the signed-out callbacks before the signed-in ones when a user switches", async ({
    watch,
    store,
  }) => {
    applySession(BOB);
    await store.settled();
    const order: string[] = [];
    const stops = [
      watch(store, "signed-in", () => {
        order.push("in");
      }),
      watch(store, "signed-out", () => {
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

  test("call onSignedOut before an earlier subscriber can remove the callback", async ({
    watch,
    keep,
    store,
  }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const screen = { remove: (): void => {} };
    keep(
      store.subscribe((snapshot) => {
        if (snapshot.status === "unauthenticated") {
          screen.remove();
        }
      }),
    );
    screen.remove = watch(store, "signed-out", calls);

    applySession(null);
    await store.refresh();

    expect(calls.seen).toHaveLength(1);
  });

  test("call onSignedIn before an earlier subscriber can remove the callback", async ({
    watch,
    keep,
    store,
  }) => {
    applySession(null);
    await store.settled();
    const calls = recorder();
    const screen = { remove: (): void => {} };
    keep(
      store.subscribe((snapshot) => {
        if (snapshot.status === "authenticated") {
          screen.remove();
        }
      }),
    );
    screen.remove = watch(store, "signed-in", calls);

    applySession(BOB);
    await store.refresh();

    expect(calls.seen).toHaveLength(1);
  });

  test("skip a callback that an earlier one unsubscribed", async ({ watch, store }) => {
    applySession(BOB);
    await store.settled();
    const calls = recorder();
    const later = { stop: (): void => {} };
    watch(store, "signed-out", () => {
      later.stop();
    });
    later.stop = watch(store, "signed-out", calls);

    applySession(null);
    await store.refresh();

    expect(calls.seen).toHaveLength(0);
  });

  test("call onSignedOut once for a sign-out that leaves the page", async ({
    watch,
    store,
    events,
  }) => {
    applySession(BOB);
    await store.settled();
    const page = endingPage();
    const calls = recorder();
    const stop = watch(store, "signed-out", calls, events, page.ends);

    page.end();
    applySession(null);
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("call neither again while the store still shows the user who left", async ({
    watch,
    store,
    events,
  }) => {
    applySession(BOB);
    await store.settled();
    const page = endingPage();
    const signedIn = recorder();
    const stops = [
      watch(store, "signed-in", signedIn, events, page.ends),
      watch(store, "signed-out", recorder(), events, page.ends),
    ];

    page.end();
    applySession(null);
    await store.refresh();
    for (const stop of stops) {
      stop();
    }

    expect(signedIn.seen).toHaveLength(0);
  });

  test("call neither for a failed read after a leaving sign-out", async ({
    watch,
    store,
    events,
    mock,
  }) => {
    applySession(BOB);
    await store.settled();
    const page = endingPage();
    const signedIn = recorder();
    const signedOut = recorder();
    watch(store, "signed-in", signedIn, events, page.ends);
    watch(store, "signed-out", signedOut, events, page.ends);

    page.end();
    mock.refuseNextSessionRead(502, { error: "boom" });
    await store.refresh();
    applySession(null);
    await store.refresh();

    expect(signedIn.seen).toHaveLength(0);
    expect(signedOut.seen).toHaveLength(1);
  });

  test("call onSignedIn when the same user signs back in after a leaving sign-out", async ({
    watch,
    store,
    events,
  }) => {
    applySession(BOB);
    await store.settled();
    const page = endingPage();
    const calls = recorder();
    const stop = watch(store, "signed-in", calls, events, page.ends);

    page.end();
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("call onSignedIn for a sign-in that finishes after a failed first read", async ({
    watch,
    store,
    events,
    mock,
  }) => {
    applySession(null);
    mock.refuseNextSessionRead(502, { error: "boom" });
    const calls = recorder();
    const stop = watch(store, "signed-in", calls, events);
    await store.settled();

    events.dispatchEvent(new CustomEvent("zitadel-flow-complete"));
    applySession(BOB);
    await store.refresh();
    stop();

    expect(calls.seen).toHaveLength(1);
  });

  test("ignore a sign-in flow that finishes while the first read still runs", async ({
    watch,
    store,
    events,
  }) => {
    applySession(BOB);
    const calls = recorder();
    watch(store, "signed-in", calls, events);

    events.dispatchEvent(new CustomEvent("zitadel-flow-complete"));
    await store.settled();

    expect(calls.seen).toHaveLength(0);
  });

  test("call onSignedOut once when signOut() ends the session", async ({ keep }) => {
    applySession(BOB);
    await sessionStore().refresh();
    const calls = recorder();
    keep(onSignedOut(calls));

    await signOut();

    expect(calls.seen).toHaveLength(1);
  });

  test("call onSignedOut when signOut() leaves the page", async ({ keep, stay }) => {
    applySession(BOB);
    await sessionStore().refresh();
    const calls = recorder();
    keep(onSignedOut(calls));

    await signOut({ redirectTo: stay });

    expect(calls.seen).toHaveLength(1);
    expect(sessionStore().getSnapshot().status).toBe("authenticated");
  });

  test("ignore a sign-out of a project that configureZitadel() named later", async ({ keep }) => {
    applySession(BOB);
    await sessionStore().refresh();
    const calls = recorder();
    keep(onSignedOut(calls));
    keep(() => {
      configureZitadel({ projectId: "callbacks-proj" });
    });

    configureZitadel({ projectId: "other-proj" });
    applySession({ project_id: "other-proj", user_id: "user-2" });
    await signOut();

    expect(calls.seen).toHaveLength(0);
  });

  test("call the page's callbacks once for each change", async ({ keep }) => {
    applySession(null);
    await sessionStore().refresh();
    const signedIn = recorder();
    const signedOut = recorder();
    const stops = [keep(onSignedIn(signedIn)), keep(onSignedOut(signedOut))];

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

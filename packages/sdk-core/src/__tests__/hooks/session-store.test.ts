import {
  configureZitadel,
  ZITADEL_CONFIGURED_EVENT,
  ZITADEL_SESSION_CHANGED_EVENT,
  type ZitadelProject,
} from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { Session } from "@zitadel/components/session";
import { it } from "@zitadel/api-mock/vitest-browser";
import { describe, expect, vi } from "vitest";

import {
  awaitsProject,
  createSessionStore,
  sessionGate,
  sessionStore,
  type ZitadelSessionSnapshot,
  type ZitadelSessionStatus,
  type ZitadelSessionStore,
} from "../../session.js";

const PROJECT = configureZitadel({ projectId: "sess-proj" });

const BOB = {
  project_id: "sess-proj",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

/**
 * A promise that stays pending until `open()` is called, for holding one session read.
 *
 * @returns The promise and the function that resolves it.
 */
function createGate(): { promise: Promise<void>; open: () => void } {
  const control = {
    open: (): void => {},
  };
  const promise = new Promise<void>((resolve) => {
    control.open = resolve;
  });
  return {
    promise,
    open: () => {
      control.open();
    },
  };
}

/**
 * A store that knows no project yet, and the step that supplies one as `configureZitadel()` does.
 */
type Unconfigured = {
  store: ZitadelSessionStore;
  configure: () => void;
};

/**
 * `it` with a store of the test's own, so a test starts with no answer whatever the others did. The
 * store hears the page's events on `events`, where a test dispatches them.
 */
const test = it.extend<{
  events: EventTarget;
  store: ZitadelSessionStore;
  unconfigured: Unconfigured;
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

describe("sessionStore()", () => {
  it("returns the same store to every caller", () => {
    expect(sessionStore()).toBe(sessionStore());
  });
});

describe("createSessionStore()", () => {
  it("tells a subscriber the answer a widget read before it subscribed", async () => {
    applySession(BOB);
    const project = {
      projectId: "sess-proj",
      proxyPath: "/__nextgen",
    };
    await Session.of(project).refresh();
    const store = createSessionStore({
      config: () => project,
      events: document,
    });
    const seen: string[] = [];

    const unsubscribe = store.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });
    unsubscribe();

    expect(seen).toEqual(["authenticated"]);
  });

  it("tells subscribers about a change that another reader saw first", async () => {
    const project = {
      projectId: "outside-read",
      proxyPath: "/__nextgen",
    };
    applySession({
      project_id: "outside-read",
      user_id: "user-1",
    });
    const session = Session.of(project);
    const store = createSessionStore({
      config: () => project,
      events: document,
    });
    const outsider = session.subscribe(() => {
      store.getSnapshot();
    });
    const seen: string[] = [];
    const unsubscribe = store.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });
    await store.settled();

    applySession(null);
    await store.refresh();
    unsubscribe();
    outsider();

    expect(seen.at(-1)).toBe("unauthenticated");
  });

  test("keeps telling the other subscription when the same function subscribed twice", async ({
    store,
  }) => {
    applySession(BOB);
    const seen: string[] = [];
    const listener = (snapshot: { status: string }): void => {
      seen.push(snapshot.status);
    };
    const first = store.subscribe(listener);
    const second = store.subscribe(listener);
    await store.settled();
    first();
    seen.length = 0;

    applySession(null);
    await store.refresh();
    second();

    expect(seen).toContain("unauthenticated");
  });

  test("reads nothing more when a later subscriber finds a failed read", async ({
    unconfigured,
  }) => {
    const { store } = unconfigured;
    const first = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("error");
    });
    const failure = store.getSnapshot();

    const later = store.subscribe(() => {});
    const snapshot = store.getSnapshot();
    later();
    first();

    expect(snapshot).toBe(failure);
  });

  test("reads again when the components report that another tab changed the session", async ({
    events,
  }) => {
    const store = createSessionStore({ config: () => PROJECT, events });
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    applySession(null);
    events.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));

    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
    unsubscribe();
  });

  test("reports a missing project, then reads once a project is configured", async ({
    unconfigured,
  }) => {
    applySession(null);
    const { store, configure } = unconfigured;
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot()).toMatchObject({
        status: "error",
        session: null,
        error: { code: "session.no_project" },
      });
    });

    configure();

    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
    unsubscribe();
  });

  test("starts at loading before any read", ({ store }) => {
    expect(store.getSnapshot()).toBe(store.getServerSnapshot());
  });

  test("shows loading, never an error, while the first read runs", async ({ store, mock }) => {
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const seen: string[] = [];
    const unsubscribe = store.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });

    await Promise.resolve();
    gate.open();
    await store.refresh();
    unsubscribe();

    expect(seen).not.toContain("error");
    expect(store.getSnapshot().status).toBe("authenticated");
  });

  test("publishes the answer of a read to its subscribers", async ({ store }) => {
    applySession(null);
    const seen: string[] = [];
    const unsubscribe = store.subscribe((snapshot) => {
      seen.push(snapshot.status);
    });

    await store.refresh();
    unsubscribe();

    expect(store.getServerSnapshot().status).toBe("loading");
    expect(seen).toContain("unauthenticated");
  });

  test("shows a sign-in after a refresh", async ({ store }) => {
    applySession(null);
    const unsubscribe = store.subscribe(() => {});
    await store.settled();

    applySession(BOB);
    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot).toMatchObject({ status: "authenticated", session: { display: "Bob" } });
  });

  test.for([
    {
      attributes: "every attribute",
      user: {
        display: "Bob",
        identifier: "bob@example.com",
        identifier_property: "email",
      },
      shown: {
        display: "Bob",
        identifier: "bob@example.com",
        identifierProperty: "email",
      },
    },
    {
      attributes: "no attributes",
      user: {},
      shown: {
        display: null,
        identifier: null,
        identifierProperty: null,
      },
    },
  ])("shows a user with $attributes", async ({ user, shown }, { store }) => {
    applySession({
      ...BOB,
      user: {
        user_id: "user-1",
        ...user,
      },
    });

    const snapshot = await store.refresh();

    expect(snapshot.session).toEqual({
      userId: "user-1",
      ...shown,
    });
  });

  test("keeps the same session object when a refresh finds the same user", async ({ store }) => {
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {});
    const first = await store.settled();

    const second = await store.refresh();
    unsubscribe();

    expect(second).toMatchObject({ status: "authenticated", session: first.session });
    expect(second.session).toBe(first.session);
  });

  test("keeps its answer after the last subscriber leaves", async ({ store }) => {
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    vi.useFakeTimers();

    unsubscribe();
    await vi.advanceTimersByTimeAsync(5000);
    vi.useRealTimers();

    expect(store.getSnapshot().status).toBe("authenticated");
  });

  test("sees another tab's sign-out while nothing subscribes", async ({ store, events }) => {
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    unsubscribe();

    applySession(null);
    events.dispatchEvent(new Event(ZITADEL_SESSION_CHANGED_EVENT));
    const snapshot = await store.settled();

    expect(snapshot.status).toBe("unauthenticated");
  });

  test("refuses a subscriber's change to the identity, so every other subscriber reads the same one", async ({
    store,
  }) => {
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {});
    await store.refresh();

    const identity = store.getSnapshot().session ?? {};
    const changed = Reflect.set(identity, "display", "Mallory");

    unsubscribe();
    expect(changed).toBe(false);
    expect(store.getSnapshot().session?.display).toBe("Bob");
  });

  test("makes one read for a refresh", async ({ store, mock }) => {
    applySession(BOB);
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await store.refresh();

    expect(snapshot.error?.code).toBe("session.read_failed");
  });

  test("answers a refresh with the newest read when a later refresh replaces the read it began", async ({
    store,
    mock,
  }) => {
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const unsubscribe = store.subscribe(() => {});

    const first = store.refresh();
    applySession(null);
    const second = store.refresh();
    gate.open();

    expect((await first).status).toBe("unauthenticated");
    expect((await second).status).toBe("unauthenticated");
    unsubscribe();
  });

  test("reads again when another tab's change lands while an earlier read is still running", async ({
    store,
    events,
    mock,
  }) => {
    applySession(BOB);
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    const unsubscribe = store.subscribe(() => {});
    applySession(null);

    events.dispatchEvent(new Event(ZITADEL_SESSION_CHANGED_EVENT));

    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("unauthenticated");
    });
    gate.open();
    unsubscribe();
  });

  test("reads nothing more when a project is configured while it already holds an answer", async ({
    store,
    events,
    mock,
  }) => {
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    mock.refuseNextSessionRead(502, { error: "boom" });

    events.dispatchEvent(new Event(ZITADEL_CONFIGURED_EVENT));
    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot.error?.code).toBe("session.read_failed");
  });

  test("keeps its answer when a sign-in completes, before the sign-in has a session cookie", async ({
    store,
    events,
  }) => {
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {});
    await store.settled();
    const before = store.getSnapshot();

    events.dispatchEvent(new Event("zitadel-login-complete"));

    expect(store.getSnapshot()).toBe(before);
    unsubscribe();
  });

  test("answers a refresh, and keeps the answer, when a subscriber throws", async ({ store }) => {
    applySession(BOB);
    const unsubscribe = store.subscribe(() => {
      throw new Error("a subscriber's own bug");
    });

    const snapshot = await store.refresh();
    unsubscribe();

    expect(snapshot).toMatchObject({ status: "authenticated", error: null });
  });

  test("reads nothing when its snapshot is taken with nothing subscribed", async ({
    store,
    mock,
  }) => {
    applySession(BOB);
    mock.refuseNextSessionRead(502, { error: "boom" });

    store.getSnapshot();
    const snapshot = await store.refresh();

    expect(snapshot.error?.code).toBe("session.read_failed");
  });

  test("keeps the last answer when a refresh fails, and reports the failure beside it", async ({
    store,
    mock,
  }) => {
    applySession(BOB);
    const before = await store.refresh();
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await store.refresh();

    expect(snapshot).toMatchObject({
      status: "authenticated",
      session: before.session,
      error: { code: "session.read_failed" },
      isRefreshing: false,
    });
  });

  test("answers a refresh with the newest read when a subscriber refreshes while it is notified", async ({
    store,
    mock,
    worker,
  }) => {
    applySession(BOB);
    await store.refresh();
    const gate = createGate();
    mock.delayNextSessionReadUntil(gate.promise);
    worker.events.on("response:mocked", gate.open);
    const nested = { started: false };
    const unsubscribe = store.subscribe((snapshot) => {
      if (snapshot.isRefreshing && !nested.started) {
        nested.started = true;
        void store.refresh();
      }
    });

    const snapshot = await store.refresh();
    unsubscribe();
    worker.events.removeListener("response:mocked", gate.open);

    expect(snapshot).toMatchObject({ status: "authenticated", isRefreshing: false });
  });

  test("answers a refresh with a read of its own, not with a read that began before it", async ({
    store,
    mock,
  }) => {
    applySession(null);
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    void store.refresh();
    applySession(BOB);

    const snapshot = await store.refresh();

    expect(snapshot.status).toBe("authenticated");
  });

  test("answers settled() with the refresh's answer when a subscriber calls it while it is notified", async ({
    store,
  }) => {
    applySession(null);
    await store.refresh();
    applySession(BOB);
    const nested: { settled?: Promise<ZitadelSessionSnapshot> } = {};
    const unsubscribe = store.subscribe((snapshot) => {
      if (snapshot.isRefreshing && !nested.settled) {
        nested.settled = store.settled();
      }
    });

    await store.refresh();
    unsubscribe();

    await expect(nested.settled).resolves.toMatchObject({
      status: "authenticated",
      isRefreshing: false,
    });
  });

  test("hands a new subscriber the current snapshot at once", async ({ store }) => {
    await store.settled();
    const seen: { first?: ZitadelSessionSnapshot } = {};

    const unsubscribe = store.subscribe((snapshot) => {
      seen.first ??= snapshot;
    });
    unsubscribe();

    expect(seen.first).toBe(store.getSnapshot());
  });

  test("answers a refresh whose read never answers with the read that replaced it", async ({
    store,
    mock,
  }) => {
    applySession(null);
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    const first = store.refresh();
    applySession(BOB);

    await store.refresh();

    await expect(first).resolves.toMatchObject({ status: "authenticated" });
  });
});

describe("sessionGate()", () => {
  const failure = { code: "session.read_failed", message: "boom" } as const;
  const session = { userId: "user-1" } as ZitadelSessionSnapshot["session"];

  it.each<[string, ZitadelSessionSnapshot, ReturnType<typeof sessionGate>]>([
    ["loading", { status: "loading", session: null, error: null, isRefreshing: false }, null],
    [
      "authenticated",
      { status: "authenticated", session, error: null, isRefreshing: false },
      "signed-in",
    ],
    [
      "unauthenticated",
      { status: "unauthenticated", session: null, error: null, isRefreshing: false },
      "signed-out",
    ],
    ["error", { status: "error", session: null, error: failure, isRefreshing: false }, null],
    [
      "authenticated with a failed refresh",
      { status: "authenticated", session, error: failure, isRefreshing: false },
      "signed-in",
    ],
    [
      "unauthenticated with a failed refresh",
      { status: "unauthenticated", session: null, error: failure, isRefreshing: false },
      "signed-out",
    ],
    [
      "loading while refreshing",
      { status: "loading", session: null, error: null, isRefreshing: true },
      null,
    ],
    [
      "authenticated while refreshing",
      { status: "authenticated", session, error: null, isRefreshing: true },
      "signed-in",
    ],
    [
      "unauthenticated while refreshing",
      { status: "unauthenticated", session: null, error: null, isRefreshing: true },
      "signed-out",
    ],
    [
      "error while refreshing",
      { status: "error", session: null, error: failure, isRefreshing: true },
      null,
    ],
    [
      "a status the server added later",
      {
        status: "suspended" as ZitadelSessionStatus,
        session: null,
        error: null,
        isRefreshing: false,
      },
      null,
    ],
  ])("answers %s", (_name, snapshot, expected) => {
    expect(sessionGate(snapshot)).toBe(expected);
  });
});

describe("awaitsProject()", () => {
  it.each([
    ["the no project answer", { status: "error", error: { code: "session.no_project" } }, true],
    ["another failed read", { status: "error", error: { code: "session.read_failed" } }, false],
    ["a read that did not fail", { status: "authenticated", error: null }, false],
    ["a snapshot without an error field", { status: "loading" }, false],
  ])("answers %s", (_name, snapshot, expected) => {
    expect(awaitsProject(snapshot)).toBe(expected);
  });
});

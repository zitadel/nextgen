import { applySession, clearSession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";

import { _resetSessionStoresForTesting, sessionStore } from "../session.js";

const PROXY_PATH = "http://localhost/__nextgen";

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
  vi.stubGlobal("window", {});
});

afterEach(() => {
  vi.unstubAllGlobals();
  _resetConfigForTesting();
});

describe("sessionStore()", () => {
  it("reads nothing until something subscribes, then publishes the answer", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH });

    expect(store.getSnapshot().status).toBe("loading");

    store.subscribe(() => {});
    await vi.waitFor(() => expect(store.getSnapshot().status).toBe("authenticated"));

    expect(store.getSnapshot()).toEqual({
      status: "authenticated",
      session: {
        userId: "user-1",
        identifier: null,
        identifierProperty: null,
        display: "Bob",
      },
      error: null,
      isRefreshing: false,
    });
  });

  it("returns one handle for options that resolve alike", async () => {
    configureZitadel({ projectId: "proj-1", proxyPath: PROXY_PATH });
    applySession(BOB);

    const bare = sessionStore();
    const explicit = sessionStore({ projectId: "proj-1", proxyPath: `${PROXY_PATH}/` });
    bare.subscribe(() => {});
    explicit.subscribe(() => {});

    expect(bare).toBe(explicit);
    await expect(bare.settled()).resolves.toMatchObject({ status: "authenticated" });
  });

  it("reports a missing project as error session.no_project, not signed out", async () => {
    const store = sessionStore();

    await expect(store.settled()).resolves.toMatchObject({
      status: "error",
      error: { code: "session.no_project" },
    });
  });

  it("reports a failed first read as error session.read_failed", async ({ mock }) => {
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH }).settled();

    expect(snapshot).toMatchObject({ status: "error", session: null });
    expect(snapshot.error).toEqual({
      code: "session.read_failed",
      message: expect.stringContaining("HTTP 502"),
    });
  });

  it("refresh() resolves with the new snapshot and flags isRefreshing while it runs", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH });
    store.subscribe(() => {});
    await store.settled();
    clearSession();

    const refreshing = store.refresh();
    expect(store.getSnapshot()).toMatchObject({ status: "authenticated", isRefreshing: true });

    await expect(refreshing).resolves.toEqual({
      status: "unauthenticated",
      session: null,
      error: null,
      isRefreshing: false,
    });
  });

  it("keeps the last answer when a refresh fails, and reports the failure beside it", async ({
    mock,
  }) => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH });
    store.subscribe(() => {});
    await store.settled();
    mock.refuseNextSessionRead(502, { error: "boom" });

    const snapshot = await store.refresh();

    expect(snapshot).toMatchObject({
      status: "authenticated",
      session: { userId: "user-1" },
      error: { code: "session.read_failed" },
      isRefreshing: false,
    });
  });

  it("resolves an overtaken refresh with the newest read's snapshot", async ({ mock }) => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH });
    store.subscribe(() => {});
    await store.settled();
    const releases: Array<() => void> = [];
    mock.delayNextSessionReadUntil(
      new Promise<void>((resolve) => {
        releases.push(resolve);
      }),
    );

    const first = store.refresh();
    clearSession();
    const second = store.refresh();
    await second;
    releases.forEach((release) => {
      release();
    });

    await expect(first).resolves.toMatchObject({ status: "unauthenticated" });
    expect(store.getSnapshot().status).toBe("unauthenticated");
  });

  it("settled() waits for the first answer without a subscriber", async () => {
    applySession(BOB);

    await expect(
      sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH }).settled(),
    ).resolves.toMatchObject({
      status: "authenticated",
    });
  });

  it("forgets the read once the last subscriber leaves, so a later one reads again", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH });
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => expect(store.getSnapshot().status).toBe("authenticated"));
    unsubscribe();
    await vi.waitFor(() => expect(store.getSnapshot().status).toBe("loading"));
    clearSession();

    store.subscribe(() => {});

    await vi.waitFor(() => expect(store.getSnapshot().status).toBe("unauthenticated"));
  });

  it("keeps the read when a subscriber leaves and comes straight back", async () => {
    applySession(BOB);
    const store = sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH });

    store.subscribe(() => {})();
    store.subscribe(() => {});

    await vi.waitFor(() => expect(store.getSnapshot().status).toBe("authenticated"));
  });

  it("stays loading on a server", async () => {
    vi.stubGlobal("window", undefined);
    const store = sessionStore({ projectId: "proj-1", proxyPath: PROXY_PATH });

    store.subscribe(() => {});

    expect(store.getSnapshot().status).toBe("loading");
    expect(store.getServerSnapshot().status).toBe("loading");
    await expect(store.refresh()).resolves.toMatchObject({ status: "loading" });
    await expect(store.settled()).resolves.toMatchObject({ status: "loading" });
  });
});

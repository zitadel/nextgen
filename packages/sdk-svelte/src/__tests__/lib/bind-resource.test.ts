import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  applySession(null);
  _resetSessionStoresForTesting();
});

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", () => {
    const store = bindResource("useThing", sessionStore, { projectId: "proj-1" });

    expect(Object.keys(get(store)).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
  });

  it("returns the refresh of the store it looked up for the options", () => {
    const store = bindResource("useThing", sessionStore, { projectId: "proj-1" });
    const refresh = sessionStore({ projectId: "proj-1" }).refresh;

    expect([store.refresh, get(store).refresh]).toEqual([refresh, refresh]);
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const store = bindResource("useThing", sessionStore, { projectId: "proj-1" });
    let latest = get(store);
    const unsubscribe = store.subscribe((value) => {
      latest = value;
    });

    await store.refresh();
    expect(latest.status).toBe("unauthenticated");

    applySession(BOB);
    await store.refresh();
    unsubscribe();

    expect(latest.status).toBe("authenticated");
    expect(latest.session?.display).toBe("Bob");
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = bindResource("useThing", sessionStore, { projectId: "proj-1" });
    const unsubscribe = first.subscribe(() => {});
    await first.refresh();
    unsubscribe();

    const second = bindResource("useThing", sessionStore, { projectId: "proj-1" });

    expect(get(second).status).toBe("authenticated");
  });

  it("starts from the loading snapshot before the first read", () => {
    const store = bindResource("useThing", sessionStore, { projectId: "proj-1" });

    expect(get(store).status).toBe("loading");
  });
});

import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
});

describe("bindResource()", () => {
  it("holds the fields of the bound store's snapshot and refresh, nothing else", () => {
    const store = bindResource("zitadelThing", sessionStore, { projectId: "proj-1" });

    expect(Object.keys(get(store)).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
  });

  it("puts the refresh of the store it looked up on itself and on each value", () => {
    const store = bindResource("zitadelThing", sessionStore, { projectId: "proj-1" });
    const refresh = sessionStore({ projectId: "proj-1" }).refresh;

    expect([store.refresh, get(store).refresh]).toEqual([refresh, refresh]);
  });
});

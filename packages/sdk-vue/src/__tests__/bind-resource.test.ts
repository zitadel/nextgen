import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { effectScope } from "vue";

import { bindResource } from "../hooks/bind-resource";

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
    const scope = effectScope();
    const result = scope.run(() => {
      return bindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    scope.stop();

    expect(Object.keys(result ?? {}).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
  });

  it("returns the refresh of the store it looked up for the options", () => {
    const scope = effectScope();
    const result = scope.run(() => {
      return bindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    scope.stop();

    expect(result?.refresh).toBe(sessionStore({ projectId: "proj-1" }).refresh);
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const scope = effectScope();
    const result = scope.run(() => {
      return bindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    if (!result) {
      throw new Error("bindResource returned nothing inside the scope");
    }

    await result.refresh();
    expect(result.status.value).toBe("unauthenticated");

    applySession(BOB);
    await result.refresh();
    scope.stop();

    expect(result.status.value).toBe("authenticated");
    expect(result.session.value?.display).toBe("Bob");
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = effectScope();
    const firstResult = first.run(() => {
      return bindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    await firstResult?.refresh();
    first.stop();

    const second = effectScope();
    const secondResult = second.run(() => {
      return bindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    second.stop();

    expect(secondResult?.status.value).toBe("authenticated");
  });

  it("starts from the loading snapshot before the first read", () => {
    const scope = effectScope();
    const result = scope.run(() => {
      return bindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    scope.stop();

    expect(result?.status.value).toBe("loading");
  });

  it("throws outside a component", () => {
    expect(() => {
      bindResource("useThing", sessionStore, { projectId: "proj-1" });
    }).toThrow(/useThing\(\)/);
  });
});

import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { createRoot } from "solid-js";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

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

function bind() {
  let dispose = (): void => {};
  const result = createRoot((root) => {
    dispose = root;
    return bindResource("useThing", sessionStore, { projectId: "proj-1" });
  });
  return { result, dispose };
}

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", () => {
    const { result, dispose } = bind();
    dispose();

    expect(Object.keys(result).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
  });

  it("returns the refresh of the store it looked up for the options", () => {
    const { result, dispose } = bind();
    dispose();

    expect(result.refresh).toBe(sessionStore({ projectId: "proj-1" }).refresh);
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const { result, dispose } = bind();
    await result.refresh();
    expect(result.status).toBe("unauthenticated");

    applySession(BOB);
    await result.refresh();
    dispose();

    expect(result.status).toBe("authenticated");
    expect(result.session?.display).toBe("Bob");
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = bind();
    await first.result.refresh();
    first.dispose();

    const second = bind();
    second.dispose();

    expect(second.result.status).toBe("authenticated");
  });

  it("starts from the loading snapshot before the first read", () => {
    const { result, dispose } = bind();
    dispose();

    expect(result.status).toBe("loading");
  });

  it("throws outside a component", () => {
    expect(() => {
      bindResource("useThing", sessionStore, { projectId: "proj-1" });
    }).toThrow(/useThing\(\)/);
  });
});

import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { createRoot } from "solid-js";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { bindResource } from "../hooks/bind-resource";

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
});

describe("bindResource()", () => {
  it("returns a getter per field of the bound store's snapshot and refresh, nothing else", () => {
    const keys = createRoot((dispose) => {
      const result = bindResource("createThing", sessionStore, { projectId: "proj-1" });
      dispose();
      return Object.keys(result).sort();
    });

    expect(keys).toEqual(["error", "isRefreshing", "refresh", "session", "status"]);
  });

  it("returns the refresh of the store it looked up for the options", () => {
    const refresh = createRoot((dispose) => {
      const result = bindResource("createThing", sessionStore, { projectId: "proj-1" });
      dispose();
      return result.refresh;
    });

    expect(refresh).toBe(sessionStore({ projectId: "proj-1" }).refresh);
  });

  it("names the hook it is given when it runs outside a root", () => {
    expect(() => bindResource("createThing", sessionStore, { projectId: "proj-1" })).toThrowError(
      /^createThing\(\) must be called/,
    );
  });
});

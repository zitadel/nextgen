import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { effectScope } from "vue";

import { bindResource } from "../hooks/bind-resource";

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
});

describe("bindResource()", () => {
  it("returns a ref per field of the bound store's snapshot and refresh, nothing else", () => {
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

  it("returns refs that a component cannot write to", () => {
    const scope = effectScope();
    const result = scope.run(() => {
      return bindResource("useThing", sessionStore, { projectId: "proj-1" });
    });
    const status = result?.status as unknown as { value: string };

    status.value = "authenticated";
    scope.stop();

    expect(status.value).toBe("loading");
  });

  it("names the hook it is given when it runs outside a scope", () => {
    expect(() => bindResource("useThing", sessionStore, { projectId: "proj-1" })).toThrowError(
      /^useThing\(\) must be called/,
    );
  });
});

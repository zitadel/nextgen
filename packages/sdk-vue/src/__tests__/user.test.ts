import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { effectScope } from "vue";

import { useUser } from "../index";

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
  _resetConfigForTesting();
});

describe("useUser()", () => {
  it("throws the stable code outside a component or an effect scope", () => {
    expect(() => useUser({ projectId: "proj-1" })).toThrowError(
      expect.objectContaining({ code: "E_ZITADEL_HOOK_OUTSIDE_COMPONENT" }),
    );
  });

  it("reads the project configureZitadel() set up when it is called without options", async () => {
    applySession({ project_id: "proj-1", user_id: "user-1", user: { user_id: "user-1" } });
    configureZitadel({ projectId: "proj-1" });
    const scope = effectScope();

    const user = scope.run(() => useUser());

    await vi.waitFor(() => {
      expect(user?.status.value).toBe("authenticated");
    });
    scope.stop();
  });

  it("returns a ref per user field and refresh", () => {
    const scope = effectScope();

    const user = scope.run(() => useUser({ projectId: "proj-1" }));
    scope.stop();

    expect(Object.keys(user ?? {}).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "status",
      "user",
    ]);
  });
});

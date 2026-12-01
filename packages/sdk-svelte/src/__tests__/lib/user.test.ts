import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { zitadelUser } from "../../lib/hooks/user";

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
  _resetConfigForTesting();
});

describe("zitadelUser()", () => {
  it("reads the project configureZitadel() set up when it is called without options", async () => {
    applySession({ project_id: "proj-1", user_id: "user-1", user: { user_id: "user-1" } });
    configureZitadel({ projectId: "proj-1" });
    const user = zitadelUser();
    const unsubscribe = user.subscribe(() => {});

    await vi.waitFor(() => {
      expect(get(user).status).toBe("authenticated");
    });
    unsubscribe();
  });

  it("holds the user fields and refresh in each value", () => {
    expect(Object.keys(get(zitadelUser({ projectId: "proj-1" }))).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "status",
      "user",
    ]);
  });
});

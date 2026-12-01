import { describe, expect, it } from "vitest";

import { userStore } from "../../hooks/user-store.js";

describe("userStore() on a server", () => {
  it("serves the loading view", () => {
    const store = userStore({ projectId: "proj-1" });

    expect(store.getServerSnapshot()).toMatchObject({ status: "loading", user: null });
  });

  it("resolves refresh() with the loading snapshot and reads nothing", async () => {
    const store = userStore({ projectId: "proj-1" });

    await expect(store.refresh()).resolves.toEqual({
      status: "loading",
      user: null,
      error: null,
      isRefreshing: false,
    });
    expect(store.getSnapshot().status).toBe("loading");
  });

  it("resolves settled() with the loading snapshot and reads nothing", async () => {
    const store = userStore({ projectId: "proj-1" });

    await expect(store.settled()).resolves.toEqual({
      status: "loading",
      user: null,
      error: null,
      isRefreshing: false,
    });
    expect(store.getSnapshot().status).toBe("loading");
  });
});

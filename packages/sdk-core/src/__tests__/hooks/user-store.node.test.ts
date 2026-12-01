import { describe, expect, it } from "vitest";

import { userStore } from "../../hooks/user-store.js";

describe("userStore() on a server", () => {
  it("serves the loading view", () => {
    const store = userStore({ projectId: "proj-1" });

    expect(store.getServerSnapshot()).toMatchObject({ status: "loading", user: null });
  });
});

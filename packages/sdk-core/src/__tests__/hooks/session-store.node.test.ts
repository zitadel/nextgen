import { describe, expect, it } from "vitest";

import { sessionStore } from "../../session.js";

describe("sessionStore() on a server", () => {
  it("stays loading and reads nothing", async () => {
    const store = sessionStore({ projectId: "proj-1" });

    store.subscribe(() => {});

    expect(store.getSnapshot().status).toBe("loading");
    expect(store.getServerSnapshot().status).toBe("loading");
    await expect(store.refresh()).resolves.toMatchObject({ status: "loading" });
    await expect(store.settled()).resolves.toMatchObject({ status: "loading" });
  });
});

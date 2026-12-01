import { configureZitadel } from "@zitadel/api/config";
import { get } from "svelte/store";
import { describe, expect, it } from "vitest";

import { zitadelSession } from "../../lib/hooks/session";

describe("zitadelSession() on a server", () => {
  it("holds the loading status and reads nothing", () => {
    const project = configureZitadel({ projectId: "proj-1" });

    expect(get(zitadelSession({ project }))).toMatchObject({
      status: "loading",
      session: null,
      error: null,
      isRefreshing: false,
    });
  });
});

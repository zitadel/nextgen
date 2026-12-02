import { configureZitadel } from "@zitadel/sdk-core/config";
import { get } from "svelte/store";
import { describe, expect, it } from "vitest";

import { zitadelSession } from "../../lib/hooks/session";

configureZitadel({ projectId: "svelte-session-ssr", proxyPath: "/__nextgen" });

describe("zitadelSession()", () => {
  it("renders the loading status on the server", () => {
    expect(get(zitadelSession())).toMatchObject({
      status: "loading",
      session: null,
      error: null,
      isRefreshing: false,
    });
  });
});

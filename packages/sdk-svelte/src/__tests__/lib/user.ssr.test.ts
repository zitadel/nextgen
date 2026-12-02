import { configureZitadel } from "@zitadel/sdk-core/config";
import { get } from "svelte/store";
import { describe, expect, it } from "vitest";

import { zitadelUser } from "../../lib/hooks/user";

configureZitadel({ projectId: "svelte-user-ssr", proxyPath: "/__nextgen" });

describe("zitadelUser()", () => {
  it("renders the loading status on the server", () => {
    expect(get(zitadelUser())).toMatchObject({
      status: "loading",
      user: null,
      error: null,
      isRefreshing: false,
    });
  });
});

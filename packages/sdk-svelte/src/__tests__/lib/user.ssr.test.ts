import { configureZitadel } from "@zitadel/sdk-core/config";
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";

import UserHarness from "./UserHarness.svelte";

configureZitadel({ projectId: "svelte-user-ssr", proxyPath: "/__nextgen" });

describe("zitadelUser()", () => {
  it("renders the loading status on the server", () => {
    expect(render(UserHarness).body).toContain("loading");
  });
});

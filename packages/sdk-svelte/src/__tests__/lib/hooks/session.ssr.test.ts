import { configureZitadel } from "@zitadel/sdk-core/config";
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";

import SessionHarness from "./SessionHarness.svelte";

configureZitadel({ projectId: "svelte-session-ssr", proxyPath: "/__nextgen" });

describe("zitadelSession()", () => {
  it("renders the loading status on the server", () => {
    expect(render(SessionHarness).body).toContain("loading");
  });
});

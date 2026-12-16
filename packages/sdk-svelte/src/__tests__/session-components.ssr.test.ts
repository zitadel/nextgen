import { describeSessionComponentsServerRender } from "@zitadel/client-sdk-contract/session-components-server-render";
import { render } from "svelte/server";

import SessionComponentsHarness from "./SessionComponentsHarness.svelte";

describeSessionComponentsServerRender(async () => {
  return render(SessionComponentsHarness).body;
});

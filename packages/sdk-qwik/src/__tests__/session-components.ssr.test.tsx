import { renderToString } from "@qwik.dev/core/server";
import { describeSessionComponentsServerRender } from "@zitadel/client-sdk-contract/session-components-server-render";

import { SessionComponentsHarness } from "./session-components-harness";

/*
 * Qwik sends the content of a `<Slot />` that is not shown in an inert `<q:template>`, so the
 * markup a visitor is shown is the markup outside those templates.
 */
describeSessionComponentsServerRender(async () => {
  const { html } = await renderToString(<SessionComponentsHarness />, { containerTagName: "div" });
  return html.replace(/<q:template[^>]*>[\s\S]*?<\/q:template>/g, "");
});

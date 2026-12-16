import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describeSessionComponents } from "@zitadel/client-sdk-contract/session-components";
import { render } from "@qwik.dev/core";

import { SessionComponentsHarness } from "./session-components-harness";

configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const page = await render(host, <SessionComponentsHarness />);
    return {
      text: () => {
        const shown = host.cloneNode(true) as HTMLElement;
        for (const inert of shown.getElementsByTagName("q:template")) {
          inert.textContent = "";
        }
        return shown.textContent ?? "";
      },
      unmount: () => {
        page.cleanup();
        host.remove();
      },
    };
  },
});

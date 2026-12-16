import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describeSessionComponents } from "@zitadel/client-sdk-contract/session-components";
import { flushSync, mount, unmount } from "svelte";

import SessionComponentsHarness from "./SessionComponentsHarness.svelte";

configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(SessionComponentsHarness, { target: host });
    flushSync();
    return {
      text: () => {
        flushSync();
        return host.textContent?.trim() ?? "";
      },
      unmount: () => {
        void unmount(app);
        host.remove();
      },
    };
  },
});

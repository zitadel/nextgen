import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import {
  describeSessionComponents,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { render } from "@testing-library/vue";
import { defineComponent, h } from "vue";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });

const Page = defineComponent({
  setup() {
    return () => {
      return [
        h(ZitadelSignedIn, null, { default: () => SIGNED_IN_CONTENT }),
        h(ZitadelSignedOut, null, { default: () => SIGNED_OUT_CONTENT }),
      ];
    };
  },
});

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    const { container, unmount } = render(Page);
    return {
      text: () => {
        return container.textContent ?? "";
      },
      unmount,
    };
  },
});

import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/api/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import {
  describeSessionComponents,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { render } from "@testing-library/react";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    const { container, unmount } = render(
      <>
        <ZitadelSignedIn>{SIGNED_IN_CONTENT}</ZitadelSignedIn>
        <ZitadelSignedOut>{SIGNED_OUT_CONTENT}</ZitadelSignedOut>
      </>,
    );
    return {
      text: () => {
        return container.textContent ?? "";
      },
      unmount,
    };
  },
});

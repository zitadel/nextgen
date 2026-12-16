import { describeSessionComponentsServerRender } from "@zitadel/client-sdk-contract/session-components-server-render";
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

describeSessionComponentsServerRender(async () => {
  return renderToString(
    createSSRApp({
      render: () => {
        return [
          h(ZitadelSignedIn, null, { default: () => "signed-in content" }),
          h(ZitadelSignedOut, null, { default: () => "signed-out content" }),
        ];
      },
    }),
  );
});

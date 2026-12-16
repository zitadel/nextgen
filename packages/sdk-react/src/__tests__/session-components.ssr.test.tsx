import { describeSessionComponentsServerRender } from "@zitadel/client-sdk-contract/session-components-server-render";
import { renderToString } from "react-dom/server";

import { ZitadelSignedIn, ZitadelSignedOut } from "../index";

describeSessionComponentsServerRender(async () => {
  return renderToString(
    <>
      <ZitadelSignedIn>signed-in content</ZitadelSignedIn>
      <ZitadelSignedOut>signed-out content</ZitadelSignedOut>
    </>,
  );
});

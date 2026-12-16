import { describeSessionComponentsServerRender } from "@zitadel/client-sdk-contract/session-components-server-render";
import { commands } from "vitest/browser";

describeSessionComponentsServerRender(async () => {
  return commands.renderServer(
    "<span *zitadelSignedIn>signed-in content</span><span *zitadelSignedOut>signed-out content</span>",
  );
});

/** @jsxImportSource remix/component */
import { describeEdgeEntry, describeEdgeRender } from "@zitadel/client-sdk-contract/client-edge";
import { renderToString } from "remix/component/server";

import {
  businessLocales,
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
} from "@zitadel/sdk-remix/components";

const WIDGETS = {
  login: ZitadelLogin,
  session: ZitadelSession,
  logout: ZitadelLogout,
};

describeEdgeEntry(businessLocales);

describeEdgeRender(async (widget, props) => {
  const Widget = WIDGETS[widget];
  return renderToString(<Widget {...(props as object)} />);
});

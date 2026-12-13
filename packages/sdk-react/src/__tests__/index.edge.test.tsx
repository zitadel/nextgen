import type { ComponentType } from "react";

import { describeEdgeEntry, describeEdgeRender } from "@zitadel/client-sdk-contract/client-edge";

import {
  ZitadelLogin,
  ZitadelLogout,
  ZitadelMyDetails,
  ZitadelMyPassword,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  ZitadelMySessions,
  ZitadelMyProfile,
  ZitadelSession,
  businessLocales,
} from "@zitadel/sdk-react";
import { createElement } from "react";
import { renderToString } from "react-dom/server";

const render = async <Props extends object>(
  component: ComponentType<Props>,
  props: Props,
): Promise<string> => renderToString(createElement(component, props));

const WIDGETS = {
  login: ZitadelLogin,
  session: ZitadelSession,
  myProfile: ZitadelMyProfile,
  myPassword: ZitadelMyPassword,
  myAccounts: ZitadelMyAccounts,
  myApps: ZitadelMyApps,
  myPasskeys: ZitadelMyPasskeys,
  myDeletion: ZitadelMyDeletion,
  myDetails: ZitadelMyDetails,
  mySessions: ZitadelMySessions,
  logout: ZitadelLogout,
};

describeEdgeEntry(businessLocales);

describeEdgeRender((widget, props) => render(WIDGETS[widget], props));

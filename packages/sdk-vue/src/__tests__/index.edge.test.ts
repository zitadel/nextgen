import type { Component } from "vue";

import { describeEdgeEntry, describeEdgeRender } from "@zitadel/client-sdk-contract/client-edge";

import {
  ZitadelMyProfile,
  ZitadelMyDetails,
  ZitadelMyPassword,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  ZitadelMySessions,
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
  businessLocales,
} from "@zitadel/sdk-vue";
import { createSSRApp } from "vue";
import { renderToString } from "vue/server-renderer";

const render = async (component: Component, props: Record<string, string>): Promise<string> =>
  renderToString(createSSRApp(component, props));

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

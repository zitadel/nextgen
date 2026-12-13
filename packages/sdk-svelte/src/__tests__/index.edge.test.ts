import type { Component } from "svelte";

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
} from "@zitadel/sdk-svelte";
import { render as renderComponent } from "svelte/server";

const render = async <Props extends object>(
  component: Component<Props>,
  props: Props,
): Promise<string> => renderComponent(component, { props }).body;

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

import {
  describeSessionComponentsServerRender,
  RENDERED_CONTENT,
} from "@zitadel/client-sdk-contract/session-components-server-render";
import SessionComponentsHarness from "./SessionComponentsHarness.svelte";
import { render } from "svelte/server";
import { describe, expect, it } from "vitest";

import ZitadelLogin from "../lib/ZitadelLogin.svelte";
import ZitadelLogout from "../lib/ZitadelLogout.svelte";
import ZitadelSession from "../lib/ZitadelSession.svelte";
import ZitadelMyProfile from "../lib/ZitadelMyProfile.svelte";
import ZitadelMyDetails from "../lib/ZitadelMyDetails.svelte";
import ZitadelMyPassword from "../lib/ZitadelMyPassword.svelte";
import ZitadelMyAccounts from "../lib/ZitadelMyAccounts.svelte";
import ZitadelMyApps from "../lib/ZitadelMyApps.svelte";
import ZitadelMyPasskeys from "../lib/ZitadelMyPasskeys.svelte";
import ZitadelMyDeletion from "../lib/ZitadelMyDeletion.svelte";
import ZitadelMySessions from "../lib/ZitadelMySessions.svelte";
import {
  type ZitadelWidgetName,
  widgetNames,
  widgetTags,
  ZITADEL_MY_EVENT_HANDLERS,
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
} from "@zitadel/sdk-core/types";

import {
  describeServerRenderCases,
  describeServerStandardAttributes,
} from "@zitadel/client-sdk-contract/server-render";

/** The attributes of the first `<tag>` in server-rendered HTML. */
function serverAttributes(
  tag: string,
  component:
    | typeof ZitadelMyProfile
    | typeof ZitadelMyPassword
    | typeof ZitadelMyAccounts
    | typeof ZitadelMyApps
    | typeof ZitadelMyPasskeys
    | typeof ZitadelMyDeletion
    | typeof ZitadelMyDetails
    | typeof ZitadelMySessions
    | typeof ZitadelLogin
    | typeof ZitadelLogout
    | typeof ZitadelSession,
  props: Record<string, unknown>,
): Record<string, string> {
  const { body } = render(component as typeof ZitadelLogin, { props });
  const open = new RegExp(`<${tag}(\\s[^>]*)?>`).exec(body);
  expect(open, `<${tag}> missing from server HTML`).not.toBeNull();
  return Object.fromEntries(
    [...(open?.[1] ?? "").matchAll(/([a-z][\w-]*)(?:="([^"]*)")?/gi)].map((m) => [
      m[1]?.toLowerCase(),
      m[2] ?? "",
    ]),
  );
}

/** The attributes on the widget's element in the markup a server would send. */
async function renderAttributes(
  widget: ZitadelWidgetName,
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  return serverAttributes(
    widgetTags[widget],
    {
      login: ZitadelLogin,
      logout: ZitadelLogout,
      session: ZitadelSession,
      myPassword: ZitadelMyPassword,
      myAccounts: ZitadelMyAccounts,
      myApps: ZitadelMyApps,
      myPasskeys: ZitadelMyPasskeys,
      myDeletion: ZitadelMyDeletion,
      myProfile: ZitadelMyProfile,
      myDetails: ZitadelMyDetails,
      mySessions: ZitadelMySessions,
    }[widget],
    { ...props },
  );
}

describeSessionComponentsServerRender(async () => {
  return render(SessionComponentsHarness, { props: { beside: RENDERED_CONTENT } }).body;
});

describeServerRenderCases("svelte", renderAttributes);

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    myPassword: ZITADEL_MY_EVENT_HANDLERS,
    myAccounts: ZITADEL_MY_EVENT_HANDLERS,
    myApps: ZITADEL_MY_EVENT_HANDLERS,
    myPasskeys: ZITADEL_MY_EVENT_HANDLERS,
    myDeletion: ZITADEL_MY_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
    myProfile: ZITADEL_MY_EVENT_HANDLERS,
    myDetails: ZITADEL_MY_EVENT_HANDLERS,
    mySessions: ZITADEL_MY_EVENT_HANDLERS,
  };

  it.each(widgetNames)(
    "writes no property and no callback of the %s widget as an attribute",
    async (widget) => {
      const callbacks = Object.values(handlers[widget]);
      const properties = [
        "project",
        ...(widget === "login" || widget === "myProfile" ? ["locales"] : []),
        ...(widget === "login" || widget === "myDetails" ? ["locales"] : []),
        ...(widget === "login" || widget === "mySessions" ? ["locales"] : []),
        ...(widget === "login" || widget === "myPassword" ? ["locales"] : []),
        ...(widget === "login" || widget === "myAccounts" ? ["locales"] : []),
        ...(widget === "login" || widget === "myApps" ? ["locales"] : []),
        ...(widget === "login" || widget === "myPasskeys" ? ["locales"] : []),
        ...(widget === "login" || widget === "myDeletion" ? ["locales"] : []),
      ];
      const attributes = await renderAttributes(widget, {
        project: { projectId: "p1", proxyPath: "/px" },
        ...(widget === "login" || widget === "myProfile" ? { locales: { en: {} } } : {}),
        ...(widget === "login" || widget === "myDetails" ? { locales: { en: {} } } : {}),
        ...(widget === "login" || widget === "myPassword" ? { locales: { en: {} } } : {}),
        ...(widget === "login" || widget === "myAccounts" ? { locales: { en: {} } } : {}),
        ...(widget === "login" || widget === "myApps" ? { locales: { en: {} } } : {}),
        ...(widget === "login" || widget === "myPasskeys" ? { locales: { en: {} } } : {}),
        ...(widget === "login" || widget === "myDeletion" ? { locales: { en: {} } } : {}),
        ...(widget === "login" || widget === "mySessions" ? { locales: { en: {} } } : {}),
        ...Object.fromEntries(callbacks.map((name) => [name, () => undefined])),
      });

      for (const name of [...properties, ...callbacks]) {
        expect(attributes).not.toHaveProperty(name.toLowerCase());
      }
      expect(Object.values(attributes).join(" ")).not.toContain("object Object");
      expect(Object.values(attributes).join(" ")).not.toContain("function");
    },
  );
});

describeServerStandardAttributes(renderAttributes);

import {
  describeSessionComponentsServerRender,
  RENDERED_CONTENT,
} from "@zitadel/client-sdk-contract/session-components-server-render";
import {
  NESTED_CONTENT,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { ZitadelSignedIn, ZitadelSignedOut } from "../index";
import { renderToString } from "solid-js/web";
import { describe, expect, it } from "vitest";

import { ZitadelMyProfile, ZitadelLogin, ZitadelLogout, ZitadelSession } from "../index";
import { ZitadelMyDetails } from "../index";
import { ZitadelMyPassword } from "../index";
import { ZitadelMyAccounts } from "../index";
import { ZitadelMyApps } from "../index";
import { ZitadelMyPasskeys } from "../index";
import { ZitadelMyDeletion } from "../index";
import { ZitadelMySessions } from "../index";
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
function serverAttributes(tag: string, html: string): Record<string, string> {
  const open = new RegExp(`<${tag}(\\s[^>]*)?>`).exec(html);
  expect(open, `<${tag}> missing from server HTML`).not.toBeNull();
  return Object.fromEntries(
    [...(open?.[1] ?? "").matchAll(/([a-z][\w-]*)(?:="([^"]*)")?/gi)].map((m) => [
      m[1]?.toLowerCase(),
      m[2] ?? "",
    ]),
  );
}

const SDK = "solid";

const SignedInText = () => {
  return <>{SIGNED_IN_CONTENT}</>;
};

const SignedOutText = () => {
  return <>{SIGNED_OUT_CONTENT}</>;
};

describeSessionComponentsServerRender(async () => {
  return renderToString(() => (
    <>
      {RENDERED_CONTENT}
      <ZitadelSignedIn>
        <SignedInText />
        <ZitadelSignedOut>{NESTED_CONTENT}</ZitadelSignedOut>
      </ZitadelSignedIn>
      <ZitadelSignedOut>
        <SignedOutText />
        <ZitadelSignedIn>{NESTED_CONTENT}</ZitadelSignedIn>
      </ZitadelSignedOut>
    </>
  ));
});

describeServerRenderCases(SDK, renderAttributes);

/** The attributes on the widget's element in the markup a server would send. */
async function renderAttributes(
  widget: ZitadelWidgetName,
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  const Widget = {
    login: ZitadelLogin,
    logout: ZitadelLogout,
    session: ZitadelSession,
    myProfile: ZitadelMyProfile,
    myPassword: ZitadelMyPassword,
    myAccounts: ZitadelMyAccounts,
    myApps: ZitadelMyApps,
    myPasskeys: ZitadelMyPasskeys,
    myDeletion: ZitadelMyDeletion,
    myDetails: ZitadelMyDetails,
    mySessions: ZitadelMySessions,
  }[widget];
  return serverAttributes(
    widgetTags[widget],
    renderToString(() => <Widget {...props} />),
  );
}

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
    myPassword: ZITADEL_MY_EVENT_HANDLERS,
    myAccounts: ZITADEL_MY_EVENT_HANDLERS,
    myApps: ZITADEL_MY_EVENT_HANDLERS,
    myPasskeys: ZITADEL_MY_EVENT_HANDLERS,
    myDeletion: ZITADEL_MY_EVENT_HANDLERS,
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

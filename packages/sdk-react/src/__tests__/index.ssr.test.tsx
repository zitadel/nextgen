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
import type * as React from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, expectTypeOf, it } from "vitest";

import {
  ZitadelMyDetails,
  ZitadelMyProfile,
  ZitadelMyPassword,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  ZitadelMySessions,
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
} from "../index";
import {
  widgetNames,
  widgetTags,
  type ZitadelWidgetName,
  ZITADEL_MY_EVENT_HANDLERS,
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
} from "@zitadel/sdk-core/types";

import {
  describeServerRenderCases,
  describeServerStandardAttributes,
} from "@zitadel/client-sdk-contract/server-render";

const SDK = "react";

/** The attributes on the widget's element in the markup a server would send. */
async function renderAttributes(
  widget: ZitadelWidgetName,
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  const Widget = {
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
  }[widget] as React.ElementType;
  // This suite runs with no DOM, which is how the wrapper knows to write the markup out.
  const { tabindex, ...rest } = props;
  const html = renderToString(
    <Widget {...rest} {...(typeof tabindex === "string" ? { tabIndex: Number(tabindex) } : {})} />,
  );
  const tag = new RegExp(`<${widgetTags[widget]}\\b([^>]*)>`).exec(html);
  expect(tag, `<${widgetTags[widget]}> missing from server HTML`).not.toBeNull();
  const attributes: Record<string, string> = {};
  for (const match of (tag?.[1] ?? "").matchAll(/([^\s=]+)(?:="([^"]*)")?/g)) {
    // HTML attribute names are case-insensitive: React writes `tabIndex` as is.
    attributes[match[1]!.toLowerCase()] = match[2] ?? "";
  }
  return attributes;
}

const SignedInText = () => {
  return <>{SIGNED_IN_CONTENT}</>;
};

const SignedOutText = () => {
  return <>{SIGNED_OUT_CONTENT}</>;
};

describeSessionComponentsServerRender(async () => {
  return renderToString(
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
    </>,
  );
});

it.each([ZitadelSignedIn, ZitadelSignedOut])(
  "%o returns a type that TypeScript 5.0 and every @types/react 18 know",
  (component) => {
    expectTypeOf(component).returns.toEqualTypeOf<React.ReactElement>();
  },
);

describeServerRenderCases(SDK, renderAttributes);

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
        ...(widget === "login" ||
        widget === "myProfile" ||
        widget === "myDetails" ||
        widget === "myPassword" ||
        widget === "myAccounts" ||
        widget === "myApps" ||
        widget === "myPasskeys" ||
        widget === "myDeletion" ||
        widget === "mySessions"
          ? ["locales"]
          : []),
      ];
      const attributes = await renderAttributes(widget, {
        project: { projectId: "p1", proxyPath: "/px" },
        ...(widget === "login" ||
        widget === "myProfile" ||
        widget === "myDetails" ||
        widget === "myPassword" ||
        widget === "myAccounts" ||
        widget === "myApps" ||
        widget === "myPasskeys" ||
        widget === "myDeletion" ||
        widget === "mySessions"
          ? { locales: { en: {} } }
          : {}),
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

describe("the language of the logout and session widgets", () => {
  it.each(["logout", "session"] as const)(
    "writes the lang of the %s widget into the server markup",
    async (widget) => {
      const attributes = await renderAttributes(widget, {
        project: { projectId: "p1", proxyPath: "/px" },
        lang: "de",
      });

      expect(attributes.lang).toBe("de");
    },
  );
});

describeServerStandardAttributes(renderAttributes);

import type * as React from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { ZitadelAccount, ZitadelLogin, ZitadelLogout, ZitadelSession } from "../index";
import {
  widgetNames,
  type ZitadelWidgetName,
  ZITADEL_ACCOUNT_EVENT_HANDLERS,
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
    account: ZitadelAccount,
    logout: ZitadelLogout,
  }[widget] as React.ElementType;
  // This suite runs with no DOM, which is how the wrapper knows to write the markup out.
  const { tabindex, ...rest } = props;
  const html = renderToString(
    <Widget {...rest} {...(typeof tabindex === "string" ? { tabIndex: Number(tabindex) } : {})} />,
  );
  const tag = new RegExp(`<zitadel-${widget}\\b([^>]*)>`).exec(html);
  expect(tag, `<zitadel-${widget}> missing from server HTML`).not.toBeNull();
  const attributes: Record<string, string> = {};
  for (const match of (tag?.[1] ?? "").matchAll(/([^\s=]+)(?:="([^"]*)")?/g)) {
    // HTML attribute names are case-insensitive: React writes `tabIndex` as is.
    attributes[match[1]!.toLowerCase()] = match[2] ?? "";
  }
  return attributes;
}

describeServerRenderCases(SDK, renderAttributes);

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
    account: ZITADEL_ACCOUNT_EVENT_HANDLERS,
  };

  it.each(widgetNames)(
    "writes no property and no callback of the %s widget as an attribute",
    async (widget) => {
      const callbacks = Object.values(handlers[widget]);
      const properties = ["project", ...(widget === "login" ? ["locales"] : [])];
      const attributes = await renderAttributes(widget, {
        project: { projectId: "p1", proxyPath: "/px" },
        ...(widget === "login" ? { locales: { en: {} } } : {}),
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

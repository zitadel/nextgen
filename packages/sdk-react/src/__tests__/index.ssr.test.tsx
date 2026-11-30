import type * as React from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { ZitadelLogin, ZitadelLogout, ZitadelSession } from "../index";

import {
  describeServerRenderCases,
  describeServerStandardAttributes,
} from "@zitadel/client-sdk-contract/server-render";

const SDK = "react";

/** The attributes on the widget's element in the markup a server would send. */
async function renderAttributes(
  widget: "login" | "session" | "logout",
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  const Widget = {
    login: ZitadelLogin,
    session: ZitadelSession,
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
  it("leaves the properties and the callbacks out of the server markup", async () => {
    const attributes = await renderAttributes("login", {
      project: { projectId: "p1", proxyPath: "/px" },
      locales: { en: {} },
      onFlowStep: () => undefined,
    });
    for (const name of ["locales", "onflowstep"]) {
      expect(attributes).not.toHaveProperty(name);
    }
    expect(Object.values(attributes).join(" ")).not.toContain("object Object");
  });
});

describeServerStandardAttributes(renderAttributes);

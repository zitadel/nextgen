import {
  describeSessionComponentsServerRender,
  RENDERED_CONTENT,
} from "@zitadel/client-sdk-contract/session-components-server-render";
import { SessionChildrenHarness } from "./session-children-harness";
import { SessionComponentsHarness } from "./session-components-harness";
import { $, component$, useSignal, type JSXOutput } from "@qwik.dev/core";
import { renderToString } from "@qwik.dev/core/server";
import { createDocument } from "@qwik.dev/core/testing";
import { describe, expect, it } from "vitest";

import {
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
  ZitadelSignedIn,
  ZitadelMyProfile,
} from "../index";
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

/**
 * Renders on the server, as Qwik Router does, and returns the attributes of the
 * first `<tag>` in the HTML. This is what the browser parses before any client
 * binder runs, so the widget must be fully configured by these alone.
 */
async function serverAttributes(
  tag: string,
  jsx: Parameters<typeof renderToString>[0],
): Promise<Record<string, string>> {
  const { html } = await renderToString(jsx, { containerTagName: "div" });
  const open = new RegExp(`<${tag}(\\s[^>]*)?>`).exec(html);
  expect(open, `<${tag}> missing from server HTML`).not.toBeNull();
  return Object.fromEntries(
    [...(open?.[1] ?? "").matchAll(/([a-z][\w-]*)(?:="([^"]*)")?/gi)].map((m) => [
      m[1]?.toLowerCase(),
      m[2] ?? "",
    ]),
  );
}

const SDK = "qwik";

describeSessionComponentsServerRender(async () => {
  const { html } = await renderToString(<SessionComponentsHarness beside={RENDERED_CONTENT} />, {
    containerTagName: "div",
  });
  const document = createDocument({ html });
  for (const script of Array.from(document.querySelectorAll("script"))) {
    script.remove();
  }
  return document.body.innerHTML;
});

describe("a server render of the session components with an app's children", () => {
  it.each(["Profile", "Admin", "inner", "painted", "Sign in"])(
    "completes, and leaves %s out of the HTML",
    async (content) => {
      const { html } = await renderToString(<SessionChildrenHarness beside={RENDERED_CONTENT} />, {
        containerTagName: "div",
      });

      expect(html).toContain(RENDERED_CONTENT);
      expect(html).not.toContain(content);
    },
  );
});

describe("a session component passed to another component in a prop", () => {
  const Layout = component$((props: { header: JSXOutput }) => {
    const open = useSignal(true);
    return (
      <header>
        <button
          type="button"
          onClick$={() => {
            open.value = !open.value;
          }}
        >
          Menu
        </button>
        {open.value ? props.header : null}
      </header>
    );
  });
  const Page = component$(() => {
    return (
      <Layout
        header={
          <ZitadelSignedIn>
            <a href="/profile">Profile</a>
          </ZitadelSignedIn>
        }
      />
    );
  });

  it("fails the server render, the documented limit", async () => {
    await expect(renderToString(<Page />, { containerTagName: "div" })).rejects.toThrow(/Q34/);
  });
});

describeServerRenderCases(SDK, renderAttributes);

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
    myProfile: ZITADEL_MY_EVENT_HANDLERS,
    myPassword: ZITADEL_MY_EVENT_HANDLERS,
    myAccounts: ZITADEL_MY_EVENT_HANDLERS,
    myApps: ZITADEL_MY_EVENT_HANDLERS,
    myPasskeys: ZITADEL_MY_EVENT_HANDLERS,
    myDeletion: ZITADEL_MY_EVENT_HANDLERS,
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
        ...Object.fromEntries(callbacks.map((name) => [name, $(() => undefined)])),
      });

      for (const name of [...properties, ...callbacks]) {
        expect(attributes).not.toHaveProperty(name.toLowerCase());
      }
      expect(Object.values(attributes).join(" ")).not.toContain("object Object");
      expect(Object.values(attributes).join(" ")).not.toContain("function");
    },
  );
});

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
  const { tabindex, ...rest } = props;
  return serverAttributes(
    widgetTags[widget],
    <Widget {...rest} {...(typeof tabindex === "string" ? { tabIndex: Number(tabindex) } : {})} />,
  );
}

describeServerStandardAttributes(renderAttributes);

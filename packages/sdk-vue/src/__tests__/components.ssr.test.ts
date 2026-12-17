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
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";
import { describe, expect, it } from "vitest";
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

import ZitadelLogin from "../components/ZitadelLogin";
import ZitadelLogout from "../components/ZitadelLogout";
import ZitadelSession from "../components/ZitadelSession";
import ZitadelMyProfile from "../components/ZitadelMyProfile";
import ZitadelMyDetails from "../components/ZitadelMyDetails";
import ZitadelMyPassword from "../components/ZitadelMyPassword";
import ZitadelMyAccounts from "../components/ZitadelMyAccounts";
import ZitadelMyApps from "../components/ZitadelMyApps";
import ZitadelMyPasskeys from "../components/ZitadelMyPasskeys";
import ZitadelMyDeletion from "../components/ZitadelMyDeletion";
import ZitadelMySessions from "../components/ZitadelMySessions";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

/**
 * Renders a widget on the server, as a Vue SSR app does, and reads the attributes of its
 * element from the HTML.
 *
 * The node project has no DOM, so the markup is parsed with a pattern over the first opening
 * tag rather than by the browser. This is what the browser parses before hydration, so the
 * widget must be fully configured by these attributes alone.
 *
 * @param tag - The custom element tag to read the attributes of.
 * @param component - The Vue wrapper to render.
 * @param props - The props to render the wrapper with.
 * @returns The attributes of the first `<tag>`, keyed by lower-cased name.
 * @throws When the server HTML holds no `<tag>`.
 */
async function serverAttributes(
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
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  const html = await renderToString(
    createSSRApp({
      render: () => {
        return h(component as typeof ZitadelLogin, { ...props });
      },
    }),
  );
  const open = new RegExp(`<${tag}(\\s[^>]*)?>`).exec(html);
  expect(open, `<${tag}> missing from server HTML`).not.toBeNull();
  return Object.fromEntries(
    [...(open?.[1] ?? "").matchAll(/([^\s=]+)(?:="([^"]*)")?/g)].map((m) => {
      return [m[1]?.toLowerCase(), m[2] ?? ""];
    }),
  );
}

/**
 * Renders one widget by its name on the server and reads its element's attributes.
 *
 * @param widget - The name of the widget to render.
 * @param props - The props to render the wrapper with.
 * @returns The attributes on the widget's element in the markup a server would send.
 */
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
    props,
  );
}

const SignedInText = () => {
  return SIGNED_IN_CONTENT;
};

const SignedOutText = () => {
  return SIGNED_OUT_CONTENT;
};

describeSessionComponentsServerRender(async () => {
  return renderToString(
    createSSRApp({
      render: () => {
        return [
          RENDERED_CONTENT,
          h(ZitadelSignedIn, null, {
            default: () => {
              return [
                h(SignedInText),
                h(ZitadelSignedOut, null, { default: () => NESTED_CONTENT }),
              ];
            },
          }),
          h(ZitadelSignedOut, null, {
            default: () => {
              return [
                h(SignedOutText),
                h(ZitadelSignedIn, null, { default: () => NESTED_CONTENT }),
              ];
            },
          }),
        ];
      },
    }),
  );
});

describeServerRenderCases("vue", renderAttributes);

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
        ...Object.fromEntries(
          callbacks.map((name) => {
            return [name, () => undefined];
          }),
        ),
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

describe("server-rendered widget config, framework specifics", () => {
  it.each([
    [
      "ZitadelLogin",
      ZitadelLogin,
      {
        project,
        variant: "page",
        theme: "dark",
        lang: "de",
      },
    ],
    ["ZitadelLogout", ZitadelLogout, { project, theme: "dark" }],
    [
      "ZitadelSession",
      ZitadelSession,
      {
        project,
        variant: "page",
        theme: "dark",
        heading: "Hi",
        logoutLabel: "Bye",
      },
    ],
  ] as const)("%s binds no key with the prefix without a DOM", (_name, component, props) => {
    const renderFn = (
      component as unknown as {
        setup: (p: unknown, ctx: unknown) => () => { props: Record<string, unknown> };
      }
    ).setup(props, {
      attrs: {},
      emit: () => {},
      expose: () => {},
      slots: {},
    });
    const keys = Object.keys(renderFn().props);

    expect(keys.filter((key) => key.startsWith("^"))).toEqual([]);
    expect(keys).toContain(_name === "ZitadelLogout" ? "theme" : "variant");
  });
});

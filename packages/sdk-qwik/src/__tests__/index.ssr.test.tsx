import { $ } from "@qwik.dev/core";
import { renderToString } from "@qwik.dev/core/server";
import { describe, expect, it } from "vitest";

import { ZitadelLogin, ZitadelLogout, ZitadelSession } from "../index";
import {
  type ZitadelWidgetName,
  widgetNames,
  widgetTags,
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
} from "@zitadel/sdk-core/types";

import {
  describeServerRenderCases,
  describeServerStandardAttributes,
} from "@zitadel/client-sdk-contract/server-render";

const project = {
  projectId: "proj-test",
  proxyPath: "/__nextgen",
  url: "http://auth.test",
  publishableKey: "pk_test_123",
};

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

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
  };

  it.each(widgetNames)(
    "writes no property and no callback of the %s widget as an attribute",
    async (widget) => {
      const callbacks = Object.values(handlers[widget]);
      const properties = ["project", ...(widget === "login" ? ["locales"] : [])];
      const attributes = await renderAttributes(widget, {
        project: { projectId: "p1", proxyPath: "/px" },
        ...(widget === "login" ? { locales: { en: {} } } : {}),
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

describeServerRenderCases(SDK, renderAttributes);

describe("server-rendered widget config, framework specifics", () => {
  it("puts the login config into the server markup", async () => {
    const attrs = await serverAttributes(
      widgetTags.login,
      <ZitadelLogin
        project={project}
        purpose="register"
        postSignInUrl="/profile"
        flowName="signup"
        suppressHeader
        suppressPasswordToggle
        resumeFlowId="flow_123"
        variant="page"
        theme="dark"
        lang="de"
      />,
    );

    expect(attrs).toMatchObject({
      "project-id": "proj-test",
      "proxy-path": "/__nextgen",
      url: "http://auth.test",
      "publishable-key": "pk_test_123",
      purpose: "register",
      "post-sign-in-url": "/profile",
      "flow-name": "signup",
      "suppress-header": "",
      "suppress-password-toggle": "",
      "resume-flow-id": "flow_123",
      variant: "page",
      theme: "dark",
      lang: "de",
    });
  });

  it("omits a null resume handle", async () => {
    const attrs = await serverAttributes(
      widgetTags.login,
      <ZitadelLogin project={project} resumeFlowId={null} />,
    );

    expect(attrs).not.toHaveProperty("resume-flow-id");
  });

  it("puts the logout config into the server markup", async () => {
    const attrs = await serverAttributes(
      widgetTags.logout,
      <ZitadelLogout project={project} postSignOutUrl="/login" theme="dark" />,
    );

    expect(attrs).toMatchObject({
      "project-id": "proj-test",
      "proxy-path": "/__nextgen",
      "publishable-key": "pk_test_123",
      "post-sign-out-url": "/login",
      theme: "dark",
    });
  });

  it("puts the session config into the server markup", async () => {
    const attrs = await serverAttributes(
      widgetTags.session,
      <ZitadelSession
        project={project}
        postSignOutUrl="/login"
        heading="Hi"
        logoutLabel="Leave"
        variant="page"
        theme="light"
        suppressHeader
      />,
    );

    expect(attrs).toMatchObject({
      "project-id": "proj-test",
      "proxy-path": "/__nextgen",
      "publishable-key": "pk_test_123",
      "post-sign-out-url": "/login",
      heading: "Hi",
      "logout-label": "Leave",
      variant: "page",
      theme: "light",
      "suppress-header": "",
    });
  });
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
  }[widget];
  const { tabindex, ...rest } = props;
  return serverAttributes(
    widgetTags[widget],
    <Widget {...rest} {...(typeof tabindex === "string" ? { tabIndex: Number(tabindex) } : {})} />,
  );
}

describeServerStandardAttributes(renderAttributes);

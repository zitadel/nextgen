/** @jsxImportSource remix/component */
import {
  describeSessionComponentsServerRender,
  RENDERED_CONTENT,
} from "@zitadel/client-sdk-contract/session-components-server-render";
import {
  NESTED_CONTENT,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import type { Handle } from "remix/component";
import { renderToString } from "remix/component/server";
import { describe, expect, it } from "vitest";

import {
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
  ZitadelSignedIn,
  ZitadelSignedOut,
} from "../components";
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

const SDK = "remix";

function SignedInText(_handle: Handle) {
  return () => <>{SIGNED_IN_CONTENT}</>;
}

function SignedOutText(_handle: Handle) {
  return () => <>{SIGNED_OUT_CONTENT}</>;
}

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
  }[widget];
  return serverAttributes(
    widgetTags[widget],
    await renderToString(<Widget {...(props as object)} />),
  );
}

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

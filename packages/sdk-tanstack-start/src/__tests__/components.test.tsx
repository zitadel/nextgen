import { configureZitadel } from "@zitadel/api/config";
import * as sdkReact from "@zitadel/sdk-react";
import { act, createElement, createRef, type ElementType } from "react";
import { createRoot, hydrateRoot, type Root } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import * as tanstackReact from "../components";
import { ZitadelLogin, ZitadelLogout, ZitadelSession } from "../components";
import type {
  ZitadelLoginConfig,
  ZitadelLogoutConfig,
  ZitadelSessionConfig,
} from "@zitadel/sdk-core/types";
import { widgetTags } from "@zitadel/sdk-core/types";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const project = configureZitadel({ projectId: "proj_1", proxyPath: "/__nextgen" });

let container: HTMLDivElement;
let root: Root | undefined;

beforeEach(() => {
  container = document.createElement("div");
  document.body.append(container);
});

afterEach(async () => {
  await act(async () => root?.unmount());
  root = undefined;
  container.remove();
});

async function settle(): Promise<void> {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 20));
  });
}

function titleOf(root: ParentNode): string {
  return (
    root.querySelector(widgetTags.login)?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent ?? ""
  );
}

const register = () =>
  createElement(ZitadelLogin, {
    project,
    purpose: "register",
    variant: "page",
  });

describe("@zitadel/sdk-tanstack-start/components", () => {
  it.each([
    ["ZitadelLogin", ZitadelLogin],
    ["ZitadelLogout", ZitadelLogout],
    ["ZitadelSession", ZitadelSession],
  ])("renders no %s markup on the server", (_name, Widget) => {
    expect(renderToString(createElement(Widget as ElementType, { project }))).toBe("");
  });

  it("binds the props before the hydrated widget starts", async () => {
    container.innerHTML = renderToString(register());
    await act(async () => {
      root = hydrateRoot(container, register());
    });
    await settle();

    const element = container.querySelector(widgetTags.login);
    expect([element?.purpose, element?.variant]).toEqual(["register", "page"]);
  });

  it("shows the register step once hydrated", async () => {
    container.innerHTML = renderToString(register());
    await act(async () => {
      root = hydrateRoot(container, register());
    });
    await settle();

    await vi.waitFor(() => expect(titleOf(container)).toContain("Create your account"));
  });

  it("shows the register step on a client-only render", async () => {
    await act(async () => {
      root = createRoot(container);
      root.render(register());
    });

    await vi.waitFor(() => expect(titleOf(container)).toContain("Create your account"));
  });

  it.each([
    ["ZitadelLogin", ZitadelLogin, widgetTags.login],
    ["ZitadelLogout", ZitadelLogout, widgetTags.logout],
    ["ZitadelSession", ZitadelSession, widgetTags.session],
  ])("forwards a ref on %s to the element", async (_name, Widget, tag) => {
    const ref = createRef<HTMLElement>();
    await act(async () => {
      root = createRoot(container);
      root.render(createElement(Widget as ElementType, { project, ref }));
    });

    expect(ref.current?.localName).toBe(tag);
  });

  it.each([
    ["ZitadelLogin", ZitadelLogin],
    ["ZitadelLogout", ZitadelLogout],
    ["ZitadelSession", ZitadelSession],
  ])("keeps the %s display name", (name, Widget) => {
    expect(Widget.displayName).toBe(name);
  });

  it("exports businessLocales as the very object @zitadel/sdk-react exports", () => {
    expect(tanstackReact.businessLocales).toBeDefined();
    expect(tanstackReact.businessLocales).toBe(sdkReact.businessLocales);
  });

  it.each([
    ["ZitadelLogin", tanstackReact.ZitadelLogin, sdkReact.ZitadelLogin],
    ["ZitadelLogout", tanstackReact.ZitadelLogout, sdkReact.ZitadelLogout],
    ["ZitadelSession", tanstackReact.ZitadelSession, sdkReact.ZitadelSession],
  ])("defines %s itself, as a client-only wrapper of the @zitadel/sdk-react one", (_n, own, ui) => {
    expect(own).toBeDefined();
    expect(own).not.toBe(ui);
  });

  it("exports exactly the widget values the standard requires", () => {
    expect(Object.keys(tanstackReact).sort()).toEqual([
      "ZitadelLogin",
      "ZitadelLogout",
      "ZitadelSession",
      "businessLocales",
      "getSession",
      "sessionStore",
      "useSession",
      "useUser",
      "userStore",
    ]);
  });

  it("re-exports the session helpers @zitadel/sdk-react ships", () => {
    expect(tanstackReact.useSession).toBe(sdkReact.useSession);
    expect(tanstackReact.getSession).toBe(sdkReact.getSession);
    expect(tanstackReact.sessionStore).toBe(sdkReact.sessionStore);
    expect(tanstackReact.useUser).toBe(sdkReact.useUser);
    expect(tanstackReact.userStore).toBe(sdkReact.userStore);
  });
});

const loginConfig: Required<ZitadelLoginConfig> = {
  project,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  variant: "page",
  theme: "dark",
  suppressHeader: true,
  suppressPasswordToggle: true,
  purpose: "register",
  flowName: "parity-flow",
  postSignInUrl: "/parity-after-login",
  forcePostSignInUrl: true,
  resumeFlowId: "flow_parity",
  locales: { en: { "identifier.title": "Parity" } },
  lang: "de",
};

const sessionConfig: Required<ZitadelSessionConfig> = {
  project,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  postSignOutUrl: "/parity-after-sign-out",
  heading: "Parity heading",
  logoutLabel: "Parity sign out",
  variant: "page",
  theme: "dark",
  suppressHeader: true,
};

const logoutConfig: Required<ZitadelLogoutConfig> = {
  project,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  postSignOutUrl: "/parity-after-sign-out",
  theme: "dark",
};

const elementValues = (el: object, config: object): Record<string, unknown> =>
  Object.fromEntries(Object.keys(config).map((key) => [key, (el as Record<string, unknown>)[key]]));

describe("wrapper config parity", () => {
  it.each([
    ["ZitadelLoginConfig", widgetTags.login, ZitadelLogin, loginConfig],
    ["ZitadelSessionConfig", widgetTags.session, ZitadelSession, sessionConfig],
    ["ZitadelLogoutConfig", widgetTags.logout, ZitadelLogout, logoutConfig],
  ])("forwards every %s key to <%s>", async (_name, tag, Widget, config) => {
    await act(async () => {
      root = createRoot(container);
      root.render(createElement(Widget as ElementType, config));
    });

    expect(elementValues(container.querySelector(tag) as Element, config)).toEqual(config);
  });
});

import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";
import { configureZitadel } from "@zitadel/api/config";
import * as sdkReact from "@zitadel/sdk-react";
import { act, createElement, createRef, type ElementType } from "react";
import { createRoot, hydrateRoot, type Root } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect } from "vitest";

import * as tanstackReact from "../components";
import { ZitadelMyProfile, ZitadelLogin, ZitadelLogout, ZitadelSession } from "../components";
import { ZitadelMyDetails } from "../components";
import { ZitadelMyPassword } from "../components";
import { ZitadelMyAccounts } from "../components";
import { ZitadelMyApps } from "../components";
import { ZitadelMyPasskeys } from "../components";
import { ZitadelMyDeletion } from "../components";
import { ZitadelMySessions } from "../components";
import {
  elementValues,
  firstStepShown,
  handleWins,
  loginConfig,
  logoutConfig,
  sessionConfig,
} from "./config-parity";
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

/**
 * Reads the title of the step the rendered login widget shows.
 *
 * @param root - The node the widget was rendered into.
 * @returns The text of the widget's card title, or an empty string when none is shown yet.
 */
function titleOf(root: ParentNode): string {
  return (
    root
      .querySelector(widgetTags.login)
      ?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent?.trim() ?? ""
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
    ["ZitadelMyProfile", ZitadelMyProfile],
    ["ZitadelMyDetails", ZitadelMyDetails],
    ["ZitadelMyPassword", ZitadelMyPassword],
    ["ZitadelMyAccounts", ZitadelMyAccounts],
    ["ZitadelMyApps", ZitadelMyApps],
    ["ZitadelMyPasskeys", ZitadelMyPasskeys],
    ["ZitadelMyDeletion", ZitadelMyDeletion],
    ["ZitadelMySessions", ZitadelMySessions],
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

    await expect.poll(() => titleOf(container)).toBe("Create your account");
  });

  it("shows the register step on a client-only render", async () => {
    await act(async () => {
      root = createRoot(container);
      root.render(register());
    });

    await expect.poll(() => titleOf(container)).toBe("Create your account");
  });

  it.each([
    ["ZitadelLogin", ZitadelLogin, widgetTags.login],
    ["ZitadelLogout", ZitadelLogout, widgetTags.logout],
    ["ZitadelSession", ZitadelSession, widgetTags.session],
    ["ZitadelMyProfile", ZitadelMyProfile, widgetTags.myProfile],
    ["ZitadelMyDetails", ZitadelMyDetails, widgetTags.myDetails],
    ["ZitadelMyPassword", ZitadelMyPassword, widgetTags.myPassword],
    ["ZitadelMyAccounts", ZitadelMyAccounts, widgetTags.myAccounts],
    ["ZitadelMyApps", ZitadelMyApps, widgetTags.myApps],
    ["ZitadelMyPasskeys", ZitadelMyPasskeys, widgetTags.myPasskeys],
    ["ZitadelMyDeletion", ZitadelMyDeletion, widgetTags.myDeletion],
    ["ZitadelMySessions", ZitadelMySessions, widgetTags.mySessions],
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
    ["ZitadelMyProfile", ZitadelMyProfile],
    ["ZitadelMyDetails", ZitadelMyDetails],
    ["ZitadelMyPassword", ZitadelMyPassword],
    ["ZitadelMyAccounts", ZitadelMyAccounts],
    ["ZitadelMyApps", ZitadelMyApps],
    ["ZitadelMyPasskeys", ZitadelMyPasskeys],
    ["ZitadelMyDeletion", ZitadelMyDeletion],
    ["ZitadelMySessions", ZitadelMySessions],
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
    ["ZitadelMyProfile", tanstackReact.ZitadelMyProfile, sdkReact.ZitadelMyProfile],
    ["ZitadelMyDetails", tanstackReact.ZitadelMyDetails, sdkReact.ZitadelMyDetails],
    ["ZitadelMyPassword", tanstackReact.ZitadelMyPassword, sdkReact.ZitadelMyPassword],
    ["ZitadelMyAccounts", tanstackReact.ZitadelMyAccounts, sdkReact.ZitadelMyAccounts],
    ["ZitadelMyApps", tanstackReact.ZitadelMyApps, sdkReact.ZitadelMyApps],
    ["ZitadelMyPasskeys", tanstackReact.ZitadelMyPasskeys, sdkReact.ZitadelMyPasskeys],
    ["ZitadelMyDeletion", tanstackReact.ZitadelMyDeletion, sdkReact.ZitadelMyDeletion],
    ["ZitadelMySessions", tanstackReact.ZitadelMySessions, sdkReact.ZitadelMySessions],
  ])("defines %s itself, as a client-only wrapper of the @zitadel/sdk-react one", (_n, own, ui) => {
    expect(own).toBeDefined();
    expect(own).not.toBe(ui);
  });

  it("exports exactly the widget values the standard requires", () => {
    expect(Object.keys(tanstackReact).sort()).toEqual([
      "ZitadelLogin",
      "ZitadelLogout",
      "ZitadelMyAccounts",
      "ZitadelMyApps",
      "ZitadelMyDeletion",
      "ZitadelMyDetails",
      "ZitadelMyPasskeys",
      "ZitadelMyPassword",
      "ZitadelMyProfile",
      "ZitadelMySessions",
      "ZitadelSession",
      "ZitadelSignedIn",
      "ZitadelSignedOut",
      "businessLocales",
      "sessionStore",
      "signIn",
      "signOut",
      "useMyAccessTokens",
      "useMyConsents",
      "useMyIdentityLinks",
      "useMyPasskeys",
      "useMyPasswordState",
      "useMyProfile",
      "useMySessionDetails",
      "useMySessions",
      "useMyTeams",
      "useMyUserSchema",
      "useSession",
      "useUser",
      "userStore",
    ]);
  });

  it("re-exports the session helpers @zitadel/sdk-react ships", () => {
    expect(tanstackReact.useSession).toBe(sdkReact.useSession);
    expect(tanstackReact.sessionStore).toBe(sdkReact.sessionStore);
    expect(tanstackReact.useUser).toBe(sdkReact.useUser);
    expect(tanstackReact.userStore).toBe(sdkReact.userStore);
  });

  it("re-exports signIn and signOut from the UI SDK, not a copy", () => {
    expect(tanstackReact.signIn).toBe(sdkReact.signIn);
    expect(tanstackReact.signOut).toBe(sdkReact.signOut);
  });

  it("re-exports the session components @zitadel/sdk-react ships", () => {
    expect(tanstackReact.ZitadelSignedIn).toBe(sdkReact.ZitadelSignedIn);
    expect(tanstackReact.ZitadelSignedOut).toBe(sdkReact.ZitadelSignedOut);
  });
});

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    await act(async () => {
      root = createRoot(container);
      root.render(createElement(ZitadelLogin, loginConfig));
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    await firstStepShown(el!);
    expect(elementValues(el!, loginConfig)).toEqual({ ...loginConfig, ...handleWins });
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", async () => {
    await act(async () => {
      root = createRoot(container);
      root.render(createElement(ZitadelSession, sessionConfig));
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual({ ...sessionConfig, ...handleWins });
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", async () => {
    await act(async () => {
      root = createRoot(container);
      root.render(createElement(ZitadelLogout, logoutConfig));
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual({ ...logoutConfig, ...handleWins });
  });
  it("re-exports the self hooks from the UI SDK, not a copy", () => {
    expect(tanstackReact.useMyProfile).toBe(sdkReact.useMyProfile);
    expect(tanstackReact.useMyUserSchema).toBe(sdkReact.useMyUserSchema);
    expect(tanstackReact.useMySessionDetails).toBe(sdkReact.useMySessionDetails);
    expect(tanstackReact.useMySessions).toBe(sdkReact.useMySessions);
    expect(tanstackReact.useMyPasskeys).toBe(sdkReact.useMyPasskeys);
    expect(tanstackReact.useMyIdentityLinks).toBe(sdkReact.useMyIdentityLinks);
    expect(tanstackReact.useMyConsents).toBe(sdkReact.useMyConsents);
    expect(tanstackReact.useMyPasswordState).toBe(sdkReact.useMyPasswordState);
    expect(tanstackReact.useMyAccessTokens).toBe(sdkReact.useMyAccessTokens);
    expect(tanstackReact.useMyTeams).toBe(sdkReact.useMyTeams);
  });
});

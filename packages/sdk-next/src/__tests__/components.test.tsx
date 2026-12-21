import { act, render, waitFor } from "@testing-library/react";
import { it } from "@zitadel/api-mock/vitest-browser";
import * as ui from "@zitadel/sdk-react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { describe, expect } from "vitest";

import { configureZitadel } from "../client";
import * as entry from "../components";
import { ZitadelLogin } from "../components";
import componentsSource from "../components.ts?raw";

describe("the components entry", () => {
  it("is a client entry", () => {
    expect(componentsSource.startsWith('"use client"')).toBe(true);
  });

  it("keeps the project and the locales through hydration", async () => {
    const project = configureZitadel({ projectId: "proj-1", proxyPath: "/__nextgen" });
    const locales = { en: { "identifier.title": "Welcome back" } };
    const widget = <ZitadelLogin project={project} locales={locales} purpose="login" />;
    const container = document.createElement("div");
    container.innerHTML = renderToString(widget);
    document.body.append(container);

    await act(async () => {
      hydrateRoot(container, widget);
    });

    const element = container.querySelector("zitadel-login");
    expect(element?.getAttribute("project-id")).toBe("proj-1");
    expect(element?.getAttribute("proxy-path")).toBe("/__nextgen");
    expect(element).toHaveProperty("locales", locales);
    expect(element?.getAttribute("locales")).toBeNull();
    container.remove();
  });

  it("shows the register step once hydrated", async () => {
    const project = configureZitadel({ projectId: "proj-1", proxyPath: "/__nextgen" });
    const widget = <ZitadelLogin project={project} purpose="register" />;
    const container = document.createElement("div");
    container.innerHTML = renderToString(widget);
    document.body.append(container);

    await act(async () => {
      hydrateRoot(container, widget);
    });

    await waitFor(() =>
      expect(container.querySelector("zitadel-login")?.shadowRoot?.textContent).toContain(
        "Create your account",
      ),
    );
    container.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const project = configureZitadel({ projectId: "proj-1", proxyPath: "/__nextgen" });
    const { container } = render(<ZitadelLogin project={project} purpose="register" />);

    await waitFor(() =>
      expect(container.querySelector("zitadel-login")?.shadowRoot?.textContent).toContain(
        "Create your account",
      ),
    );
  });
});

describe("@zitadel/sdk-next/components", () => {
  it("re-exports the widgets @zitadel/sdk-react ships", () => {
    expect(entry.ZitadelLogin).toBe(ui.ZitadelLogin);
    expect(entry.ZitadelLogout).toBe(ui.ZitadelLogout);
    expect(entry.ZitadelSession).toBe(ui.ZitadelSession);
    expect(entry.ZitadelMyProfile).toBe(ui.ZitadelMyProfile);
    expect(entry.ZitadelMyDetails).toBe(ui.ZitadelMyDetails);
    expect(entry.ZitadelMyPassword).toBe(ui.ZitadelMyPassword);
    expect(entry.ZitadelMyAccounts).toBe(ui.ZitadelMyAccounts);
    expect(entry.ZitadelMyApps).toBe(ui.ZitadelMyApps);
    expect(entry.ZitadelMyPasskeys).toBe(ui.ZitadelMyPasskeys);
    expect(entry.ZitadelMyDeletion).toBe(ui.ZitadelMyDeletion);
    expect(entry.ZitadelMySessions).toBe(ui.ZitadelMySessions);
    expect(entry.ZitadelSignedIn).toBe(ui.ZitadelSignedIn);
    expect(entry.ZitadelSignedOut).toBe(ui.ZitadelSignedOut);
  });

  it("re-exports the helpers @zitadel/sdk-react ships", () => {
    expect(entry.configureZitadel).toBe(ui.configureZitadel);
    expect(entry.businessLocales).toBe(ui.businessLocales);
  });

  it("re-exports the session helpers the UI SDK ships", () => {
    expect(entry.useSession).toBe(ui.useSession);
    expect(entry.sessionStore).toBe(ui.sessionStore);
    expect(entry.useUser).toBe(ui.useUser);
    expect(entry.userStore).toBe(ui.userStore);
  });

  it("re-exports signIn and signOut from the UI SDK, not a copy", () => {
    expect(entry.signIn).toBe(ui.signIn);
    expect(entry.signOut).toBe(ui.signOut);
  });

  it("exports nothing besides the widgets and the helpers", () => {
    expect(Object.keys(entry).sort()).toEqual([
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
      "configureZitadel",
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
  it("re-exports the self hooks from the UI SDK, not a copy", () => {
    expect(entry.useMyProfile).toBe(ui.useMyProfile);
    expect(entry.useMyUserSchema).toBe(ui.useMyUserSchema);
    expect(entry.useMySessionDetails).toBe(ui.useMySessionDetails);
    expect(entry.useMySessions).toBe(ui.useMySessions);
    expect(entry.useMyPasskeys).toBe(ui.useMyPasskeys);
    expect(entry.useMyIdentityLinks).toBe(ui.useMyIdentityLinks);
    expect(entry.useMyConsents).toBe(ui.useMyConsents);
    expect(entry.useMyPasswordState).toBe(ui.useMyPasswordState);
    expect(entry.useMyAccessTokens).toBe(ui.useMyAccessTokens);
    expect(entry.useMyTeams).toBe(ui.useMyTeams);
  });
});

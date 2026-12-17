import { render } from "@qwik.dev/core";
import { it } from "@zitadel/api-mock/vitest-browser";
import * as ui from "@zitadel/sdk-qwik";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { widgetTags } from "@zitadel/sdk-core/types";
import { describe, expect, vi } from "vitest";

import * as entry from "../components";
import { ZitadelLogin } from "../components";

describe("@zitadel/sdk-qwik-router/components", () => {
  it("re-exports the widgets @zitadel/sdk-qwik ships", () => {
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

  it("re-exports the helpers @zitadel/sdk-qwik ships", () => {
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
});

describe("the widgets @zitadel/sdk-qwik-router/components re-exports", () => {
  const titleOf = (root: ParentNode): string | undefined =>
    root
      .querySelector(widgetTags.login)
      ?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent?.trim();

  const renderWidget = async (jsx: Parameters<typeof render>[1]): Promise<HTMLElement> => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    await render(host, jsx);
    return host;
  };

  it("shows the register step on a client-only render", async () => {
    const project = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });

    const host = await renderWidget(<ZitadelLogin project={project} purpose="register" />);

    await vi.waitFor(() => expect(titleOf(host)).toBe("Create your account"));
    host.remove();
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

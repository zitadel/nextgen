import { it } from "@zitadel/api-mock/vitest-browser";
import * as ui from "@zitadel/sdk-svelte";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { widgetTags } from "@zitadel/sdk-core/types";
import { mount, unmount } from "svelte";
import { describe, expect, vi } from "vitest";

import * as entry from "../components";
import { ZitadelLogin } from "../components";

describe("@zitadel/sdk-sveltekit/components", () => {
  it("re-exports the widgets @zitadel/sdk-svelte ships", () => {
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

  it("re-exports the helpers @zitadel/sdk-svelte ships", () => {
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

describe("the widgets @zitadel/sdk-sveltekit/components re-exports", () => {
  const titleOf = (host: HTMLElement): string | undefined =>
    host
      .querySelector(widgetTags.login)
      ?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent?.trim();

  it("shows the register step on a client-only render", async () => {
    const project = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);

    const app = mount(ZitadelLogin, {
      target: host,
      props: {
        project,
        purpose: "register",
      },
    });

    await vi.waitFor(() => expect(titleOf(host)).toBe("Create your account"));
    await unmount(app);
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

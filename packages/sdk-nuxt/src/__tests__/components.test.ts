import { render } from "@testing-library/vue";
import * as ui from "@zitadel/sdk-vue";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { widgetTags } from "@zitadel/sdk-core/types";
import { describe, expect, it, vi } from "vitest";

import * as entry from "../components";
import { ZitadelLogin } from "../components";

describe("@zitadel/sdk-nuxt/components", () => {
  it("re-exports the widgets @zitadel/sdk-vue ships", () => {
    expect(entry.ZitadelLogin).toBe(ui.ZitadelLogin);
    expect(entry.ZitadelLogout).toBe(ui.ZitadelLogout);
    expect(entry.ZitadelSession).toBe(ui.ZitadelSession);
  });

  it("re-exports the helpers @zitadel/sdk-vue ships", () => {
    expect(entry.configureZitadel).toBe(ui.configureZitadel);
    expect(entry.businessLocales).toBe(ui.businessLocales);
  });

  it("re-exports the session helpers the UI SDK ships", () => {
    expect(entry.useSession).toBe(ui.useSession);
    expect(entry.getSession).toBe(ui.getSession);
    expect(entry.sessionStore).toBe(ui.sessionStore);
    expect(entry.useUser).toBe(ui.useUser);
    expect(entry.userStore).toBe(ui.userStore);
  });

  it("exports nothing besides the widgets and the helpers", () => {
    expect(Object.keys(entry).sort()).toEqual([
      "ZitadelLogin",
      "ZitadelLogout",
      "ZitadelSession",
      "businessLocales",
      "configureZitadel",
      "getSession",
      "sessionStore",
      "useSession",
      "useUser",
      "userStore",
    ]);
  });
});

describe("the widgets @zitadel/sdk-nuxt/components re-exports", () => {
  const titleOf = (host: Element): string | undefined =>
    host
      .querySelector(widgetTags.login)
      ?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent?.trim();

  it("shows the register step on a client-only render", async () => {
    const project = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });

    const { container, unmount } = render(ZitadelLogin, {
      props: {
        project,
        purpose: "register",
      },
    });

    await vi.waitFor(() => expect(titleOf(container)).toBe("Create your account"));
    unmount();
  });
});

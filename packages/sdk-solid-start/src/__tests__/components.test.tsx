import { render, waitFor } from "@solidjs/testing-library";
import * as ui from "@zitadel/sdk-solid";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { widgetTags } from "@zitadel/sdk-core/types";
import { describe, expect, it } from "vitest";

import manifest from "../../package.json";
import * as entry from "../components";
import { ZitadelLogin } from "../components";

describe("@zitadel/sdk-solid-start/components", () => {
  it("re-exports the widgets @zitadel/sdk-solid ships", () => {
    expect(entry.ZitadelLogin).toBe(ui.ZitadelLogin);
    expect(entry.ZitadelLogout).toBe(ui.ZitadelLogout);
    expect(entry.ZitadelSession).toBe(ui.ZitadelSession);
  });

  it("re-exports the helpers @zitadel/sdk-solid ships", () => {
    expect(entry.configureZitadel).toBe(ui.configureZitadel);
    expect(entry.businessLocales).toBe(ui.businessLocales);
  });

  it("re-exports the session helpers @zitadel/sdk-solid ships", () => {
    expect(entry.createSession).toBe(ui.createSession);
    expect(entry.getSession).toBe(ui.getSession);
    expect(entry.sessionStore).toBe(ui.sessionStore);
    expect(entry.createUser).toBe(ui.createUser);
    expect(entry.userStore).toBe(ui.userStore);
  });

  it("exports nothing besides the widgets and the helpers", () => {
    expect(Object.keys(entry).sort()).toEqual([
      "ZitadelLogin",
      "ZitadelLogout",
      "ZitadelSession",
      "businessLocales",
      "configureZitadel",
      "createSession",
      "createUser",
      "getSession",
      "sessionStore",
      "userStore",
    ]);
  });

  it("declares the solid export condition on its package entry", () => {
    const entry = (manifest.exports as Record<string, Record<string, string>>)["./components"];

    expect(entry?.import).toBeDefined();
    expect(entry?.solid).toBe(entry?.import);
  });
});

describe("the widgets @zitadel/sdk-solid-start/components re-exports", () => {
  const titleOf = (root: ParentNode): string | undefined =>
    root
      .querySelector(widgetTags.login)
      ?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent?.trim();

  it("shows the register step on a client-only render", async () => {
    const project = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });

    const { container, unmount } = render(() => (
      <ZitadelLogin project={project} purpose="register" />
    ));

    await waitFor(() => expect(titleOf(container)).toBe("Create your account"));
    unmount();
  });
});

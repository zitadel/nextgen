import { it } from "@zitadel/api-mock/vitest-browser";
import { businessLocales } from "@zitadel/components";
import { configureZitadel } from "@zitadel/sdk-core/config";
import * as session from "@zitadel/sdk-core/session";
import { widgetTags } from "@zitadel/sdk-core/types";
import { describe, expect, vi } from "vitest";

import * as entry from "../components";

describe("@zitadel/sdk-astro/components", () => {
  it("re-exports the setup helpers, not a copy", () => {
    expect(entry.configureZitadel).toBe(configureZitadel);
    expect(entry.businessLocales).toBe(businessLocales);
  });

  it("re-exports the shared session stores and actions, not a copy", () => {
    expect(entry.sessionStore).toBe(session.sessionStore);
    expect(entry.userStore).toBe(session.userStore);
    expect(entry.signIn).toBe(session.signIn);
    expect(entry.signOut).toBe(session.signOut);
  });

  it("re-exports onSignedIn and onSignedOut from the UI SDK, not a copy", () => {
    expect(entry.onSignedIn).toBe(session.onSignedIn);
    expect(entry.onSignedOut).toBe(session.onSignedOut);
  });

  it("exports no hook and no wrapper component, only helpers", () => {
    expect(Object.keys(entry).sort()).toEqual([
      "businessLocales",
      "configureZitadel",
      "onSignedIn",
      "onSignedOut",
      "sessionStore",
      "signIn",
      "signOut",
      "userStore",
    ]);
  });
});

describe("the elements @zitadel/sdk-astro/components registers", () => {
  const titleOf = (host: HTMLElement): string | undefined =>
    host
      .querySelector(widgetTags.login)
      ?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent?.trim();

  it("shows the register step in a plain <zitadel-login> tag", async () => {
    const project = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    host.innerHTML = `<${widgetTags.login} purpose="register"></${widgetTags.login}>`;
    (host.querySelector(widgetTags.login) as HTMLElement & { project?: unknown }).project = project;
    document.body.appendChild(host);

    try {
      await vi.waitFor(() => expect(titleOf(host)).toBe("Create your account"), {
        timeout: 30_000,
      });
    } finally {
      host.remove();
    }
  });
});

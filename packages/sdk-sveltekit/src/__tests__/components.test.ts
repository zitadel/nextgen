import * as ui from "@zitadel/sdk-svelte";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { widgetTags } from "@zitadel/sdk-core/types";
import { mount, unmount } from "svelte";
import { describe, expect, it, vi } from "vitest";

import * as entry from "../components";
import { ZitadelLogin } from "../components";

const VALUES = [
  "ZitadelLogin",
  "ZitadelLogout",
  "ZitadelSession",
  "configureZitadel",
  "businessLocales",
] as const;

const entryExports = entry as Record<string, unknown>;
const uiExports = ui as Record<string, unknown>;

describe("@zitadel/sdk-sveltekit/components", () => {
  it.each(VALUES)("exports %s as the very object @zitadel/sdk-svelte exports", (name) => {
    expect(entryExports[name]).toBeDefined();
    expect(entryExports[name]).toBe(uiExports[name]);
  });

  it("exports no value that @zitadel/sdk-svelte does not", () => {
    expect(Object.keys(entryExports).filter((name) => !(name in uiExports))).toEqual([]);
  });

  it("exports exactly the widget values the standard requires", () => {
    expect(Object.keys(entryExports).sort()).toEqual([...VALUES].sort());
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
});

import { render } from "@testing-library/vue";
import * as ui from "@zitadel/sdk-vue";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { widgetTags } from "@zitadel/sdk-core/types";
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

describe("@zitadel/sdk-nuxt/components", () => {
  it.each(VALUES)("exports %s as the very object @zitadel/sdk-vue exports", (name) => {
    expect(entryExports[name]).toBeDefined();
    expect(entryExports[name]).toBe(uiExports[name]);
  });

  it("exports no value that @zitadel/sdk-vue does not", () => {
    expect(Object.keys(entryExports).filter((name) => !(name in uiExports))).toEqual([]);
  });

  it("exports exactly the widget values the standard requires", () => {
    expect(Object.keys(entryExports).sort()).toEqual([...VALUES].sort());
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

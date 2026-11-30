import { render } from "@qwik.dev/core";
import * as ui from "@zitadel/sdk-qwik";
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

describe("@zitadel/sdk-qwik-router/components", () => {
  it.each(VALUES)("exports %s as the very object @zitadel/sdk-qwik exports", (name) => {
    expect(entryExports[name]).toBeDefined();
    expect(entryExports[name]).toBe(uiExports[name]);
  });

  it("exports no value that @zitadel/sdk-qwik does not", () => {
    expect(Object.keys(entryExports).filter((name) => !(name in uiExports))).toEqual([]);
  });

  it("exports exactly the widget values the standard requires", () => {
    expect(Object.keys(entryExports).sort()).toEqual([...VALUES].sort());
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
});

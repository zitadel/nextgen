import { render, waitFor } from "@solidjs/testing-library";
import * as ui from "@zitadel/sdk-solid";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { widgetTags } from "@zitadel/sdk-core/types";
import { describe, expect, it } from "vitest";

import manifest from "../../package.json";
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

describe("@zitadel/sdk-solid-start/components", () => {
  it.each(VALUES)("exports %s as the very object @zitadel/sdk-solid exports", (name) => {
    expect(entryExports[name]).toBeDefined();
    expect(entryExports[name]).toBe(uiExports[name]);
  });

  it("exports no value that @zitadel/sdk-solid does not", () => {
    expect(Object.keys(entryExports).filter((name) => !(name in uiExports))).toEqual([]);
  });

  it("exports exactly the widget values the standard requires", () => {
    expect(Object.keys(entryExports).sort()).toEqual([...VALUES].sort());
  });
  it("declares the solid export condition on its package entry", () => {
    const exports = manifest.exports as Record<string, Record<string, string>>;
    expect(exports["./components"]?.solid).toBe(exports["./components"]?.import);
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

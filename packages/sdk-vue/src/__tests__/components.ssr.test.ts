import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";
import { describe, expect, it } from "vitest";

import ZitadelLogin from "../components/ZitadelLogin";
import ZitadelLogout from "../components/ZitadelLogout";
import ZitadelSession from "../components/ZitadelSession";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

describe("server-rendered markup carries no force-attribute prefix", () => {
  it.each([
    [
      "ZitadelLogin",
      ZitadelLogin,
      {
        project,
        variant: "page",
        theme: "dark",
        lang: "de",
      },
      ['variant="page"', 'theme="dark"', 'lang="de"'],
    ],
    ["ZitadelLogout", ZitadelLogout, { project, theme: "dark" }, ['theme="dark"']],
    [
      "ZitadelSession",
      ZitadelSession,
      {
        project,
        variant: "page",
        theme: "dark",
        heading: "Hi",
        logoutLabel: "Bye",
      },
      ['variant="page"', 'theme="dark"', 'heading="Hi"', 'logout-label="Bye"'],
    ],
  ] as const)("%s", async (_name, component, props, expected) => {
    const html = await renderToString(
      createSSRApp({ render: () => h(component as typeof ZitadelLogin, props) }),
    );

    for (const attribute of expected) {
      expect(html).toContain(attribute);
    }
    expect(html).not.toContain("^");
  });

  it.each([
    [
      "ZitadelLogin",
      ZitadelLogin,
      {
        project,
        variant: "page",
        theme: "dark",
        lang: "de",
      },
    ],
    ["ZitadelLogout", ZitadelLogout, { project, theme: "dark" }],
    [
      "ZitadelSession",
      ZitadelSession,
      {
        project,
        variant: "page",
        theme: "dark",
        heading: "Hi",
        logoutLabel: "Bye",
      },
    ],
  ] as const)("%s binds no key with the prefix without a DOM", (_name, component, props) => {
    const renderFn = (
      component as unknown as {
        setup: (p: unknown, ctx: unknown) => () => { props: Record<string, unknown> };
      }
    ).setup(props, {
      attrs: {},
      emit: () => {},
      expose: () => {},
    });
    const keys = Object.keys(renderFn().props);

    expect(keys.filter((key) => key.startsWith("^"))).toEqual([]);
    expect(keys).toContain(_name === "ZitadelLogout" ? "theme" : "variant");
  });
});

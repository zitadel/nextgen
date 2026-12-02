import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import { render, waitFor } from "@testing-library/svelte";
import { applyTerminalResume } from "@zitadel/api-mock";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { businessLocales as componentsBusinessLocales } from "@zitadel/components";
import {
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
  type ZitadelLoginConfig,
  type ZitadelLogoutConfig,
  type ZitadelSessionConfig,
  type ZitadelWidgetTag,
  type ZitadelWidgetName,
  widgetTags,
} from "@zitadel/sdk-core/types";
import { hydrate, unmount } from "svelte";
import { commands } from "vitest/browser";
import { afterEach, describe, expect, expectTypeOf } from "vitest";

import { businessLocales } from "../lib/index";
import type { ZitadelLoginProps, ZitadelLogoutProps, ZitadelSessionProps } from "../lib/types";
import ZitadelLogin from "../lib/ZitadelLogin.svelte";
import ZitadelLogout from "../lib/ZitadelLogout.svelte";
import ZitadelSession from "../lib/ZitadelSession.svelte";

import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";
import type { ComponentProps } from "svelte";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../lib/index";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

function widgetIn<Tag extends ZitadelWidgetTag>(
  root: ParentNode,
  tag: Tag,
): HTMLElementTagNameMap[Tag] {
  const element = root.querySelector(tag);
  if (!element) {
    throw new Error(`no <${tag}> was rendered`);
  }
  return element;
}

describeSharedConfigHelpers(sdk);

describe("the exported props types describe what the components accept", () => {
  it("ZitadelLoginProps is accepted by ZitadelLogin", () => {
    type Accepted = ComponentProps<typeof ZitadelLogin>;

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = ComponentProps<typeof ZitadelLogout>;

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = ComponentProps<typeof ZitadelSession>;

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("ZitadelLogin", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(ZitadelLogin, {
      props: { project, purpose: "login" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(ZitadelLogin, {
      props: { projectId: "proj-test", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards resumeFlowId to the widget", () => {
    const { container } = render(ZitadelLogin, {
      props: { project, resumeFlowId: "flow_123" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("flow_123");
  });

  it("reads a null resumeFlowId as no handle", () => {
    const { container } = render(ZitadelLogin, {
      props: { project, resumeFlowId: null },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("");
  });

  it("forwards locales and lang to the widget", () => {
    const locales = { en: { "identifier.title": "Welcome back" } };
    const { container } = render(ZitadelLogin, {
      props: {
        project,
        locales,
        lang: "de",
      },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.locales).toBe(locales);
    expect(el!.lang).toBe("de");
  });

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = render(ZitadelLogin, {
        props: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      document.body.append(output);
      container
        .querySelector(widgetTags.login)
        ?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
      output.remove();
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { component, container } = render(ZitadelLogin, {
      props: { project, purpose: "login" },
    });
    const el = component.getElement();
    expect(el?.tagName.toLowerCase()).toBe(widgetTags.login);
    expect(el).toBe(container.querySelector(widgetTags.login));
  });
});

describe("ZitadelLogout", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(ZitadelLogout, { props: { project } });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(ZitadelLogout, {
      props: { projectId: "proj-test", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = render(ZitadelLogout, {
        props: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      document.body.append(output);
      container
        .querySelector(widgetTags.logout)
        ?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
      output.remove();
    },
  );

  it("passes an async callback's promise to the event's waitUntil", async () => {
    const output = document.createElement("output");
    document.body.append(output);
    const { container } = render(ZitadelLogout, {
      props: {
        project,
        onSignout: () =>
          Promise.resolve().then(() => {
            output.textContent = "signed out";
          }),
      },
    });
    const el = widgetIn(container, widgetTags.logout);
    await new Promise((resolve) => {
      el.dispatchEvent(
        new CustomEvent("zitadel-signout", {
          detail: { waitUntil: resolve },
        }),
      );
    });
    expect(output.textContent).toBe("signed out");
    output.remove();
  });

  it("gives the ref the rendered widget element", () => {
    const { component, container } = render(ZitadelLogout, {
      props: { project },
    });
    const el = component.getElement();
    expect(el?.tagName.toLowerCase()).toBe(widgetTags.logout);
    expect(el).toBe(container.querySelector(widgetTags.logout));
  });
});

describe("ZitadelSession", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(ZitadelSession, { props: { project } });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(ZitadelSession, {
      props: { projectId: "proj-test", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards the surface variant/theme", () => {
    const { container } = render(ZitadelSession, {
      props: {
        project,
        variant: "page",
        theme: "light",
        suppressHeader: true,
      },
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.variant).toBe("page");
    expect(el!.theme).toBe("light");
    expect(el!.suppressHeader).toBe(true);
  });

  it.each(Object.entries(ZITADEL_SESSION_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = render(ZitadelSession, {
        props: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      document.body.append(output);
      container
        .querySelector(widgetTags.session)
        ?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
      output.remove();
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { component, container } = render(ZitadelSession, {
      props: { project },
    });
    const el = component.getElement();
    expect(el?.tagName.toLowerCase()).toBe(widgetTags.session);
    expect(el).toBe(container.querySelector(widgetTags.session));
  });
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = configureZitadel({
      projectId: "proj-keyed",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    });
    const { container } = render(ZitadelLogin, { props: { project: keyedProject } });
    const el = widgetIn(container, widgetTags.login);

    expect(el.project).toBe(keyedProject);
    // The first spec in this file to wait for a rendered step, so it pays the widget's cold
    // first render (LiquidJS, the locale, the mock flow), which outruns waitFor's 1 s default
    // on a loaded CI runner. 4 s stays inside the project's 5 s per-test budget.
    await waitFor(() => expect(el.shadowRoot?.textContent).toContain("Sign in"), {
      timeout: 4_000,
    });
  });
});

describe("businessLocales", () => {
  it("re-exports the business copy overlay from @zitadel/components", () => {
    expect(businessLocales).toBe(componentsBusinessLocales);
  });
});

const parityProject = { projectId: "proj-parity", proxyPath: "/__parity" };

const loginConfig: Required<ZitadelLoginConfig> = {
  project: parityProject,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  variant: "page",
  theme: "dark",
  suppressHeader: true,
  suppressPasswordToggle: true,
  purpose: "register",
  flowName: "parity-flow",
  postSignInUrl: "/parity-after-login",
  forcePostSignInUrl: true,
  resumeFlowId: "flow_parity",
  locales: { en: { "identifier.title": "Parity" } },
  lang: "de",
};

const sessionConfig: Required<ZitadelSessionConfig> = {
  project: parityProject,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  postSignOutUrl: "/parity-after-sign-out",
  heading: "Parity heading",
  logoutLabel: "Parity sign out",
  variant: "page",
  theme: "dark",
  suppressHeader: true,
};

const logoutConfig: Required<ZitadelLogoutConfig> = {
  project: parityProject,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  postSignOutUrl: "/parity-after-sign-out",
  theme: "dark",
};

const elementValues = (el: object, config: object): Record<string, unknown> =>
  Object.fromEntries(Object.keys(config).map((key) => [key, (el as Record<string, unknown>)[key]]));

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", () => {
    const { container } = render(ZitadelLogin, { props: { ...loginConfig } });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(elementValues(el!, loginConfig)).toEqual(loginConfig);
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = render(ZitadelSession, { props: { ...sessionConfig } });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual(sessionConfig);
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = render(ZitadelLogout, { props: { ...logoutConfig } });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual(logoutConfig);
  });
});

describe("unset props keep the element's defaults", () => {
  it.each([
    ["heading", "Signed in as"],
    ["logoutLabel", "Sign out"],
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
  ] as const)("ZitadelSession keeps the default %s", (prop, expected) => {
    const { container } = render(ZitadelSession, { props: { project } });

    expect(widgetIn(container, widgetTags.session)[prop]).toBe(expected);
  });

  it.each([
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
    ["lang", ""],
    ["suppressPasswordToggle", false],
  ] as const)("ZitadelLogin keeps the default %s", (prop, expected) => {
    const { container } = render(ZitadelLogin, { props: { project } });

    expect(widgetIn(container, widgetTags.login)[prop]).toBe(expected);
  });

  it("ZitadelLogout keeps the default theme", () => {
    const { container } = render(ZitadelLogout, { props: { project } });

    expect(widgetIn(container, widgetTags.logout).theme).toBe("");
  });
});

describe("props that become unset restore the element's defaults", () => {
  it.each([
    ["heading", "Custom", "Signed in as"],
    ["logoutLabel", "Leave", "Sign out"],
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
  ] as const)("ZitadelSession restores the default %s", async (prop, given, expected) => {
    const { container, rerender } = render(ZitadelSession, { props: { project, [prop]: given } });
    const el = widgetIn(container, widgetTags.session);
    expect(el[prop]).toBe(given);

    await rerender({ [prop]: undefined });

    expect(el[prop]).toBe(expected);
  });

  it.each([
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
    ["lang", "de", ""],
    ["suppressPasswordToggle", true, false],
  ] as const)("ZitadelLogin restores the default %s", async (prop, given, expected) => {
    const { container, rerender } = render(ZitadelLogin, { props: { project, [prop]: given } });
    const el = widgetIn(container, widgetTags.login);
    expect(el[prop]).toBe(given);

    await rerender({ [prop]: undefined });

    expect(el[prop]).toBe(expected);
  });

  it("ZitadelLogout restores the default theme", async () => {
    const { container, rerender } = render(ZitadelLogout, { props: { project, theme: "light" } });
    const el = widgetIn(container, widgetTags.logout);
    expect(el.theme).toBe("light");

    await rerender({ theme: undefined });

    expect(el.theme).toBe("");
  });
});

describe("hydrating a server-rendered login", () => {
  afterEach(() => {
    _resetConfigForTesting();
  });

  it("shows the register step once hydrated", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const markup = await commands.renderServerLogin({
      project: globalProject,
      purpose: "register",
    });
    expect(markup).not.toContain("[object Object]");
    host.innerHTML = markup;

    const app = hydrate(ZitadelLogin, {
      target: host,
      props: { project: globalProject, purpose: "register" },
    });

    const widget = widgetIn(host, widgetTags.login);
    await waitFor(() => expect(widget.shadowRoot?.textContent).toContain("Create your account"));
    await unmount(app);
    host.remove();
  });

  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      resumeFlowId: "flow_123",
    });
    const rendered = widgetIn(host, widgetTags.login);
    expect(rendered.getAttribute("resume-flow-id")).toBe("flow_123");

    const app = hydrate(ZitadelLogin, {
      target: host,
      props: { project: globalProject, resumeFlowId: "flow_123" },
    });

    await waitFor(() => expect(rendered.shadowRoot?.textContent).toContain("Sign in"));
    expect(widgetIn(host, widgetTags.login)).toBe(rendered);
    await unmount(app);
    host.remove();
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const completed: unknown[] = [];
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      resumeFlowId: "flow_123",
    });

    const app = hydrate(ZitadelLogin, {
      target: host,
      props: {
        project: globalProject,
        resumeFlowId: "flow_123",
        onFlowComplete: (detail: unknown) => {
          completed.push(detail);
        },
      },
    });

    await waitFor(() => expect(completed).toHaveLength(1));
    expect(completed[0]).toBeTruthy();
    await unmount(app);
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const { container } = render(ZitadelLogin, {
      props: { project: globalProject, purpose: "register" },
    });

    await waitFor(() =>
      expect(widgetIn(container, widgetTags.login).shadowRoot?.textContent).toContain(
        "Create your account",
      ),
    );
  });
});

type ForwardedAttributes = {
  class: string;
  style: string;
  id: string;
  title: string;
  slot: string;
  hidden: boolean;
  role: "region";
  tabindex: number;
  "aria-label": string;
};

type WidgetProps = {
  login: ZitadelLoginProps;
  logout: ZitadelLogoutProps;
  session: ZitadelSessionProps;
};

const staleOnRemoval: readonly string[] = ["title"];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
  configureZitadel(project);
  const propsOf = ({ style, hidden, ...rest }: Attributes) => {
    const declarations = typeof style === "string" ? Object.entries(cssProperties(style)) : [];
    return {
      ...rest,
      ...(hidden === undefined ? {} : { hidden: hidden === "" }),
      ...(declarations.length === 0
        ? {}
        : { style: declarations.map(([property, value]) => `${property}: ${value}`).join("; ") }),
    };
  };
  const props = propsOf(attributes);
  const { container, component, rerender } = {
    login: () => render(ZitadelLogin, { props }),
    logout: () => render(ZitadelLogout, { props }),
    session: () => render(ZitadelSession, { props }),
  }[widget]();
  return {
    container,
    ref: () => component.getElement(),
    update: async (next: Attributes) => {
      const removed = Object.fromEntries(Object.keys(attributes).map((name) => [name, undefined]));
      await rerender({ ...removed, ...propsOf(next) });
    },
  };
}

afterEach(() => {
  _resetConfigForTesting();
});

describeStandardAttributes<ForwardedAttributes, WidgetProps>({
  it,
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

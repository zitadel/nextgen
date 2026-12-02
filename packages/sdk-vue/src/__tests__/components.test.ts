import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import { render, waitFor } from "@testing-library/vue";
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
  widgetNames,
  widgetTags,
} from "@zitadel/sdk-core/types";
import { afterEach, describe, expect, expectTypeOf } from "vitest";
import { createSSRApp, defineComponent, h, nextTick, shallowRef, type Ref } from "vue";
import { renderToString } from "vue/server-renderer";

import ZitadelLogin from "../components/ZitadelLogin";
import ZitadelLogout from "../components/ZitadelLogout";
import ZitadelSession from "../components/ZitadelSession";
import { widgetHandlers } from "../components/events";
import { businessLocales } from "../index";

import {
  describeServerRenderCases,
  describeServerStandardAttributes,
} from "@zitadel/client-sdk-contract/server-render";
import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";
import type { ZitadelLoginProps, ZitadelLogoutProps, ZitadelSessionProps } from "../types";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../index";

function mountWithInstanceRef(
  child: typeof ZitadelLogin | typeof ZitadelLogout | typeof ZitadelSession,
): {
  captured: Ref<{ element: HTMLElement | null } | null>;
  container: Element;
} {
  const captured = shallowRef<{ element: HTMLElement | null } | null>(null);
  const parent = defineComponent({
    setup: () => () => h(child, { ref: captured, project }),
  });
  const { container } = render(parent);
  return { captured, container };
}

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };
const handle = {
  projectId: "proj-handle",
  proxyPath: "/__handle",
  url: "https://auth.example.com",
};

async function serverRender(
  component: typeof ZitadelLogin | typeof ZitadelLogout | typeof ZitadelSession,
  props: Record<string, unknown>,
): Promise<Element> {
  const html = await renderToString(createSSRApp({ render: () => h(component, props) }));
  const host = document.createElement("div");
  host.innerHTML = html;
  return host.firstElementChild!;
}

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
    type Accepted = InstanceType<typeof ZitadelLogin>["$props"];

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = InstanceType<typeof ZitadelLogout>["$props"];

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = InstanceType<typeof ZitadelSession>["$props"];

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("widgetHandlers", () => {
  it("runs a .once handler once even when the listener is a new function each render", () => {
    const attrs: Record<string, unknown> = {};
    const handlerFor = widgetHandlers(attrs);
    const calls: string[] = [];

    attrs.onSignoutOnce = () => calls.push("first");
    handlerFor<unknown>("onSignout", undefined)?.({});
    attrs.onSignoutOnce = () => calls.push("second");
    handlerFor<unknown>("onSignout", undefined)?.({});

    expect(calls).toEqual(["first"]);
  });

  it("runs a plain and a .once listener on the same event, the once one only once", () => {
    const calls: string[] = [];
    const attrs: Record<string, unknown> = { onSignoutOnce: () => calls.push("once") };
    const handlerFor = widgetHandlers(attrs);
    const declared = () => calls.push("plain");

    handlerFor<unknown>("onSignout", declared)?.({});
    handlerFor<unknown>("onSignout", declared)?.({});

    expect(calls).toEqual(["plain", "once", "plain"]);
  });

  it("hands back the declared prop itself when no .once listener is bound", () => {
    const declared = () => undefined;

    expect(widgetHandlers({})<unknown>("onSignout", declared)).toBe(declared);
  });
});

describe("ZitadelLogin", () => {
  it("keeps the properties the client render assigns", () => {
    const { container } = render(ZitadelLogin, { props: { project: handle } });
    const el = widgetIn(container, widgetTags.login);
    expect(el!.project).toBe(handle);
  });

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
    expect(Object.keys(ZitadelLogin.props)).toContain("resumeFlowId");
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
    expect(el!.locales).toEqual(locales);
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
      container.append(output);
      container
        .querySelector(widgetTags.login)
        ?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { captured, container } = mountWithInstanceRef(ZitadelLogin);
    const element = captured.value!.element;
    expect(element).not.toBeNull();
    expect(element!.tagName.toLowerCase()).toBe(widgetTags.login);
    expect(element).toBe(container.querySelector(widgetTags.login));
  });
});

describe("ZitadelLogout", () => {
  it("keeps the properties the client render assigns", () => {
    const { container } = render(ZitadelLogout, { props: { project: handle } });
    const el = widgetIn(container, widgetTags.logout);
    expect(el!.project).toBe(handle);
  });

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
      container.append(output);
      container
        .querySelector(widgetTags.logout)
        ?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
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
    const { captured, container } = mountWithInstanceRef(ZitadelLogout);
    const element = captured.value!.element;
    expect(element).not.toBeNull();
    expect(element!.tagName.toLowerCase()).toBe(widgetTags.logout);
    expect(element).toBe(container.querySelector(widgetTags.logout));
  });
});

describe("ZitadelSession", () => {
  it("keeps the properties the client render assigns", () => {
    const { container } = render(ZitadelSession, { props: { project: handle } });
    const el = widgetIn(container, widgetTags.session);
    expect(el!.project).toBe(handle);
  });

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
      container.append(output);
      container
        .querySelector(widgetTags.session)
        ?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { captured, container } = mountWithInstanceRef(ZitadelSession);
    const element = captured.value!.element;
    expect(element).not.toBeNull();
    expect(element!.tagName.toLowerCase()).toBe(widgetTags.session);
    expect(element).toBe(container.querySelector(widgetTags.session));
  });
});

describe("hydrating a server-rendered login", () => {
  afterEach(() => {
    _resetConfigForTesting();
  });

  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const app = () =>
      createSSRApp({
        render: () => h(ZitadelLogin, { project: globalProject, resumeFlowId: "flow_123" }),
      });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await renderToString(app());
    const rendered = widgetIn(host, widgetTags.login);
    expect(rendered.getAttribute("resume-flow-id")).toBe("flow_123");

    app().mount(host);

    await waitFor(() => expect(rendered.shadowRoot?.textContent).toContain("Sign in"));
    expect(widgetIn(host, widgetTags.login)).toBe(rendered);
    host.remove();
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const completed: unknown[] = [];
    const app = () =>
      createSSRApp({
        render: () =>
          h(ZitadelLogin, {
            project: globalProject,
            resumeFlowId: "flow_123",
            onFlowComplete: (detail: unknown) => {
              completed.push(detail);
            },
          }),
      });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await renderToString(app());

    app().mount(host);

    await waitFor(() => expect(completed).toHaveLength(1));
    expect(completed[0]).toBeTruthy();
    host.remove();
  });

  it("runs a .once listener exactly once", async () => {
    applyTerminalResume();
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const completed: unknown[] = [];
    // A template's `@flow-complete.once="h"` compiles to this one prop and no `onFlowComplete`,
    // so the component has to resolve it itself.
    const app = () =>
      createSSRApp({
        render: () =>
          h(ZitadelLogin, {
            project: globalProject,
            resumeFlowId: "flow_123",
            onFlowCompleteOnce: (detail: unknown) => {
              completed.push(detail);
            },
          }),
      });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await renderToString(app());

    app().mount(host);

    await waitFor(() => expect(completed).toHaveLength(1));
    widgetIn(host, widgetTags.login).dispatchEvent(
      new CustomEvent("zitadel-flow-complete", { detail: { behavior: "none" } }),
    );

    expect(completed).toHaveLength(1);
    host.remove();
  });

  it("shows the register step once hydrated", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const app = () =>
      createSSRApp({
        render: () => h(ZitadelLogin, { project: globalProject, purpose: "register" }),
      });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await renderToString(app());

    app().mount(host);

    const widget = widgetIn(host, widgetTags.login);
    await waitFor(() => expect(widget.shadowRoot?.textContent).toContain("Create your account"));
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
    await waitFor(() => expect(el.shadowRoot?.textContent).toContain("Sign in"));
  });
});

describe("businessLocales", () => {
  it("re-exports the business copy overlay from @zitadel/components", () => {
    expect(businessLocales).toBe(componentsBusinessLocales);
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

const loginConfig: Required<ZitadelLoginConfig> = {
  project,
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
  project,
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
  project,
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
    expect(Object.keys(ZitadelLogin.props)).toEqual(
      expect.arrayContaining(Object.keys(loginConfig)),
    );
    expect(elementValues(el!, loginConfig)).toEqual(loginConfig);
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = render(ZitadelSession, { props: { ...sessionConfig } });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(Object.keys(ZitadelSession.props)).toEqual(
      expect.arrayContaining(Object.keys(sessionConfig)),
    );
    expect(elementValues(el!, sessionConfig)).toEqual(sessionConfig);
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = render(ZitadelLogout, { props: { ...logoutConfig } });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(Object.keys(ZitadelLogout.props)).toEqual(
      expect.arrayContaining(Object.keys(logoutConfig)),
    );
    expect(elementValues(el!, logoutConfig)).toEqual(logoutConfig);
  });
});

const SDK = "vue";

/** The attributes on the widget's element in the markup a server would send. */
async function renderAttributes(
  widget: "login" | "session" | "logout",
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  const component = {
    login: ZitadelLogin,
    session: ZitadelSession,
    logout: ZitadelLogout,
  }[widget];
  const el = await serverRender(component, { ...props });
  return Object.fromEntries(el.getAttributeNames().map((n) => [n, el.getAttribute(n) ?? ""]));
}

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
  };

  it.each(widgetNames)(
    "writes no property and no callback of the %s widget as an attribute",
    async (widget) => {
      const callbacks = Object.values(handlers[widget]);
      const properties = ["project", ...(widget === "login" ? ["locales"] : [])];
      const attributes = await renderAttributes(widget, {
        project: { projectId: "p1", proxyPath: "/px" },
        ...(widget === "login" ? { locales: { en: {} } } : {}),
        ...Object.fromEntries(callbacks.map((name) => [name, () => undefined])),
      });

      for (const name of [...properties, ...callbacks]) {
        expect(attributes).not.toHaveProperty(name.toLowerCase());
      }
      expect(Object.values(attributes).join(" ")).not.toContain("object Object");
      expect(Object.values(attributes).join(" ")).not.toContain("function");
    },
  );
});

describeServerRenderCases(SDK, renderAttributes);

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
  login: InstanceType<typeof ZitadelLogin>["$props"];
  logout: InstanceType<typeof ZitadelLogout>["$props"];
  session: InstanceType<typeof ZitadelSession>["$props"];
};

const staleOnRemoval: readonly string[] = [];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
  const Widget = {
    login: ZitadelLogin,
    logout: ZitadelLogout,
    session: ZitadelSession,
  }[widget];
  configureZitadel(project);
  const current = shallowRef(attributes);
  const captured = shallowRef<{ element: HTMLElement | null } | null>(null);
  const parent = defineComponent({
    setup: () => () => {
      const { style, ...rest } = current.value;
      return h(Widget, {
        ...rest,
        ...(typeof style === "string" ? { style: cssProperties(style) } : {}),
        ref: captured,
      });
    },
  });
  const { container } = render(parent);
  return {
    container,
    ref: () => captured.value?.element,
    update: async (next: Attributes) => {
      current.value = next;
      await nextTick();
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

describeServerStandardAttributes(renderAttributes);

describe("server-rendered widget config where there is a DOM", () => {
  it("keeps the prefix where there is a DOM so an unset prop is removed, not blanked", () => {
    const renderFn = (
      ZitadelLogin as unknown as {
        setup: (p: unknown, ctx: unknown) => () => { props: Record<string, unknown> };
      }
    ).setup(
      { project },
      {
        attrs: {},
        emit: () => {},
        expose: () => {},
      },
    );

    expect(Object.keys(renderFn().props)).toEqual(
      expect.arrayContaining(["^lang", "^variant", "^theme"]),
    );
  });
});

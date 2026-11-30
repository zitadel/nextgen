import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import { act, render, waitFor } from "@testing-library/react";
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
import * as React from "react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, expectTypeOf, it } from "vitest";

import {
  businessLocales,
  ZitadelLogin,
  type ZitadelLoginProps,
  ZitadelLogout,
  type ZitadelLogoutProps,
  ZitadelSession,
  type ZitadelSessionProps,
} from "../index";

import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../index";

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

function titleOf(root: ParentNode): string {
  return (
    root.querySelector(widgetTags.login)?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent ?? ""
  );
}

describeSharedConfigHelpers(sdk);

describe("the exported props types describe what the components accept", () => {
  it("ZitadelLoginProps is accepted by ZitadelLogin", () => {
    type Accepted = React.ComponentProps<typeof ZitadelLogin>;

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = React.ComponentProps<typeof ZitadelLogout>;

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = React.ComponentProps<typeof ZitadelSession>;

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("ZitadelLogin", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(<ZitadelLogin project={project} purpose="login" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("shows the sign-in step after mounting with a project", async () => {
    const globalProject = configureZitadel(project);
    const { container } = render(<ZitadelLogin project={globalProject} purpose="login" />);

    await waitFor(() => expect(titleOf(container)).toContain("Sign in"));
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(<ZitadelLogin projectId="proj-test" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards locales and lang to the widget", () => {
    const locales = { en: { "identifier.title": "Welcome back" } };
    const { container } = render(<ZitadelLogin project={project} locales={locales} lang="de" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.locales).toBe(locales);
    expect(el!.lang).toBe("de");
  });

  it("forwards resumeFlowId to the widget", () => {
    const { container } = render(<ZitadelLogin project={project} resumeFlowId="flow_123" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("flow_123");
  });

  it("reads a null resumeFlowId as no handle", () => {
    const { container } = render(<ZitadelLogin project={project} resumeFlowId={null} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("");
  });

  it("forwards the preview props to the widget", () => {
    const { container } = render(
      <ZitadelLogin project={project} previewState="success" previewSuccessStep="done" />,
    );
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.previewState).toBe("success");
    expect(el!.previewSuccessStep).toBe("done");
  });

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "forwards %s to its callback",
    (eventName, handlerProp) => {
      const received: unknown[] = [];
      const handler = (detail: unknown) => received.push(detail);
      const { container } = render(
        <ZitadelLogin project={project} {...{ [handlerProp]: handler }} />,
      );
      const el = container.querySelector(widgetTags.login);
      const detail = { probe: eventName };
      el?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(received).toContainEqual(detail);
    },
  );

  it("forwards a ref to the underlying element", () => {
    const ref = React.createRef<ZitadelLoginElement>();
    const { container } = render(<ZitadelLogin ref={ref} project={project} />);
    expect(ref.current).toBe(container.querySelector(widgetTags.login));
    expect(ref.current?.tagName.toLowerCase()).toBe(widgetTags.login);
  });
});

describe("ZitadelLogout", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(<ZitadelLogout project={project} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(<ZitadelLogout projectId="proj-test" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "forwards %s to its callback",
    (eventName, handlerProp) => {
      const received: unknown[] = [];
      const handler = (detail: unknown) => received.push(detail);
      const { container } = render(
        <ZitadelLogout project={project} {...{ [handlerProp]: handler }} />,
      );
      const el = container.querySelector(widgetTags.logout);
      const detail = { probe: eventName };
      el?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(received).toContainEqual(detail);
    },
  );

  it("passes an async callback's promise to the event's waitUntil", async () => {
    const ran: string[] = [];
    const registered: Array<Promise<unknown>> = [];
    const { container } = render(
      <ZitadelLogout
        project={project}
        onSignout={() =>
          Promise.resolve().then(() => {
            ran.push("signed out");
          })
        }
      />,
    );
    const el = widgetIn(container, widgetTags.logout);
    el.dispatchEvent(
      new CustomEvent("zitadel-signout", {
        detail: { waitUntil: (work: Promise<unknown>) => registered.push(work) },
      }),
    );
    expect(registered).toHaveLength(1);
    await registered[0];
    expect(ran).toEqual(["signed out"]);
  });

  it("forwards a ref to the underlying element", () => {
    const ref = React.createRef<ZitadelLogoutElement>();
    const { container } = render(<ZitadelLogout ref={ref} project={project} />);
    expect(ref.current).toBe(container.querySelector(widgetTags.logout));
    expect(ref.current?.tagName.toLowerCase()).toBe(widgetTags.logout);
  });
});

describe("ZitadelSession", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(<ZitadelSession project={project} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(<ZitadelSession projectId="proj-test" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards the surface variant/theme", () => {
    const { container } = render(
      <ZitadelSession project={project} variant="page" theme="light" suppressHeader />,
    );
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.variant).toBe("page");
    expect(el!.theme).toBe("light");
    expect(el!.suppressHeader).toBe(true);
  });

  it.each(Object.entries(ZITADEL_SESSION_EVENT_HANDLERS))(
    "forwards %s to its callback",
    (eventName, handlerProp) => {
      const received: unknown[] = [];
      const handler = (detail: unknown) => received.push(detail);
      const { container } = render(
        <ZitadelSession project={project} {...{ [handlerProp]: handler }} />,
      );
      const el = container.querySelector(widgetTags.session);
      const detail = { probe: eventName };
      el?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(received).toContainEqual(detail);
    },
  );

  it("forwards a ref to the underlying element", () => {
    const ref = React.createRef<ZitadelSessionElement>();
    const { container } = render(<ZitadelSession ref={ref} project={project} />);
    expect(ref.current).toBe(container.querySelector(widgetTags.session));
    expect(ref.current?.tagName.toLowerCase()).toBe(widgetTags.session);
  });
});

describe("hydrating a server-rendered login", () => {
  afterEach(() => {
    _resetConfigForTesting();
  });

  it("hydrates a server-rendered register login into the register step", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(<ZitadelLogin project={globalProject} purpose="register" />);

    hydrateRoot(host, <ZitadelLogin project={globalProject} purpose="register" />);

    await waitFor(() => expect(titleOf(host)).toContain("Create your account"));
    host.remove();
  });

  it("shows the step the server serves for a resumed flow id after hydrating", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const login = <ZitadelLogin project={globalProject} resumeFlowId="flow_123" />;
    host.innerHTML = renderToString(login);
    const rendered = host.querySelector(widgetTags.login);
    expect(rendered?.getAttribute("resume-flow-id")).toBe("flow_123");

    await act(async () => {
      hydrateRoot(host, login);
    });

    await waitFor(() => expect(titleOf(host)).toContain("Sign in"));
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
    host.remove();
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const completed: unknown[] = [];
    const login = (
      <ZitadelLogin
        project={globalProject}
        resumeFlowId="flow_123"
        onFlowComplete={(detail) => {
          completed.push(detail);
        }}
      />
    );
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(login);

    await act(async () => {
      hydrateRoot(host, login);
    });

    await waitFor(() => expect(completed).toHaveLength(1));
    expect(completed[0]).toBeTruthy();
    host.remove();
  });

  it("shows the register step once hydrated", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(<ZitadelLogin project={globalProject} purpose="register" />);

    await act(async () => {
      hydrateRoot(host, <ZitadelLogin project={globalProject} purpose="register" />);
    });

    await waitFor(() => expect(titleOf(host)).toContain("Create your account"));
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const { container } = render(<ZitadelLogin project={globalProject} purpose="register" />);

    await waitFor(() => expect(titleOf(container)).toContain("Create your account"));
  });
});

describe("a login with a keyed project handle", () => {
  afterEach(() => {
    _resetConfigForTesting();
  });

  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = configureZitadel({
      projectId: "proj-keyed",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    });
    const { container: host } = render(<ZitadelLogin project={keyedProject} />);

    expect(widgetIn(host, widgetTags.login).project).toBe(keyedProject);
    await waitFor(() => expect(titleOf(host)).toContain("Sign in"));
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
    const { container } = render(<ZitadelSession project={project} />);

    expect(widgetIn(container, widgetTags.session)[prop]).toBe(expected);
  });

  it.each([
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
    ["lang", ""],
    ["suppressPasswordToggle", false],
  ] as const)("ZitadelLogin keeps the default %s", (prop, expected) => {
    const { container } = render(<ZitadelLogin project={project} />);

    expect(widgetIn(container, widgetTags.login)[prop]).toBe(expected);
  });

  it("ZitadelLogout keeps the default theme", () => {
    const { container } = render(<ZitadelLogout project={project} />);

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
  ] as const)("ZitadelSession restores the default %s", (prop, given, expected) => {
    const { container, rerender } = render(
      <ZitadelSession project={project} {...{ [prop]: given }} />,
    );
    const el = widgetIn(container, widgetTags.session);
    expect(el[prop]).toBe(given);

    rerender(<ZitadelSession project={project} {...{ [prop]: undefined }} />);

    expect(el[prop]).toBe(expected);
  });

  it.each([
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
    ["lang", "de", ""],
    ["suppressPasswordToggle", true, false],
  ] as const)("ZitadelLogin restores the default %s", (prop, given, expected) => {
    const { container, rerender } = render(
      <ZitadelLogin project={project} {...{ [prop]: given }} />,
    );
    const el = widgetIn(container, widgetTags.login);
    expect(el[prop]).toBe(given);

    rerender(<ZitadelLogin project={project} {...{ [prop]: undefined }} />);

    expect(el[prop]).toBe(expected);
  });

  it("ZitadelLogout restores the default theme", () => {
    const { container, rerender } = render(<ZitadelLogout project={project} theme="light" />);
    const el = widgetIn(container, widgetTags.logout);
    expect(el.theme).toBe("light");

    rerender(<ZitadelLogout project={project} theme={undefined} />);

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
    const { container } = render(<ZitadelLogin {...loginConfig} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(elementValues(el!, loginConfig)).toEqual(loginConfig);
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = render(<ZitadelSession {...sessionConfig} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual(sessionConfig);
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = render(<ZitadelLogout {...logoutConfig} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual(logoutConfig);
  });
});

type ForwardedAttributes = {
  className: string;
  style: React.CSSProperties;
  id: string;
  title: string;
  slot: string;
  hidden: boolean;
  role: "region";
  tabIndex: number;
  "aria-label": string;
};

type WidgetProps = {
  login: ZitadelLoginProps;
  logout: ZitadelLogoutProps;
  session: ZitadelSessionProps;
};

const staleOnRemoval: readonly string[] = [];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
  const Widget = {
    login: ZitadelLogin,
    logout: ZitadelLogout,
    session: ZitadelSession,
  }[widget];
  configureZitadel(project);
  let element: HTMLElement | null = null;
  const elementFor = ({ class: className, style, hidden, tabindex, ...rest }: Attributes) => (
    <Widget
      {...rest}
      {...(hidden === undefined ? {} : { hidden: hidden === "" })}
      {...(typeof tabindex === "string" ? { tabIndex: Number(tabindex) } : {})}
      {...(typeof className === "string" ? { className } : {})}
      {...(typeof style === "string" ? { style: cssProperties(style) } : {})}
      ref={(el: HTMLElement | null) => {
        element = el;
      }}
    />
  );
  const { container, rerender } = render(elementFor(attributes));
  return {
    container,
    ref: () => element,
    update: async (next: Attributes) => {
      rerender(elementFor(next));
    },
  };
}

afterEach(() => {
  _resetConfigForTesting();
});

describeStandardAttributes<ForwardedAttributes, WidgetProps>({
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

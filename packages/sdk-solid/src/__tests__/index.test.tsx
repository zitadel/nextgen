import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import { render, waitFor } from "@solidjs/testing-library";
import { createSignal } from "solid-js";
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
import { afterEach, describe, expect, expectTypeOf } from "vitest";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";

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

describeSharedConfigHelpers(sdk);

describe("the exported props types describe what the components accept", () => {
  it("ZitadelLoginProps is accepted by ZitadelLogin", () => {
    type Accepted = Parameters<typeof ZitadelLogin>[0];

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = Parameters<typeof ZitadelLogout>[0];

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = Parameters<typeof ZitadelSession>[0];

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("ZitadelLogin", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(() => <ZitadelLogin project={project} purpose="login" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(() => (
      <ZitadelLogin projectId="proj-test" proxyPath="/__nextgen" />
    ));
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards resumeFlowId to the widget", () => {
    const { container } = render(() => <ZitadelLogin project={project} resumeFlowId="flow_123" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("flow_123");
  });

  it("reads a null resumeFlowId as no handle", () => {
    const { container } = render(() => <ZitadelLogin project={project} resumeFlowId={null} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("");
  });

  it("forwards locales and lang to the widget", () => {
    const locales = { en: { "identifier.title": "Welcome back" } };
    const { container } = render(() => (
      <ZitadelLogin project={project} locales={locales} lang="de" />
    ));
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.locales).toBe(locales);
    expect(el!.lang).toBe("de");
  });

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const [fired, setFired] = createSignal("");
      const { container } = render(() => (
        <>
          <ZitadelLogin project={project} {...{ [handlerProp]: () => setFired(eventName) }} />
          <output>{fired()}</output>
        </>
      ));
      widgetIn(container, widgetTags.login).dispatchEvent(
        new CustomEvent(eventName, { detail: {} }),
      );
      await waitFor(() => expect(container.querySelector("output")?.textContent).toBe(eventName));
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { container } = render(() => (
      <ZitadelLogin
        ref={(e) => {
          e.setAttribute("data-ref", "bound");
        }}
        project={project}
      />
    ));
    expect(widgetIn(container, widgetTags.login).getAttribute("data-ref")).toBe("bound");
  });
});

describe("ZitadelLogout", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(() => <ZitadelLogout project={project} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(() => (
      <ZitadelLogout projectId="proj-test" proxyPath="/__nextgen" />
    ));
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const [fired, setFired] = createSignal("");
      const { container } = render(() => (
        <>
          <ZitadelLogout project={project} {...{ [handlerProp]: () => setFired(eventName) }} />
          <output>{fired()}</output>
        </>
      ));
      widgetIn(container, widgetTags.logout).dispatchEvent(
        new CustomEvent(eventName, { detail: {} }),
      );
      await waitFor(() => expect(container.querySelector("output")?.textContent).toBe(eventName));
    },
  );

  it("passes an async callback's promise to the event's waitUntil", async () => {
    const output = document.createElement("output");
    document.body.append(output);
    const { container } = render(() => (
      <ZitadelLogout
        project={project}
        onSignout={() =>
          Promise.resolve().then(() => {
            output.textContent = "signed out";
          })
        }
      />
    ));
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
    const { container } = render(() => (
      <ZitadelLogout
        ref={(e) => {
          e.setAttribute("data-ref", "bound");
        }}
        project={project}
      />
    ));
    expect(widgetIn(container, widgetTags.logout).getAttribute("data-ref")).toBe("bound");
  });
});

describe("ZitadelSession", () => {
  it("binds the project handle as a property", () => {
    const { container } = render(() => <ZitadelSession project={project} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(() => (
      <ZitadelSession projectId="proj-test" proxyPath="/__nextgen" />
    ));
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards the surface variant/theme", () => {
    const { container } = render(() => (
      <ZitadelSession project={project} variant="page" theme="light" suppressHeader />
    ));
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.variant).toBe("page");
    expect(el!.theme).toBe("light");
    expect(el!.suppressHeader).toBe(true);
  });

  it.each(Object.entries(ZITADEL_SESSION_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const [fired, setFired] = createSignal("");
      const { container } = render(() => (
        <>
          <ZitadelSession project={project} {...{ [handlerProp]: () => setFired(eventName) }} />
          <output>{fired()}</output>
        </>
      ));
      widgetIn(container, widgetTags.session).dispatchEvent(
        new CustomEvent(eventName, { detail: {} }),
      );
      await waitFor(() => expect(container.querySelector("output")?.textContent).toBe(eventName));
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { container } = render(() => (
      <ZitadelSession
        ref={(e) => {
          e.setAttribute("data-ref", "bound");
        }}
        project={project}
      />
    ));
    expect(widgetIn(container, widgetTags.session).getAttribute("data-ref")).toBe("bound");
  });
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = configureZitadel({
      projectId: "proj-keyed",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    });
    const { container } = render(() => <ZitadelLogin project={keyedProject} />);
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

describe("unset props keep the element's defaults", () => {
  it.each([
    ["heading", "Signed in as"],
    ["logoutLabel", "Sign out"],
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
  ] as const)("ZitadelSession keeps the default %s", (prop, expected) => {
    const { container } = render(() => <ZitadelSession project={project} />);

    expect(widgetIn(container, widgetTags.session)[prop]).toBe(expected);
  });

  it.each([
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
    ["lang", ""],
    ["suppressPasswordToggle", false],
  ] as const)("ZitadelLogin keeps the default %s", (prop, expected) => {
    const { container } = render(() => <ZitadelLogin project={project} />);

    expect(widgetIn(container, widgetTags.login)[prop]).toBe(expected);
  });

  it("ZitadelLogout keeps the default theme", () => {
    const { container } = render(() => <ZitadelLogout project={project} />);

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
    const [value, setValue] = createSignal<unknown>(given);
    const { container } = render(() => (
      <ZitadelSession
        project={project}
        {...({
          get [prop]() {
            return value();
          },
        } as object)}
      />
    ));
    const el = widgetIn(container, widgetTags.session);
    expect(el[prop]).toBe(given);

    setValue(undefined);

    expect(el[prop]).toBe(expected);
  });

  it.each([
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
    ["lang", "de", ""],
    ["suppressPasswordToggle", true, false],
  ] as const)("ZitadelLogin restores the default %s", (prop, given, expected) => {
    const [value, setValue] = createSignal<unknown>(given);
    const { container } = render(() => (
      <ZitadelLogin
        project={project}
        {...({
          get [prop]() {
            return value();
          },
        } as object)}
      />
    ));
    const el = widgetIn(container, widgetTags.login);
    expect(el[prop]).toBe(given);

    setValue(undefined);

    expect(el[prop]).toBe(expected);
  });

  it("ZitadelLogout restores the default theme", () => {
    const [theme, setTheme] = createSignal<"light" | undefined>("light");
    const { container } = render(() => <ZitadelLogout project={project} theme={theme()} />);
    const el = widgetIn(container, widgetTags.logout);
    expect(el.theme).toBe("light");

    setTheme(undefined);

    expect(el.theme).toBe("");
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
    const { container } = render(() => <ZitadelLogin {...{ ...loginConfig }} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(elementValues(el!, loginConfig)).toEqual(loginConfig);
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = render(() => <ZitadelSession {...{ ...sessionConfig }} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual(sessionConfig);
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = render(() => <ZitadelLogout {...{ ...logoutConfig }} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual(logoutConfig);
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

const staleOnRemoval: readonly string[] = [];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
  const Widget = {
    login: ZitadelLogin,
    logout: ZitadelLogout,
    session: ZitadelSession,
  }[widget];
  configureZitadel(project);
  const [current, setCurrent] = createSignal(attributes);
  const propsOf = ({ style, hidden, ...rest }: Attributes) => ({
    ...rest,
    ...(hidden === undefined ? {} : { hidden: hidden === "" }),
    ...(typeof style === "string" ? { style: cssProperties(style) } : {}),
  });
  let element: HTMLElement | undefined;
  const { container } = render(() => (
    <Widget
      {...propsOf(current())}
      ref={(el: HTMLElement) => {
        element = el;
      }}
    />
  ));
  return {
    container,
    ref: () => element,
    update: async (next: Attributes) => {
      setCurrent(next);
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

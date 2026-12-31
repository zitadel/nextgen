/** @jsxImportSource remix/component */
import { describeSessionCallbacks } from "@zitadel/client-sdk-contract/session-callbacks";
import {
  NESTED_CONTENT,
  describeSessionComponents,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { sessionStore } from "@zitadel/sdk-core/session";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";
import { businessLocales as componentsBusinessLocales } from "@zitadel/components";
import {
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
  type ZitadelWidgetTag,
  type ZitadelWidgetName,
  widgetTags,
} from "@zitadel/sdk-core/types";
import { type Handle, type RemixNode, ref } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect, vi } from "vitest";

import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";

import {
  businessLocales,
  configureZitadel,
  onSignedIn,
  onSignedOut,
  signOut,
  ZitadelLogin,
  type ZitadelLoginProps,
  ZitadelLogout,
  type ZitadelLogoutProps,
  ZitadelSession,
  type ZitadelSessionProps,
  ZitadelSignedIn,
  ZitadelSignedOut,
} from "../components";

import {
  elementValues,
  firstStepShown,
  handleWins,
  loginConfig,
  logoutConfig,
  sessionConfig,
} from "./config-parity";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

const mounted = (node: RemixNode) => {
  const page = render(node);
  const update = (next: RemixNode) => {
    page.root.render(next);
    page.root.flush();
  };
  return { container: page.container, update, unmount: page.cleanup };
};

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

/**
 * Reads the title of the step the rendered login widget shows.
 *
 * @param root - The node the widget was rendered into.
 * @returns The text of the widget's card title, or an empty string when none is shown yet.
 */
function titleOf(root: ParentNode): string {
  return (
    root
      .querySelector(widgetTags.login)
      ?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent?.trim() ?? ""
  );
}

function SignedInText(_handle: Handle) {
  return () => <>{SIGNED_IN_CONTENT}</>;
}

function SignedOutText(_handle: Handle) {
  return () => <>{SIGNED_OUT_CONTENT}</>;
}

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const { container, unmount } = mounted(
      <table>
        <tbody>
          <ZitadelSignedIn>
            <tr>
              <td>
                <SignedInText />
                <ZitadelSignedOut>{NESTED_CONTENT}</ZitadelSignedOut>
              </td>
            </tr>
          </ZitadelSignedIn>
          <ZitadelSignedOut>
            <tr>
              <td>
                <SignedOutText />
                <ZitadelSignedIn>{NESTED_CONTENT}</ZitadelSignedIn>
              </td>
            </tr>
          </ZitadelSignedOut>
        </tbody>
      </table>,
    );
    return {
      root: container,
      text: () => {
        return container.textContent ?? "";
      },
      unmount,
    };
  },
  mountReading: async (read) => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const { container, unmount } = mounted(
      <>
        <ZitadelSignedIn>
          {() => {
            return read(SIGNED_IN_CONTENT);
          }}
        </ZitadelSignedIn>
        <ZitadelSignedOut>
          {() => {
            return read(SIGNED_OUT_CONTENT);
          }}
        </ZitadelSignedOut>
      </>,
    );
    return {
      root: container,
      text: () => {
        return container.textContent ?? "";
      },
      unmount,
    };
  },
});

describeSessionCallbacks({
  it,
  applySession,
  store: sessionStore,
  onSignedIn,
  onSignedOut,
  signOut,
  configure: () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
  },
});

describe("the exported props types describe what the components accept", () => {
  it("ZitadelLoginProps is accepted by ZitadelLogin", () => {
    type Accepted = Parameters<typeof ZitadelLogin>[0]["props"];

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = Parameters<typeof ZitadelLogout>[0]["props"];

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = Parameters<typeof ZitadelSession>[0]["props"];

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("ZitadelLogin", () => {
  it("binds the project handle as a property", () => {
    const { container } = mounted(<ZitadelLogin project={project} purpose="login" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("shows the sign-in step after mounting with a project", async () => {
    const globalProject = configureZitadel(project);
    const { container } = mounted(<ZitadelLogin project={globalProject} purpose="login" />);

    await vi.waitFor(() => expect(titleOf(container)).toBe("Sign in"), { timeout: 30_000 });
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = mounted(<ZitadelLogin projectId="t4-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("t4-0");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards locales and lang to the widget", () => {
    const locales = { en: { "identifier.title": "Welcome back" } };
    const { container } = mounted(<ZitadelLogin project={project} locales={locales} lang="de" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.locales).toBe(locales);
    expect(el!.lang).toBe("de");
  });

  it("forwards resumeFlowId to the widget", () => {
    const { container } = mounted(<ZitadelLogin project={project} resumeFlowId="flow_123" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("flow_123");
  });

  it("reads a null resumeFlowId as no handle", () => {
    const { container } = mounted(<ZitadelLogin project={project} resumeFlowId={null} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("");
  });

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const fired: string[] = [];
      const { container } = mounted(
        <ZitadelLogin project={project} {...{ [handlerProp]: () => fired.push(eventName) }} />,
      );
      widgetIn(container, widgetTags.login).dispatchEvent(
        new CustomEvent(eventName, { detail: {} }),
      );
      expect(fired).toEqual([eventName]);
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { container } = mounted(
      <ZitadelLogin
        mix={ref((e) => {
          e.setAttribute("data-ref", "bound");
        })}
        project={project}
      />,
    );
    expect(widgetIn(container, widgetTags.login).getAttribute("data-ref")).toBe("bound");
  });
});

describe("ZitadelLogout", () => {
  it("binds the project handle as a property", () => {
    const { container } = mounted(<ZitadelLogout project={project} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = mounted(<ZitadelLogout projectId="t11-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("t11-0");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const fired: string[] = [];
      const { container } = mounted(
        <ZitadelLogout project={project} {...{ [handlerProp]: () => fired.push(eventName) }} />,
      );
      widgetIn(container, widgetTags.logout).dispatchEvent(
        new CustomEvent(eventName, { detail: {} }),
      );
      expect(fired).toEqual([eventName]);
    },
  );

  it("passes an async callback's promise to the event's waitUntil", async () => {
    const output = document.createElement("output");
    document.body.append(output);
    const { container } = mounted(
      <ZitadelLogout
        project={project}
        onSignout={() =>
          Promise.resolve().then(() => {
            output.textContent = "signed out";
          })
        }
      />,
    );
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
    const { container } = mounted(
      <ZitadelLogout
        mix={ref((e) => {
          e.setAttribute("data-ref", "bound");
        })}
        project={project}
      />,
    );
    expect(widgetIn(container, widgetTags.logout).getAttribute("data-ref")).toBe("bound");
  });
});

describe("ZitadelSession", () => {
  it("binds the project handle as a property", () => {
    const { container } = mounted(<ZitadelSession project={project} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = mounted(<ZitadelSession projectId="t16-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("t16-0");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards the surface variant/theme", () => {
    const { container } = mounted(
      <ZitadelSession project={project} variant="page" theme="light" suppressHeader />,
    );
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.variant).toBe("page");
    expect(el!.theme).toBe("light");
    expect(el!.suppressHeader).toBe(true);
  });

  it.each(Object.entries(ZITADEL_SESSION_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const fired: string[] = [];
      const { container } = mounted(
        <ZitadelSession project={project} {...{ [handlerProp]: () => fired.push(eventName) }} />,
      );
      widgetIn(container, widgetTags.session).dispatchEvent(
        new CustomEvent(eventName, { detail: {} }),
      );
      expect(fired).toEqual([eventName]);
    },
  );

  it("gives the ref the rendered widget element", () => {
    const { container } = mounted(
      <ZitadelSession
        mix={ref((e) => {
          e.setAttribute("data-ref", "bound");
        })}
        project={project}
      />,
    );
    expect(widgetIn(container, widgetTags.session).getAttribute("data-ref")).toBe("bound");
  });
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = {
      projectId: "t20-0",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    };
    const { container } = mounted(<ZitadelLogin project={keyedProject} />);
    const el = widgetIn(container, widgetTags.login);

    expect(el.project).toBe(keyedProject);
    await vi.waitFor(() => expect(titleOf(container)).toBe("Sign in"), { timeout: 30_000 });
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
    const { container } = mounted(<ZitadelSession project={project} />);

    expect(widgetIn(container, widgetTags.session)[prop]).toBe(expected);
  });

  it.each([
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
    ["lang", ""],
    ["suppressPasswordToggle", false],
  ] as const)("ZitadelLogin keeps the default %s", (prop, expected) => {
    const { container } = mounted(<ZitadelLogin project={project} />);

    expect(widgetIn(container, widgetTags.login)[prop]).toBe(expected);
  });

  it("ZitadelLogout keeps the default theme", () => {
    const { container } = mounted(<ZitadelLogout project={project} />);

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
    const { container, update } = mounted(
      <ZitadelSession project={project} {...({ [prop]: given } as object)} />,
    );
    const el = widgetIn(container, widgetTags.session);
    expect(el[prop]).toBe(given);

    update(<ZitadelSession project={project} />);

    expect(el[prop]).toBe(expected);
  });

  it.each([
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
    ["lang", "de", ""],
    ["suppressPasswordToggle", true, false],
  ] as const)("ZitadelLogin restores the default %s", (prop, given, expected) => {
    const { container, update } = mounted(
      <ZitadelLogin project={project} {...({ [prop]: given } as object)} />,
    );
    const el = widgetIn(container, widgetTags.login);
    expect(el[prop]).toBe(given);

    update(<ZitadelLogin project={project} />);

    expect(el[prop]).toBe(expected);
  });

  it("ZitadelLogout restores the default theme", () => {
    const { container, update } = mounted(<ZitadelLogout project={project} theme="light" />);
    const el = widgetIn(container, widgetTags.logout);
    expect(el.theme).toBe("light");

    update(<ZitadelLogout project={project} />);

    expect(el.theme).toBe("");
  });
});

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const { container } = mounted(<ZitadelLogin {...{ ...loginConfig }} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    await firstStepShown(el!);
    expect(elementValues(el!, loginConfig)).toEqual({ ...loginConfig, ...handleWins });
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = mounted(<ZitadelSession {...{ ...sessionConfig }} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual({ ...sessionConfig, ...handleWins });
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = mounted(<ZitadelLogout {...{ ...logoutConfig }} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual({ ...logoutConfig, ...handleWins });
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
  const propsOf = ({ style, hidden, ...rest }: Attributes) => ({
    ...rest,
    ...(hidden === undefined ? {} : { hidden: hidden === "" }),
    ...(typeof style === "string" ? { style: cssProperties(style) } : {}),
  });
  let element: Element | undefined;
  const capture = ref((el) => {
    element = el;
  });
  const node = (next: Attributes) => <Widget {...(propsOf(next) as object)} mix={capture} />;
  const { container, update } = mounted(node(attributes));
  return {
    container,
    ref: () => element,
    update: async (next: Attributes) => {
      update(node(next));
    },
  };
}

describeStandardAttributes<ForwardedAttributes, WidgetProps>({
  it,
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

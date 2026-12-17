import {
  NESTED_CONTENT,
  describeSessionComponents,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { sessionStore } from "@zitadel/sdk-core/session";
import { applySession } from "@zitadel/api-mock";
import { ZitadelSignedIn, ZitadelSignedOut } from "../index";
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
  ZITADEL_MY_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
  type ZitadelWidgetTag,
  type ZitadelWidgetName,
  widgetTags,
} from "@zitadel/sdk-core/types";
import { describe, expect, expectTypeOf } from "vitest";

import {
  businessLocales,
  configureZitadel,
  ZitadelLogin,
  type ZitadelLoginProps,
  ZitadelLogout,
  type ZitadelLogoutProps,
  ZitadelSession,
  type ZitadelSessionProps,
  ZitadelMyProfile,
  ZitadelMyDetails,
  type ZitadelMyProfileProps,
  ZitadelMyPassword,
  type ZitadelMyPasswordProps,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  type ZitadelMyAccountsProps,
  type ZitadelMyAppsProps,
  type ZitadelMyPasskeysProps,
  type ZitadelMyDeletionProps,
  ZitadelMySessions,
  type ZitadelMySessionsProps,
  type ZitadelMyDetailsProps,
} from "../index";

import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../index";

import {
  elementValues,
  firstStepShown,
  handleWins,
  loginConfig,
  logoutConfig,
  sessionConfig,
} from "./config-parity";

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

const SignedInText = () => {
  return <>{SIGNED_IN_CONTENT}</>;
};

const SignedOutText = () => {
  return <>{SIGNED_OUT_CONTENT}</>;
};

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const { container, unmount } = render(() => (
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
      </table>
    ));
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
    const { container, unmount } = render(() => (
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
      </>
    ));
    return {
      root: container,
      text: () => {
        return container.textContent ?? "";
      },
      unmount,
    };
  },
});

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

  it("ZitadelMyProfileProps is accepted by ZitadelMyProfile", () => {
    type Accepted = Parameters<typeof ZitadelMyProfile>[0];

    expectTypeOf<keyof ZitadelMyProfileProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyProfileProps>().toExtend<Accepted>();
  });

  it("ZitadelMyDetailsProps is accepted by ZitadelMyDetails", () => {
    type Accepted = Parameters<typeof ZitadelMyDetails>[0];

    expectTypeOf<keyof ZitadelMyDetailsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDetailsProps>().toExtend<Accepted>();
  });

  it("ZitadelMyDetailsProps is accepted by ZitadelMyDetails", () => {
    type Accepted = Parameters<typeof ZitadelMyDetails>[0];

    expectTypeOf<keyof ZitadelMyDetailsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDetailsProps>().toExtend<Accepted>();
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

  it("shows the sign-in step after mounting with a project", async () => {
    const globalProject = configureZitadel(project);
    const { container } = render(() => <ZitadelLogin project={globalProject} purpose="login" />);

    await waitFor(() => expect(titleOf(container)).toBe("Sign in"));
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(() => <ZitadelLogin projectId="t4-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("t4-0");
    expect(el!.proxyPath).toBe("/__nextgen");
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
  it("passes its children to the slots of the element", () => {
    const { container } = render(() => (
      <ZitadelLogout project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </ZitadelLogout>
    ));

    expect(container.querySelector(`${widgetTags.logout} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", () => {
    const { container } = render(() => <ZitadelLogout project={project} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(() => <ZitadelLogout projectId="t11-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("t11-0");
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

describe.each([
  ["ZitadelMyProfile", ZitadelMyProfile, widgetTags.myProfile],
  ["ZitadelMyDetails", ZitadelMyDetails, widgetTags.myDetails],
  ["ZitadelMySessions", ZitadelMySessions, widgetTags.mySessions],
  ["ZitadelMyPassword", ZitadelMyPassword, widgetTags.myPassword],
  ["ZitadelMyAccounts", ZitadelMyAccounts, widgetTags.myAccounts],
  ["ZitadelMyApps", ZitadelMyApps, widgetTags.myApps],
  ["ZitadelMyPasskeys", ZitadelMyPasskeys, widgetTags.myPasskeys],
  ["ZitadelMyDeletion", ZitadelMyDeletion, widgetTags.myDeletion],
] as const)("%s", (_name, Widget, tag) => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(() => (
      <Widget project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </Widget>
    ));

    expect(container.querySelector(`${tag} > [slot="actions"]`)).not.toBeNull();
  });

  it.each(Object.entries(ZITADEL_MY_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const [fired, setFired] = createSignal("");
      const { container } = render(() => (
        <>
          <Widget project={project} {...{ [handlerProp]: () => setFired(eventName) }} />
          <output>{fired()}</output>
        </>
      ));
      widgetIn(container, tag).dispatchEvent(new CustomEvent(eventName, { detail: {} }));
      await waitFor(() => expect(container.querySelector("output")?.textContent).toBe(eventName));
    },
  );
});

describe("ZitadelSession", () => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(() => (
      <ZitadelSession project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </ZitadelSession>
    ));

    expect(container.querySelector(`${widgetTags.session} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", () => {
    const { container } = render(() => <ZitadelSession project={project} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(() => <ZitadelSession projectId="t16-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("t16-0");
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
    const keyedProject = {
      projectId: "t20-0",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    };
    const { container } = render(() => <ZitadelLogin project={keyedProject} />);
    const el = widgetIn(container, widgetTags.login);

    expect(el.project).toBe(keyedProject);
    await waitFor(() => expect(titleOf(container)).toBe("Sign in"));
  });
});

describe("businessLocales", () => {
  it("re-exports the business copy overlay from @zitadel/components", () => {
    expect(businessLocales).toBe(componentsBusinessLocales);
  });
});

describe("unset props keep the element's defaults", () => {
  it.each([
    ["heading", ""],
    ["logoutLabel", ""],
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
    ["heading", "Custom", ""],
    ["logoutLabel", "Leave", ""],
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

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const { container } = render(() => <ZitadelLogin {...{ ...loginConfig }} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    await firstStepShown(el!);
    expect(elementValues(el!, loginConfig)).toEqual({ ...loginConfig, ...handleWins });
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = render(() => <ZitadelSession {...{ ...sessionConfig }} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual({ ...sessionConfig, ...handleWins });
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = render(() => <ZitadelLogout {...{ ...logoutConfig }} />);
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
  myProfile: ZitadelMyProfileProps;
  myDetails: ZitadelMyDetailsProps;
  mySessions: ZitadelMySessionsProps;
  myPassword: ZitadelMyPasswordProps;
  myAccounts: ZitadelMyAccountsProps;
  myApps: ZitadelMyAppsProps;
  myPasskeys: ZitadelMyPasskeysProps;
  myDeletion: ZitadelMyDeletionProps;
};

const staleOnRemoval: readonly string[] = [];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
  const Widget = {
    login: ZitadelLogin,
    logout: ZitadelLogout,
    session: ZitadelSession,
    myProfile: ZitadelMyProfile,
    myDetails: ZitadelMyDetails,
    mySessions: ZitadelMySessions,
    myPassword: ZitadelMyPassword,
    myAccounts: ZitadelMyAccounts,
    myApps: ZitadelMyApps,
    myPasskeys: ZitadelMyPasskeys,
    myDeletion: ZitadelMyDeletion,
  }[widget];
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

describeStandardAttributes<ForwardedAttributes, WidgetProps>({
  it,
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

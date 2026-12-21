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

import { act, render, waitFor } from "@testing-library/react";
import { applyTerminalResume } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/api/config";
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
import * as React from "react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { describe, expect, expectTypeOf } from "vitest";

import {
  businessLocales,
  ZitadelMyDetails,
  type ZitadelMyDetailsProps,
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
  ZitadelMyProfile,
  type ZitadelMyProfileProps,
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
    const { container, unmount } = render(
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
    const { container, unmount } = render(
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

  it("ZitadelMyDetailsProps is accepted by ZitadelMyDetails", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMyDetails>;

    expectTypeOf<keyof ZitadelMyDetailsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDetailsProps>().toExtend<Accepted>();
  });
  it("ZitadelMySessionsProps is accepted by ZitadelMySessions", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMySessions>;

    expectTypeOf<keyof ZitadelMySessionsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMySessionsProps>().toExtend<Accepted>();
  });

  it("ZitadelMyPasswordProps is accepted by ZitadelMyPassword", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMyPassword>;

    expectTypeOf<keyof ZitadelMyPasswordProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasswordProps>().toExtend<Accepted>();
  });

  it("ZitadelMyAccountsProps is accepted by ZitadelMyAccounts", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMyAccounts>;

    expectTypeOf<keyof ZitadelMyAccountsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAccountsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyAppsProps is accepted by ZitadelMyApps", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMyApps>;

    expectTypeOf<keyof ZitadelMyAppsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAppsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyPasskeysProps is accepted by ZitadelMyPasskeys", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMyPasskeys>;

    expectTypeOf<keyof ZitadelMyPasskeysProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasskeysProps>().toExtend<Accepted>();
  });
  it("ZitadelMyDeletionProps is accepted by ZitadelMyDeletion", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMyDeletion>;

    expectTypeOf<keyof ZitadelMyDeletionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDeletionProps>().toExtend<Accepted>();
  });

  it("ZitadelMyProfileProps is accepted by ZitadelMyProfile", () => {
    type Accepted = React.ComponentProps<typeof ZitadelMyProfile>;

    expectTypeOf<keyof ZitadelMyProfileProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyProfileProps>().toExtend<Accepted>();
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

    await waitFor(() => expect(titleOf(container)).toBe("Sign in"));
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(<ZitadelLogin projectId="t5-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("t5-0");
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

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "runs its callback when %s fires",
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

  it("gives the ref the rendered widget element", () => {
    const ref = React.createRef<ZitadelLoginElement>();
    const { container } = render(<ZitadelLogin ref={ref} project={project} />);
    expect(ref.current).toBe(container.querySelector(widgetTags.login));
    expect(ref.current?.tagName.toLowerCase()).toBe(widgetTags.login);
  });

  it("forwards the preview props to the widget", () => {
    const { container } = render(
      <ZitadelLogin project={project} previewState="success" previewSuccessStep="done" />,
    );
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.previewState).toBe("success");
    expect(el!.previewSuccessStep).toBe("done");
  });
});

describe("ZitadelLogout", () => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(
      <ZitadelLogout project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </ZitadelLogout>,
    );

    expect(container.querySelector(`${widgetTags.logout} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", () => {
    const { container } = render(<ZitadelLogout project={project} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(<ZitadelLogout projectId="t13-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("t13-0");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "runs its callback when %s fires",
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

  it("gives the ref the rendered widget element", () => {
    const ref = React.createRef<ZitadelLogoutElement>();
    const { container } = render(<ZitadelLogout ref={ref} project={project} />);
    expect(ref.current).toBe(container.querySelector(widgetTags.logout));
    expect(ref.current?.tagName.toLowerCase()).toBe(widgetTags.logout);
  });
});

describe("ZitadelSession", () => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(
      <ZitadelSession project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </ZitadelSession>,
    );

    expect(container.querySelector(`${widgetTags.session} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", () => {
    const { container } = render(<ZitadelSession project={project} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(<ZitadelSession projectId="t18-0" proxyPath="/__nextgen" />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("t18-0");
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
    "runs its callback when %s fires",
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

  it("gives the ref the rendered widget element", () => {
    const ref = React.createRef<ZitadelSessionElement>();
    const { container } = render(<ZitadelSession ref={ref} project={project} />);
    expect(ref.current).toBe(container.querySelector(widgetTags.session));
    expect(ref.current?.tagName.toLowerCase()).toBe(widgetTags.session);
  });
});

const ACCOUNT_WIDGETS = [
  ["ZitadelMyProfile", ZitadelMyProfile, widgetTags.myProfile],
  ["ZitadelMyDetails", ZitadelMyDetails, widgetTags.myDetails],
  ["ZitadelMySessions", ZitadelMySessions, widgetTags.mySessions],
  ["ZitadelMyPassword", ZitadelMyPassword, widgetTags.myPassword],
  ["ZitadelMyAccounts", ZitadelMyAccounts, widgetTags.myAccounts],
  ["ZitadelMyApps", ZitadelMyApps, widgetTags.myApps],
  ["ZitadelMyPasskeys", ZitadelMyPasskeys, widgetTags.myPasskeys],
  ["ZitadelMyDeletion", ZitadelMyDeletion, widgetTags.myDeletion],
] as const;

describe.each(ACCOUNT_WIDGETS)("%s", (_name, Widget, tag) => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(
      <Widget project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </Widget>,
    );

    expect(container.querySelector(`${tag} > [slot="actions"]`)).not.toBeNull();
  });

  it.each(Object.entries(ZITADEL_MY_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    (eventName, handlerProp) => {
      const received: unknown[] = [];
      const handler = (detail: unknown) => received.push(detail);
      const { container } = render(<Widget project={project} {...{ [handlerProp]: handler }} />);
      const detail = { probe: eventName };
      container.querySelector(tag)?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(received).toContainEqual(detail);
    },
  );
});

describe("hydrating a server-rendered login", () => {
  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = { projectId: "t22-0", proxyPath: "https://flow.test.invalid" };
    const host = document.createElement("div");
    document.body.appendChild(host);
    const login = <ZitadelLogin project={globalProject} resumeFlowId="flow_123" />;
    host.innerHTML = renderToString(login);
    const rendered = host.querySelector(widgetTags.login);
    expect(rendered?.getAttribute("resume-flow-id")).toBe("flow_123");

    await act(async () => {
      hydrateRoot(host, login);
    });

    await waitFor(() => expect(titleOf(host)).toBe("Sign in"));
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
    host.remove();
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = { projectId: "t23-0", proxyPath: "https://flow.test.invalid" };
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
    const globalProject = { projectId: "t24-0", proxyPath: "https://flow.test.invalid" };
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = renderToString(<ZitadelLogin project={globalProject} purpose="register" />);

    await act(async () => {
      hydrateRoot(host, <ZitadelLogin project={globalProject} purpose="register" />);
    });

    await waitFor(() => expect(titleOf(host)).toBe("Create your account"));
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const globalProject = { projectId: "t25-0", proxyPath: "https://flow.test.invalid" };
    const { container } = render(<ZitadelLogin project={globalProject} purpose="register" />);

    await waitFor(() => expect(titleOf(container)).toBe("Create your account"));
  });
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = {
      projectId: "t26-0",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    };
    const { container } = render(<ZitadelLogin project={keyedProject} />);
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
    ["heading", "Custom", ""],
    ["logoutLabel", "Leave", ""],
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

  it.each([
    ["ZitadelLogout", ZitadelLogout, widgetTags.logout],
    ["ZitadelSession", ZitadelSession, widgetTags.session],
  ] as const)("%s forwards lang to the element", (_name, Widget, tag) => {
    const { container } = render(<Widget project={project} lang="de" />);

    expect(widgetIn(container, tag).lang).toBe("de");
  });

  it("ZitadelLogout restores the default theme", () => {
    const { container, rerender } = render(<ZitadelLogout project={project} theme="light" />);
    const el = widgetIn(container, widgetTags.logout);
    expect(el.theme).toBe("light");

    rerender(<ZitadelLogout project={project} theme={undefined} />);

    expect(el.theme).toBe("");
  });
});

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const { container } = render(<ZitadelLogin {...loginConfig} />);
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    await firstStepShown(el!);
    expect(elementValues(el!, loginConfig)).toEqual({ ...loginConfig, ...handleWins });
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = render(<ZitadelSession {...sessionConfig} />);
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual({ ...sessionConfig, ...handleWins });
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = render(<ZitadelLogout {...logoutConfig} />);
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual({ ...logoutConfig, ...handleWins });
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

describeStandardAttributes<ForwardedAttributes, WidgetProps>({
  it,
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

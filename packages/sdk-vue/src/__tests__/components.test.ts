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

import { render, waitFor } from "@testing-library/vue";
import { applyTerminalResume } from "@zitadel/api-mock";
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
import { createSSRApp, defineComponent, h, nextTick, shallowRef, type Ref } from "vue";
import { renderToString } from "vue/server-renderer";

import ZitadelLogin from "../components/ZitadelLogin";
import ZitadelLogout from "../components/ZitadelLogout";
import ZitadelSession from "../components/ZitadelSession";
import ZitadelMyProfile from "../components/ZitadelMyProfile";
import ZitadelMyDetails from "../components/ZitadelMyDetails";
import ZitadelMyPassword from "../components/ZitadelMyPassword";
import ZitadelMyAccounts from "../components/ZitadelMyAccounts";
import ZitadelMyApps from "../components/ZitadelMyApps";
import ZitadelMyPasskeys from "../components/ZitadelMyPasskeys";
import ZitadelMyDeletion from "../components/ZitadelMyDeletion";
import ZitadelMySessions from "../components/ZitadelMySessions";
import { widgetHandlers } from "../components/events";
import { businessLocales, configureZitadel } from "../index";

import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";
import type {
  ZitadelMyProfileProps,
  ZitadelMyPasswordProps,
  ZitadelMyAccountsProps,
  ZitadelMyAppsProps,
  ZitadelMyPasskeysProps,
  ZitadelMyDeletionProps,
  ZitadelMyDetailsProps,
  ZitadelMySessionsProps,
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelSessionProps,
} from "../types";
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

function mountWithInstanceRef(
  child:
    | typeof ZitadelMyPassword
    | typeof ZitadelMyAccounts
    | typeof ZitadelMyApps
    | typeof ZitadelMyPasskeys
    | typeof ZitadelMyDeletion
    | typeof ZitadelMyProfile
    | typeof ZitadelMyDetails
    | typeof ZitadelMySessions
    | typeof ZitadelLogin
    | typeof ZitadelLogout
    | typeof ZitadelSession,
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
  return SIGNED_IN_CONTENT;
};

const SignedOutText = () => {
  return SIGNED_OUT_CONTENT;
};

/**
 * Both session components side by side, each around the content the shared cases look for.
 */
const SessionComponents = defineComponent({
  setup() {
    return () => {
      return h("table", [
        h("tbody", [
          h(ZitadelSignedIn, null, {
            default: () => {
              return h("tr", [
                h("td", [
                  h(SignedInText),
                  h(ZitadelSignedOut, null, { default: () => NESTED_CONTENT }),
                ]),
              ]);
            },
          }),
          h(ZitadelSignedOut, null, {
            default: () => {
              return h("tr", [
                h("td", [
                  h(SignedOutText),
                  h(ZitadelSignedIn, null, { default: () => NESTED_CONTENT }),
                ]),
              ]);
            },
          }),
        ]),
      ]);
    };
  },
});

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const { container, unmount } = render(SessionComponents);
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
      defineComponent(() => {
        return () => {
          return [
            h(ZitadelSignedIn, null, () => {
              return read(SIGNED_IN_CONTENT);
            }),
            h(ZitadelSignedOut, null, () => {
              return read(SIGNED_OUT_CONTENT);
            }),
          ];
        };
      }),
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
    type Accepted = InstanceType<typeof ZitadelLogin>["$props"];

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = InstanceType<typeof ZitadelLogout>["$props"];

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelMyProfileProps is accepted by ZitadelMyProfile", () => {
    type Accepted = InstanceType<typeof ZitadelMyProfile>["$props"];

    expectTypeOf<keyof ZitadelMyProfileProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyProfileProps>().toExtend<Accepted>();
  });

  it("ZitadelMyDetailsProps is accepted by ZitadelMyDetails", () => {
    type Accepted = InstanceType<typeof ZitadelMyDetails>["$props"];

    expectTypeOf<keyof ZitadelMyDetailsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDetailsProps>().toExtend<Accepted>();
  });

  it("ZitadelMySessionsProps is accepted by ZitadelMySessions", () => {
    type Accepted = InstanceType<typeof ZitadelMySessions>["$props"];

    expectTypeOf<keyof ZitadelMySessionsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMySessionsProps>().toExtend<Accepted>();
  });

  it("ZitadelMyPasswordProps is accepted by ZitadelMyPassword", () => {
    type Accepted = InstanceType<typeof ZitadelMyPassword>["$props"];

    expectTypeOf<keyof ZitadelMyPasswordProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasswordProps>().toExtend<Accepted>();
  });

  it("ZitadelMyAccountsProps is accepted by ZitadelMyAccounts", () => {
    type Accepted = InstanceType<typeof ZitadelMyAccounts>["$props"];

    expectTypeOf<keyof ZitadelMyAccountsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAccountsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyAppsProps is accepted by ZitadelMyApps", () => {
    type Accepted = InstanceType<typeof ZitadelMyApps>["$props"];

    expectTypeOf<keyof ZitadelMyAppsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAppsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyPasskeysProps is accepted by ZitadelMyPasskeys", () => {
    type Accepted = InstanceType<typeof ZitadelMyPasskeys>["$props"];

    expectTypeOf<keyof ZitadelMyPasskeysProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasskeysProps>().toExtend<Accepted>();
  });
  it("ZitadelMyDeletionProps is accepted by ZitadelMyDeletion", () => {
    type Accepted = InstanceType<typeof ZitadelMyDeletion>["$props"];

    expectTypeOf<keyof ZitadelMyDeletionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDeletionProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = InstanceType<typeof ZitadelSession>["$props"];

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

  it("shows the sign-in step after mounting with a project", async () => {
    const globalProject = configureZitadel(project);
    const { container } = render(ZitadelLogin, {
      props: { project: globalProject, purpose: "login" },
    });

    await waitFor(() => expect(titleOf(container)).toBe("Sign in"));
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(ZitadelLogin, {
      props: { projectId: "t8-0", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("t8-0");
    expect(el!.proxyPath).toBe("/__nextgen");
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

  it("keeps the properties the client render assigns", () => {
    const { container } = render(ZitadelLogin, { props: { project: handle } });
    const el = widgetIn(container, widgetTags.login);
    expect(el!.project).toBe(handle);
  });
});

describe("ZitadelLogout", () => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(ZitadelLogout, {
      props: { project },
      slots: {
        default: () => {
          return h("a", { slot: "actions", href: "/help" }, "Help");
        },
      },
    });

    expect(container.querySelector(`${widgetTags.logout} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", () => {
    const { container } = render(ZitadelLogout, { props: { project } });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(ZitadelLogout, {
      props: { projectId: "t16-0", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("t16-0");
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

  it("keeps the properties the client render assigns", () => {
    const { container } = render(ZitadelLogout, { props: { project: handle } });
    const el = widgetIn(container, widgetTags.logout);
    expect(el!.project).toBe(handle);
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
    const { container } = render(Widget, {
      props: { project },
      slots: {
        default: () => {
          return h("a", { slot: "actions", href: "/help" }, "Help");
        },
      },
    });

    expect(container.querySelector(`${tag} > [slot="actions"]`)).not.toBeNull();
  });

  it.each(Object.entries(ZITADEL_MY_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = render(Widget, {
        props: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      container.append(output);
      container.querySelector(tag)?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
    },
  );
});

describe("ZitadelSession", () => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(ZitadelSession, {
      props: { project },
      slots: {
        default: () => {
          return h("a", { slot: "actions", href: "/help" }, "Help");
        },
      },
    });

    expect(container.querySelector(`${widgetTags.session} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", () => {
    const { container } = render(ZitadelSession, { props: { project } });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", () => {
    const { container } = render(ZitadelSession, {
      props: { projectId: "t22-0", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("t22-0");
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

  it("keeps the properties the client render assigns", () => {
    const { container } = render(ZitadelSession, { props: { project: handle } });
    const el = widgetIn(container, widgetTags.session);
    expect(el!.project).toBe(handle);
  });
});

describe("hydrating a server-rendered login", () => {
  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = { projectId: "t26-0", proxyPath: "https://flow.test.invalid" };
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

    await waitFor(() => expect(titleOf(host)).toBe("Sign in"));
    expect(widgetIn(host, widgetTags.login)).toBe(rendered);
    host.remove();
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = { projectId: "t27-0", proxyPath: "https://flow.test.invalid" };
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

  it("shows the register step once hydrated", async () => {
    const globalProject = { projectId: "t29-0", proxyPath: "https://flow.test.invalid" };
    const app = () =>
      createSSRApp({
        render: () => h(ZitadelLogin, { project: globalProject, purpose: "register" }),
      });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await renderToString(app());

    app().mount(host);

    await waitFor(() => expect(titleOf(host)).toBe("Create your account"));
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const globalProject = { projectId: "t30-0", proxyPath: "https://flow.test.invalid" };
    const { container } = render(ZitadelLogin, {
      props: { project: globalProject, purpose: "register" },
    });

    await waitFor(() => expect(titleOf(container)).toBe("Create your account"));
  });

  it("runs a .once listener exactly once", async () => {
    applyTerminalResume();
    const globalProject = { projectId: "t28-0", proxyPath: "https://flow.test.invalid" };
    const completed: unknown[] = [];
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
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = {
      projectId: "t31-0",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    };
    const { container } = render(ZitadelLogin, { props: { project: keyedProject } });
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
    ["heading", "Custom", ""],
    ["logoutLabel", "Leave", ""],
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

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const { container } = render(ZitadelLogin, { props: { ...loginConfig } });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    await firstStepShown(el!);
    expect(elementValues(el!, loginConfig)).toEqual({ ...loginConfig, ...handleWins });
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", () => {
    const { container } = render(ZitadelSession, { props: { ...sessionConfig } });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual({ ...sessionConfig, ...handleWins });
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", () => {
    const { container } = render(ZitadelLogout, { props: { ...logoutConfig } });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual({ ...logoutConfig, ...handleWins });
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
  myProfile: InstanceType<typeof ZitadelMyProfile>["$props"];
  myDetails: InstanceType<typeof ZitadelMyDetails>["$props"];
  myPassword: InstanceType<typeof ZitadelMyPassword>["$props"];
  myAccounts: InstanceType<typeof ZitadelMyAccounts>["$props"];
  myApps: InstanceType<typeof ZitadelMyApps>["$props"];
  myPasskeys: InstanceType<typeof ZitadelMyPasskeys>["$props"];
  myDeletion: InstanceType<typeof ZitadelMyDeletion>["$props"];
  mySessions: InstanceType<typeof ZitadelMySessions>["$props"];
};

const staleOnRemoval: readonly string[] = [];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
  const Widget = {
    login: ZitadelLogin,
    logout: ZitadelLogout,
    session: ZitadelSession,
    myProfile: ZitadelMyProfile,
    myPassword: ZitadelMyPassword,
    myAccounts: ZitadelMyAccounts,
    myApps: ZitadelMyApps,
    myPasskeys: ZitadelMyPasskeys,
    myDeletion: ZitadelMyDeletion,
    myDetails: ZitadelMyDetails,
    mySessions: ZitadelMySessions,
  }[widget];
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

describeStandardAttributes<ForwardedAttributes, WidgetProps>({
  it,
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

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

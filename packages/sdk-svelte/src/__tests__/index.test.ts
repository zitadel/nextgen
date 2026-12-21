import { describeSessionComponents } from "@zitadel/client-sdk-contract/session-components";
import { sessionStore } from "@zitadel/sdk-core/session";
import { applySession } from "@zitadel/api-mock";
import SessionComponentsHarness from "./SessionComponentsHarness.svelte";
import SessionReadingHarness from "./SessionReadingHarness.svelte";
import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import { render, waitFor } from "@testing-library/svelte";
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
import { flushSync, hydrate, mount, unmount } from "svelte";
import { commands } from "vitest/browser";
import { describe, expect, expectTypeOf } from "vitest";

import { businessLocales, configureZitadel } from "../lib/index";
import AccountSlotHarness from "./lib/AccountSlotHarness.svelte";
import SlotHarness from "./lib/SlotHarness.svelte";
import type {
  ZitadelMyProfileProps,
  ZitadelMyPasswordProps,
  ZitadelMyAccountsProps,
  ZitadelMyAppsProps,
  ZitadelMyPasskeysProps,
  ZitadelMyDeletionProps,
  ZitadelMySessionsProps,
  ZitadelMyDetailsProps,
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelSessionProps,
} from "../lib/types";
import ZitadelLogin from "../lib/ZitadelLogin.svelte";
import ZitadelLogout from "../lib/ZitadelLogout.svelte";
import ZitadelSession from "../lib/ZitadelSession.svelte";
import ZitadelMyProfile from "../lib/ZitadelMyProfile.svelte";
import ZitadelMyPassword from "../lib/ZitadelMyPassword.svelte";
import ZitadelMyAccounts from "../lib/ZitadelMyAccounts.svelte";
import ZitadelMyApps from "../lib/ZitadelMyApps.svelte";
import ZitadelMyPasskeys from "../lib/ZitadelMyPasskeys.svelte";
import ZitadelMyDeletion from "../lib/ZitadelMyDeletion.svelte";
import ZitadelMySessions from "../lib/ZitadelMySessions.svelte";
import ZitadelMyDetails from "../lib/ZitadelMyDetails.svelte";

import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";
import type { Component, ComponentProps } from "svelte";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../lib/index";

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

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(SessionComponentsHarness, { target: host });
    flushSync();
    return {
      root: host,
      text: () => {
        flushSync();
        return host.textContent ?? "";
      },
      unmount: () => {
        void unmount(app);
        host.remove();
      },
    };
  },
  mountReading: async (read) => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const app = mount(SessionReadingHarness, { target: host, props: { read } });
    flushSync();
    return {
      root: host,
      text: () => {
        flushSync();
        return host.textContent ?? "";
      },
      unmount: () => {
        void unmount(app);
        host.remove();
      },
    };
  },
});

describeSharedConfigHelpers(sdk);

describe("the exported props types describe what the components accept", () => {
  it("ZitadelLoginProps is accepted by ZitadelLogin", () => {
    type Accepted = ComponentProps<typeof ZitadelLogin>;

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelLoginProps>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = ComponentProps<typeof ZitadelLogout>;

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelLogoutProps>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelMyProfileProps is accepted by ZitadelMyProfile", () => {
    type Accepted = ComponentProps<typeof ZitadelMyProfile>;

    expectTypeOf<keyof ZitadelMyProfileProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMyProfileProps>();
    expectTypeOf<ZitadelMyProfileProps>().toExtend<Accepted>();
  });

  it("ZitadelMyDetailsProps is accepted by ZitadelMyDetails", () => {
    type Accepted = ComponentProps<typeof ZitadelMyDetails>;

    expectTypeOf<keyof ZitadelMyDetailsProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMyDetailsProps>();
    expectTypeOf<ZitadelMyDetailsProps>().toExtend<Accepted>();
  });
  it("ZitadelMySessionsProps is accepted by ZitadelMySessions", () => {
    type Accepted = ComponentProps<typeof ZitadelMySessions>;

    expectTypeOf<keyof ZitadelMySessionsProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMySessionsProps>();
    expectTypeOf<ZitadelMySessionsProps>().toExtend<Accepted>();
  });

  it("ZitadelMyPasswordProps is accepted by ZitadelMyPassword", () => {
    type Accepted = ComponentProps<typeof ZitadelMyPassword>;

    expectTypeOf<keyof ZitadelMyPasswordProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMyPasswordProps>();
    expectTypeOf<ZitadelMyPasswordProps>().toExtend<Accepted>();
  });

  it("ZitadelMyAccountsProps is accepted by ZitadelMyAccounts", () => {
    type Accepted = ComponentProps<typeof ZitadelMyAccounts>;

    expectTypeOf<keyof ZitadelMyAccountsProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMyAccountsProps>();
    expectTypeOf<ZitadelMyAccountsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyAppsProps is accepted by ZitadelMyApps", () => {
    type Accepted = ComponentProps<typeof ZitadelMyApps>;

    expectTypeOf<keyof ZitadelMyAppsProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMyAppsProps>();
    expectTypeOf<ZitadelMyAppsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyPasskeysProps is accepted by ZitadelMyPasskeys", () => {
    type Accepted = ComponentProps<typeof ZitadelMyPasskeys>;

    expectTypeOf<keyof ZitadelMyPasskeysProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMyPasskeysProps>();
    expectTypeOf<ZitadelMyPasskeysProps>().toExtend<Accepted>();
  });
  it("ZitadelMyDeletionProps is accepted by ZitadelMyDeletion", () => {
    type Accepted = ComponentProps<typeof ZitadelMyDeletion>;

    expectTypeOf<keyof ZitadelMyDeletionProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelMyDeletionProps>();
    expectTypeOf<ZitadelMyDeletionProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = ComponentProps<typeof ZitadelSession>;

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<keyof Accepted>().toExtend<keyof ZitadelSessionProps>();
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
      props: { projectId: "t4-0", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("t4-0");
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
    expect(el!.locales).toBe(locales);
    expect(el!.lang).toBe("de");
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
  it("passes its children to the slots of the element", () => {
    const { container } = render(SlotHarness, { props: { project } });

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
      props: { projectId: "t11-0", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("t11-0");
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
    const { container } = render(AccountSlotHarness, {
      props: { project, Widget: Widget as Component<ZitadelMyProfileProps> },
    });

    expect(container.querySelector(`${tag} > [slot="actions"]`)).not.toBeNull();
  });

  it.each(Object.entries(ZITADEL_MY_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = render(Widget as Component<ZitadelMyProfileProps>, {
        props: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      document.body.append(output);
      container.querySelector(tag)?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
      output.remove();
    },
  );
});

describe("ZitadelSession", () => {
  it("passes its children to the slots of the element", () => {
    const { container } = render(SlotHarness, { props: { project } });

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
      props: { projectId: "t16-0", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("t16-0");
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

describe("hydrating a server-rendered login", () => {
  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = { projectId: "t28-0", proxyPath: "https://flow.test.invalid" };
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

    await waitFor(() => expect(titleOf(host)).toBe("Sign in"));
    expect(widgetIn(host, widgetTags.login)).toBe(rendered);
    await unmount(app);
    host.remove();
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = { projectId: "t29-0", proxyPath: "https://flow.test.invalid" };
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

  it("shows the register step once hydrated", async () => {
    const globalProject = { projectId: "t27-0", proxyPath: "https://flow.test.invalid" };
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

    await waitFor(() => expect(titleOf(host)).toBe("Create your account"));
    await unmount(app);
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const globalProject = { projectId: "t30-0", proxyPath: "https://flow.test.invalid" };
    const { container } = render(ZitadelLogin, {
      props: { project: globalProject, purpose: "register" },
    });

    await waitFor(() => expect(titleOf(container)).toBe("Create your account"));
  });
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = {
      projectId: "t20-0",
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

describe("lang reaches the element and leaves it when unset", () => {
  it.each([
    [
      "ZitadelLogout",
      () => render(ZitadelLogout, { props: { project, lang: "de" } }),
      widgetTags.logout,
    ],
    [
      "ZitadelSession",
      () => render(ZitadelSession, { props: { project, lang: "de" } }),
      widgetTags.session,
    ],
    [
      "ZitadelMyProfile",
      () => render(ZitadelMyProfile, { props: { project, lang: "de" } }),
      widgetTags.myProfile,
    ],
    [
      "ZitadelMyDetails",
      () => render(ZitadelMyDetails, { props: { project, lang: "de" } }),
      widgetTags.myDetails,
    ],
    [
      "ZitadelMySessions",
      () => render(ZitadelMySessions, { props: { project, lang: "de" } }),
      widgetTags.mySessions,
    ],
    [
      "ZitadelMyPassword",
      () => render(ZitadelMyPassword, { props: { project, lang: "de" } }),
      widgetTags.myPassword,
    ],
    [
      "ZitadelMyAccounts",
      () => render(ZitadelMyAccounts, { props: { project, lang: "de" } }),
      widgetTags.myAccounts,
    ],
    [
      "ZitadelMyApps",
      () => render(ZitadelMyApps, { props: { project, lang: "de" } }),
      widgetTags.myApps,
    ],
    [
      "ZitadelMyPasskeys",
      () => render(ZitadelMyPasskeys, { props: { project, lang: "de" } }),
      widgetTags.myPasskeys,
    ],
    [
      "ZitadelMyDeletion",
      () => render(ZitadelMyDeletion, { props: { project, lang: "de" } }),
      widgetTags.myDeletion,
    ],
  ] as const)(
    "%s forwards lang and removes the attribute when lang is unset",
    async (_name, mount, tag) => {
      const { container, rerender } = mount();
      const el = widgetIn(container, tag);
      expect(el.lang).toBe("de");

      await rerender({ lang: undefined });

      expect(el.hasAttribute("lang")).toBe(false);
    },
  );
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
  mySessions: ZitadelMySessionsProps;
  myPassword: ZitadelMyPasswordProps;
  myAccounts: ZitadelMyAccountsProps;
  myApps: ZitadelMyAppsProps;
  myPasskeys: ZitadelMyPasskeysProps;
  myDeletion: ZitadelMyDeletionProps;
  myDetails: ZitadelMyDetailsProps;
};

const staleOnRemoval: readonly string[] = ["title"];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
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
    myProfile: () => render(ZitadelMyProfile, { props }),
    mySessions: () => render(ZitadelMySessions, { props }),
    myPassword: () => render(ZitadelMyPassword, { props }),
    myAccounts: () => render(ZitadelMyAccounts, { props }),
    myApps: () => render(ZitadelMyApps, { props }),
    myPasskeys: () => render(ZitadelMyPasskeys, { props }),
    myDeletion: () => render(ZitadelMyDeletion, { props }),
    myDetails: () => render(ZitadelMyDetails, { props }),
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

describeStandardAttributes<ForwardedAttributes, WidgetProps>({
  it,
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

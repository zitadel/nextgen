import {
  describeSessionComponents,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { commands } from "vitest/browser";
import { sessionStore } from "@zitadel/sdk-core/session";
import { applySession } from "@zitadel/api-mock";
import {
  SessionChangesWhileMountingHarness,
  SessionReadingHarness,
  SessionComponentsHarness,
} from "./session-components-harness";
import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
  ZitadelMyProfile as ZitadelMyProfileElement,
  ZitadelMyDetails as ZitadelMyDetailsElement,
  ZitadelMyPassword as ZitadelMyPasswordElement,
  ZitadelMyAccounts as ZitadelMyAccountsElement,
  ZitadelMyApps as ZitadelMyAppsElement,
  ZitadelMyPasskeys as ZitadelMyPasskeysElement,
  ZitadelMyDeletion as ZitadelMyDeletionElement,
  ZitadelMySessions as ZitadelMySessionsElement,
} from "@zitadel/components";

import { $, createSignal, render, type Signal, noSerialize } from "@qwik.dev/core";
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
import { describe, expect, expectTypeOf, onTestFinished } from "vitest";

import {
  elementValues,
  firstStepShown,
  handleWins,
  loginConfig,
  logoutConfig,
  sessionConfig,
} from "./config-parity";
import {
  LoginConfigHarness,
  LogoutConfigHarness,
  SessionConfigHarness,
} from "./config-parity-harness";
import { PasswordToggleHarness, ResumeFlowIdHarness } from "./login-prop-harness";
import { resume, serverMarkup } from "./resume-server-markup";
import { UnsetPropHarness } from "./unset-prop-harness";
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
  type ZitadelMyDetailsProps,
  ZitadelMySessions,
  type ZitadelMySessionsProps,
} from "../index";

import {
  type Attributes,
  cssProperties,
  describeStandardAttributes,
} from "@zitadel/client-sdk-contract/standard-attributes";
import type { PropsOf } from "@qwik.dev/core";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../index";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

function attributesOf(host: HTMLElement, tag: string, names: readonly string[]) {
  const el = host.querySelector(tag);
  return Object.fromEntries(names.map((name) => [name, el?.getAttribute(name) ?? null]));
}

const macrotask = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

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

async function renderWidget(jsx: Parameters<typeof render>[1]): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  await render(host, jsx);
  return host;
}

async function dispatchUntilForwarded(
  el: Element,
  eventName: string,
  detail: Record<string, unknown>,
  received: readonly Record<string, unknown>[],
): Promise<void> {
  const budgetMs = 10_000;
  const deadline = Date.now() + budgetMs;
  while (!received.includes(detail)) {
    el.dispatchEvent(new CustomEvent(eventName, { detail }));
    if (received.includes(detail)) {
      return;
    }
    if (Date.now() > deadline) {
      throw new Error(`listener for "${eventName}" never forwarded within ${budgetMs}ms`);
    }
    await macrotask();
  }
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

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const page = await render(host, <SessionComponentsHarness />);
    return {
      root: host,
      text: () => {
        const shown = host.cloneNode(true) as HTMLElement;
        for (const script of shown.querySelectorAll("script")) {
          script.remove();
        }
        return shown.textContent ?? "";
      },
      unmount: () => {
        page.cleanup();
        host.remove();
      },
    };
  },
  mountReading: async (read) => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const host = document.createElement("div");
    document.body.appendChild(host);
    const page = await render(host, <SessionReadingHarness read={noSerialize(read)} />);
    return {
      root: host,
      text: () => {
        return host.textContent ?? "";
      },
      unmount: () => {
        page.cleanup();
        host.remove();
      },
    };
  },
});

describe("the session components while the session changes during their mount", () => {
  it("show the newest answer, also when an earlier mount had the same one", async () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    applySession({ project_id: "session-components", user_id: "user-1" });
    await sessionStore().refresh();
    const host = document.createElement("div");
    document.body.appendChild(host);
    const page = await render(host, <SessionChangesWhileMountingHarness />);
    onTestFinished(() => {
      page.cleanup();
      host.remove();
    });
    const shown = () => {
      return Array.from(host.querySelectorAll("p"), (item) => {
        return item.textContent;
      });
    };
    await expect.poll(shown).toEqual([SIGNED_IN_CONTENT]);

    host.querySelector("button")!.click();
    await expect.poll(shown).toEqual([]);
    applySession(null);
    await sessionStore().refresh();
    host.querySelector("button")!.click();

    await expect.poll(shown, { timeout: 5_000 }).toEqual([SIGNED_IN_CONTENT]);
    expect(sessionStore().getSnapshot().status).toBe("authenticated");
  });
});

describe("the session components on a resumed page", () => {
  it.for([
    {
      state: "a user is signed in",
      session: { project_id: "session-components", user_id: "user-1" },
      content: SIGNED_IN_CONTENT,
    },
    { state: "no user is signed in", session: null, content: SIGNED_OUT_CONTENT },
  ])("show the server-rendered content while $state", async ({ session, content }) => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    applySession(session);
    await sessionStore().refresh();
    const host = document.createElement("div");
    onTestFinished(() => {
      host.remove();
    });
    host.innerHTML = await commands.renderSessionComponents();
    document.body.appendChild(host);

    resume(host);

    await expect
      .poll(() => {
        return Array.from(host.querySelectorAll("tbody > tr"), (row) => {
          return row.textContent;
        });
      })
      .toEqual([content]);
  });
});

describeSharedConfigHelpers(sdk);

describe("the exported props types describe what the components accept", () => {
  it("ZitadelLoginProps is accepted by ZitadelLogin", () => {
    type Accepted = PropsOf<typeof ZitadelLogin>;

    expectTypeOf<keyof ZitadelLoginProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLoginProps>().toExtend<Accepted>();
  });

  it("ZitadelLogoutProps is accepted by ZitadelLogout", () => {
    type Accepted = PropsOf<typeof ZitadelLogout>;

    expectTypeOf<keyof ZitadelLogoutProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelLogoutProps>().toExtend<Accepted>();
  });

  it("ZitadelMyProfileProps is accepted by ZitadelMyProfile", () => {
    type Accepted = PropsOf<typeof ZitadelMyProfile>;

    expectTypeOf<keyof ZitadelMyProfileProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyProfileProps>().toExtend<Accepted>();
  });

  it("ZitadelMyDetailsProps is accepted by ZitadelMyDetails", () => {
    type Accepted = PropsOf<typeof ZitadelMyDetails>;

    expectTypeOf<keyof ZitadelMyDetailsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDetailsProps>().toExtend<Accepted>();
  });

  it("ZitadelMySessionsProps is accepted by ZitadelMySessions", () => {
    type Accepted = PropsOf<typeof ZitadelMySessions>;

    expectTypeOf<keyof ZitadelMySessionsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMySessionsProps>().toExtend<Accepted>();
  });

  it("ZitadelMyPasswordProps is accepted by ZitadelMyPassword", () => {
    type Accepted = PropsOf<typeof ZitadelMyPassword>;

    expectTypeOf<keyof ZitadelMyPasswordProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasswordProps>().toExtend<Accepted>();
  });

  it("ZitadelMyAccountsProps is accepted by ZitadelMyAccounts", () => {
    type Accepted = PropsOf<typeof ZitadelMyAccounts>;

    expectTypeOf<keyof ZitadelMyAccountsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAccountsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyAppsProps is accepted by ZitadelMyApps", () => {
    type Accepted = PropsOf<typeof ZitadelMyApps>;

    expectTypeOf<keyof ZitadelMyAppsProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyAppsProps>().toExtend<Accepted>();
  });
  it("ZitadelMyPasskeysProps is accepted by ZitadelMyPasskeys", () => {
    type Accepted = PropsOf<typeof ZitadelMyPasskeys>;

    expectTypeOf<keyof ZitadelMyPasskeysProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyPasskeysProps>().toExtend<Accepted>();
  });
  it("ZitadelMyDeletionProps is accepted by ZitadelMyDeletion", () => {
    type Accepted = PropsOf<typeof ZitadelMyDeletion>;

    expectTypeOf<keyof ZitadelMyDeletionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelMyDeletionProps>().toExtend<Accepted>();
  });

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = PropsOf<typeof ZitadelSession>;

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("ZitadelLogin", () => {
  it("binds the project handle as a property", async () => {
    const host = await renderWidget(<ZitadelLogin project={project} purpose="login" />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("shows the sign-in step after mounting with a project", async () => {
    const globalProject = configureZitadel(project);
    const host = await renderWidget(<ZitadelLogin project={globalProject} purpose="login" />);

    await expect.poll(() => titleOf(host)).toBe("Sign in");
  });

  it("binds discrete projectId/proxyPath", async () => {
    const host = await renderWidget(<ZitadelLogin projectId="t8-0" proxyPath="/__nextgen" />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("t8-0");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards locales and lang to the widget", async () => {
    const locales = { en: { "identifier.title": "Welcome back" } };
    const host = await renderWidget(<ZitadelLogin project={project} locales={locales} lang="de" />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.locales).toEqual(locales);
    expect(el!.lang).toBe("de");
  });

  it("forwards resumeFlowId to the widget", async () => {
    const host = await renderWidget(<ZitadelLogin project={project} resumeFlowId="flow_123" />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("flow_123");
  });

  it("reads a null resumeFlowId as no handle", async () => {
    const host = await renderWidget(<ZitadelLogin project={project} resumeFlowId={null} />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("");
  });

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const received: Record<string, unknown>[] = [];
      const host = await renderWidget(
        <ZitadelLogin
          project={project}
          {...{
            [`${handlerProp}$`]: $((detail: Record<string, unknown>) => {
              received.push(detail);
            }),
          }}
        />,
      );
      const el = host.querySelector(widgetTags.login);
      expect(el).not.toBeNull();
      const detail = { probe: eventName };
      await dispatchUntilForwarded(el!, eventName, detail, received);
      expect(received).toContain(detail);
    },
  );

  it("gives the ref the rendered widget element", async () => {
    const consumerRef = { value: undefined } as Signal<ZitadelLoginElement | undefined>;
    const host = await renderWidget(<ZitadelLogin project={project} ref={consumerRef} />);
    await macrotask();
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(consumerRef.value).toBe(el);
    expect(consumerRef.value?.tagName.toLowerCase()).toBe(widgetTags.login);
  });

  it("emits its config as attributes, which survive SSR resume", async () => {
    const host = await renderWidget(
      <ZitadelLogin
        project={{ projectId: "qr-1", proxyPath: "/__nextgen", url: "http://auth.test" }}
        purpose="register"
        postSignInUrl="/profile"
        flowName="signup"
        suppressHeader
        suppressPasswordToggle
      />,
    );

    expect(
      attributesOf(host, widgetTags.login, [
        "project-id",
        "proxy-path",
        "url",
        "purpose",
        "post-sign-in-url",
        "flow-name",
        "suppress-header",
        "suppress-password-toggle",
      ]),
    ).toEqual({
      "project-id": "qr-1",
      "proxy-path": "/__nextgen",
      url: "http://auth.test",
      purpose: "register",
      "post-sign-in-url": "/profile",
      "flow-name": "signup",
      "suppress-header": "",
      "suppress-password-toggle": "",
    });
  });

  it("emits the discrete project id and proxy path as attributes", async () => {
    const host = await renderWidget(<ZitadelLogin projectId="t6-0" proxyPath="/__nextgen" />);

    expect(attributesOf(host, widgetTags.login, ["project-id", "proxy-path", "purpose"])).toEqual({
      "project-id": "t6-0",
      "proxy-path": "/__nextgen",
      purpose: "login",
    });
  });

  it("binds an empty proxyPath as the origin root, matching its attribute", async () => {
    const received: Record<string, unknown>[] = [];
    const host = await renderWidget(
      <ZitadelLogin
        projectId="t9-0"
        proxyPath=""
        onFlowStep$={$((detail: object) => {
          received.push(detail as Record<string, unknown>);
        })}
      />,
    );
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    await dispatchUntilForwarded(el!, "zitadel-flow-step", { probe: 1 }, received);
    expect(el!.getAttribute("proxy-path")).toBe("/");
    expect(el!.proxyPath).toBe("/");
  });
});

describe("the account section wrappers", () => {
  it.each([
    ["zitadel-my-profile", ZitadelMyProfile],
    ["zitadel-my-details", ZitadelMyDetails],
    ["zitadel-my-sessions", ZitadelMySessions],
    ["zitadel-my-password", ZitadelMyPassword],
    ["zitadel-my-accounts", ZitadelMyAccounts],
    ["zitadel-my-apps", ZitadelMyApps],
    ["zitadel-my-passkeys", ZitadelMyPasskeys],
    ["zitadel-my-deletion", ZitadelMyDeletion],
  ] as const)("passes the children of %s to its slots", async (tag, Section) => {
    const host = await renderWidget(
      <Section project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </Section>,
    );

    expect(host.querySelector(`${tag} > [slot="actions"]`)).not.toBeNull();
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
] as const)("%s account events", (_name, Widget, tag) => {
  it.each(Object.entries(ZITADEL_MY_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const received: Record<string, unknown>[] = [];
      const host = await renderWidget(
        <Widget
          project={project}
          {...{
            [`${handlerProp}$`]: $((detail: Record<string, unknown>) => {
              received.push(detail);
            }),
          }}
        />,
      );
      const el = host.querySelector(tag);
      expect(el).not.toBeNull();
      const detail = { probe: eventName };
      await dispatchUntilForwarded(el!, eventName, detail, received);
      expect(received).toContain(detail);
    },
  );
});

describe("ZitadelLogout", () => {
  it("passes its children to the slots of the element", async () => {
    const host = await renderWidget(
      <ZitadelLogout project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </ZitadelLogout>,
    );

    expect(host.querySelector(`${widgetTags.logout} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", async () => {
    const host = await renderWidget(<ZitadelLogout project={project} />);
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const host = await renderWidget(<ZitadelLogout projectId="t18-0" proxyPath="/__nextgen" />);
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("t18-0");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const received: Record<string, unknown>[] = [];
      const host = await renderWidget(
        <ZitadelLogout
          project={project}
          {...{
            [`${handlerProp}$`]: $((detail: Record<string, unknown>) => {
              received.push(detail);
            }),
          }}
        />,
      );
      const el = host.querySelector(widgetTags.logout);
      expect(el).not.toBeNull();
      const detail = { probe: eventName };
      await dispatchUntilForwarded(el!, eventName, detail, received);
      expect(received).toContain(detail);
    },
  );

  it("gives the ref the rendered widget element", async () => {
    const consumerRef = { value: undefined } as Signal<ZitadelLogoutElement | undefined>;
    const host = await renderWidget(<ZitadelLogout project={project} ref={consumerRef} />);
    await macrotask();
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(consumerRef.value).toBe(el);
    expect(consumerRef.value?.tagName.toLowerCase()).toBe(widgetTags.logout);
  });

  it("emits its config as attributes, which survive SSR resume", async () => {
    const host = await renderWidget(
      <ZitadelLogout
        project={{ projectId: "qr-2", proxyPath: "/__nextgen" }}
        postSignOutUrl="/login"
      />,
    );

    expect(
      attributesOf(host, widgetTags.logout, ["project-id", "proxy-path", "post-sign-out-url"]),
    ).toEqual({
      "project-id": "qr-2",
      "proxy-path": "/__nextgen",
      "post-sign-out-url": "/login",
    });
  });

  it("binds an empty proxyPath as the origin root, matching its attribute", async () => {
    const received: Record<string, unknown>[] = [];
    const host = await renderWidget(
      <ZitadelLogout
        projectId="t19-0"
        proxyPath=""
        onSignout$={$((detail: object) => {
          received.push(detail as Record<string, unknown>);
        })}
      />,
    );
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    await dispatchUntilForwarded(el!, "zitadel-signout", { probe: 1 }, received);
    expect(el!.getAttribute("proxy-path")).toBe("/");
    expect(el!.proxyPath).toBe("/");
  });
});

describe("ZitadelSession", () => {
  it("passes its children to the slots of the element", async () => {
    const host = await renderWidget(
      <ZitadelSession project={project}>
        <a slot="actions" href="/help">
          Help
        </a>
      </ZitadelSession>,
    );

    expect(host.querySelector(`${widgetTags.session} > [slot="actions"]`)).not.toBeNull();
  });

  it("binds the project handle as a property", async () => {
    const host = await renderWidget(<ZitadelSession project={project} />);
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const host = await renderWidget(<ZitadelSession projectId="t25-0" proxyPath="/__nextgen" />);
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("t25-0");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards the surface variant/theme", async () => {
    const host = await renderWidget(
      <ZitadelSession project={project} variant="page" theme="light" suppressHeader={true} />,
    );
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.variant).toBe("page");
    expect(el!.theme).toBe("light");
    expect(el!.suppressHeader).toBe(true);
  });

  it.each(Object.entries(ZITADEL_SESSION_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const received: Record<string, unknown>[] = [];
      const host = await renderWidget(
        <ZitadelSession
          project={project}
          {...{
            [`${handlerProp}$`]: $((detail: Record<string, unknown>) => {
              received.push(detail);
            }),
          }}
        />,
      );
      const el = host.querySelector(widgetTags.session);
      expect(el).not.toBeNull();
      const detail = { probe: eventName };
      await dispatchUntilForwarded(el!, eventName, detail, received);
      expect(received).toContain(detail);
    },
  );

  it("gives the ref the rendered widget element", async () => {
    const consumerRef = { value: undefined } as Signal<ZitadelSessionElement | undefined>;
    const host = await renderWidget(<ZitadelSession project={project} ref={consumerRef} />);
    await macrotask();
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(consumerRef.value).toBe(el);
    expect(consumerRef.value?.tagName.toLowerCase()).toBe(widgetTags.session);
  });

  it("emits its config as attributes, which survive SSR resume", async () => {
    const host = await renderWidget(
      <ZitadelSession
        project={{ projectId: "qr-3", proxyPath: "/__nextgen" }}
        postSignOutUrl="/login"
        heading="Hi"
        logoutLabel="Leave"
      />,
    );

    expect(
      attributesOf(host, widgetTags.session, [
        "project-id",
        "proxy-path",
        "post-sign-out-url",
        "heading",
        "logout-label",
      ]),
    ).toEqual({
      "project-id": "qr-3",
      "proxy-path": "/__nextgen",
      "post-sign-out-url": "/login",
      heading: "Hi",
      "logout-label": "Leave",
    });
  });

  it("binds an empty proxyPath as the origin root, matching its attribute", async () => {
    const received: Record<string, unknown>[] = [];
    const host = await renderWidget(
      <ZitadelSession
        projectId="t26-0"
        proxyPath=""
        onSignout$={$((detail: object) => {
          received.push(detail as Record<string, unknown>);
        })}
      />,
    );
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    await dispatchUntilForwarded(el!, "zitadel-signout", { probe: 1 }, received);
    expect(el!.getAttribute("proxy-path")).toBe("/");
    expect(el!.proxyPath).toBe("/");
  });
});

describe("hydrating a server-rendered login", () => {
  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = { projectId: "t33-0", proxyPath: "https://flow.test.invalid" };
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await serverMarkup({ project: globalProject, resumeFlowId: "flow_123" });
    const rendered = host.querySelector(widgetTags.login);
    expect(rendered?.getAttribute("resume-flow-id")).toBe("flow_123");

    resume(host);

    await expect.poll(() => titleOf(host)).toBe("Sign in");
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
    host.remove();
  });

  it("shows the register step once hydrated", async () => {
    const globalProject = { projectId: "t32-0", proxyPath: "https://flow.test.invalid" };
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await serverMarkup({ project: globalProject, purpose: "register" });

    resume(host);

    await expect.poll(() => titleOf(host)).toBe("Create your account");
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const host = await renderWidget(<ZitadelLogin project={project} purpose="register" />);

    await expect.poll(() => titleOf(host)).toBe("Create your account");
  });
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = {
      projectId: "t30-0",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    };
    const host = await renderWidget(<ZitadelLogin project={keyedProject} />);
    const el = widgetIn(host, widgetTags.login);

    expect(el.project).toBe(keyedProject);
    await expect.poll(() => titleOf(host)).toBe("Sign in");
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
  ] as const)("ZitadelSession keeps the default %s", async (prop, expected) => {
    const host = await renderWidget(<ZitadelSession project={project} />);
    await macrotask();

    expect(widgetIn(host, widgetTags.session)[prop]).toBe(expected);
  });

  it.each([
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
    ["lang", ""],
    ["suppressPasswordToggle", false],
  ] as const)("ZitadelLogin keeps the default %s", async (prop, expected) => {
    const host = await renderWidget(<ZitadelLogin project={project} />);
    await macrotask();

    expect(widgetIn(host, widgetTags.login)[prop]).toBe(expected);
  });

  it("ZitadelLogout keeps the default theme", async () => {
    const host = await renderWidget(<ZitadelLogout project={project} />);
    await macrotask();

    expect(widgetIn(host, widgetTags.logout).theme).toBe("");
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
    const value = createSignal<string | boolean | undefined>(given);
    const host = await renderWidget(
      <UnsetPropHarness widget="session" prop={prop} value={value} />,
    );
    const el = () => widgetIn(host, widgetTags.session);
    await expect.poll(() => el()[prop]).toBe(given);

    value.value = undefined;

    await expect.poll(() => el()[prop]).toBe(expected);
  });

  it.each([
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
    ["lang", "de", ""],
    ["suppressPasswordToggle", true, false],
  ] as const)("ZitadelLogin restores the default %s", async (prop, given, expected) => {
    const value = createSignal<string | boolean | undefined>(given);
    const host = await renderWidget(<UnsetPropHarness widget="login" prop={prop} value={value} />);
    const el = () => widgetIn(host, widgetTags.login);
    await expect.poll(() => el()[prop]).toBe(given);

    value.value = undefined;

    await expect.poll(() => el()[prop]).toBe(expected);
  });

  it("ZitadelLogout restores the default theme", async () => {
    const value = createSignal<string | boolean | undefined>("light");
    const host = await renderWidget(
      <UnsetPropHarness widget="logout" prop="theme" value={value} />,
    );
    const el = () => widgetIn(host, widgetTags.logout);
    await expect.poll(() => el().theme).toBe("light");

    value.value = undefined;

    await expect.poll(() => el().theme).toBe("");
  });

  it("returns to the default when the prop goes from true back to unset", async () => {
    const suppress = createSignal<boolean | undefined>(true);
    const host = await renderWidget(<PasswordToggleHarness suppress={suppress} />);
    const el = () => widgetIn(host, widgetTags.login);
    await expect.poll(() => el().suppressPasswordToggle).toBe(true);

    suppress.value = undefined;

    await expect.poll(() => el().suppressPasswordToggle).toBe(false);
  });

  it("drops the handle when the prop goes from a value back to unset", async () => {
    const handle = createSignal<string | undefined>("flow_123");
    const host = await renderWidget(<ResumeFlowIdHarness handle={handle} />);
    const el = () => widgetIn(host, widgetTags.login);
    await expect.poll(() => el().resumeFlowId).toBe("flow_123");

    handle.value = undefined;

    await expect.poll(() => el().resumeFlowId).toBe("");
  });
});

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const host = await renderWidget(<LoginConfigHarness />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    await firstStepShown(el!);
    expect(elementValues(el!, loginConfig)).toEqual({ ...loginConfig, ...handleWins });
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", async () => {
    const host = await renderWidget(<SessionConfigHarness />);
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual({ ...sessionConfig, ...handleWins });
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", async () => {
    const host = await renderWidget(<LogoutConfigHarness />);
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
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
  tabIndex: number;
  "aria-label": string;
};

type WidgetProps = {
  login: ZitadelLoginProps;
  logout: ZitadelLogoutProps;
  session: ZitadelSessionProps;
  myProfile: ZitadelMyProfileProps;
  myDetails: ZitadelMyDetailsProps;
  myPassword: ZitadelMyPasswordProps;
  myAccounts: ZitadelMyAccountsProps;
  myApps: ZitadelMyAppsProps;
  myPasskeys: ZitadelMyPasskeysProps;
  myDeletion: ZitadelMyDeletionProps;
  mySessions: ZitadelMySessionsProps;
};

const staleOnRemoval: readonly string[] = [];

async function mountWidget(widget: ZitadelWidgetName, attributes: Attributes) {
  const refs = {
    login: createSignal<ZitadelLoginElement | undefined>(undefined),
    logout: createSignal<ZitadelLogoutElement | undefined>(undefined),
    session: createSignal<ZitadelSessionElement | undefined>(undefined),
    myProfile: createSignal<ZitadelMyProfileElement | undefined>(undefined),
    myPassword: createSignal<ZitadelMyPasswordElement | undefined>(undefined),
    myAccounts: createSignal<ZitadelMyAccountsElement | undefined>(undefined),
    myApps: createSignal<ZitadelMyAppsElement | undefined>(undefined),
    myPasskeys: createSignal<ZitadelMyPasskeysElement | undefined>(undefined),
    myDeletion: createSignal<ZitadelMyDeletionElement | undefined>(undefined),
    myDetails: createSignal<ZitadelMyDetailsElement | undefined>(undefined),
    mySessions: createSignal<ZitadelMySessionsElement | undefined>(undefined),
  };
  const elementFor = ({ style, hidden, tabindex, ...rest }: Attributes) => {
    const given = {
      ...rest,
      ...(hidden === undefined ? {} : { hidden: hidden === "" }),
      ...(typeof tabindex === "string" ? { tabIndex: Number(tabindex) } : {}),
      ...(typeof style === "string" ? { style: cssProperties(style) } : {}),
    };
    switch (widget) {
      case "login":
        return <ZitadelLogin {...given} ref={refs.login} />;
      case "logout":
        return <ZitadelLogout {...given} ref={refs.logout} />;
      case "session":
        return <ZitadelSession {...given} ref={refs.session} />;
      case "myProfile":
        return <ZitadelMyProfile {...given} ref={refs.myProfile} />;
      case "myPassword":
        return <ZitadelMyPassword {...given} ref={refs.myPassword} />;
      case "myAccounts":
        return <ZitadelMyAccounts {...given} ref={refs.myAccounts} />;
      case "myApps":
        return <ZitadelMyApps {...given} ref={refs.myApps} />;
      case "myPasskeys":
        return <ZitadelMyPasskeys {...given} ref={refs.myPasskeys} />;
      case "myDeletion":
        return <ZitadelMyDeletion {...given} ref={refs.myDeletion} />;
      case "myDetails":
        return <ZitadelMyDetails {...given} ref={refs.myDetails} />;
      case "mySessions":
        return <ZitadelMySessions {...given} ref={refs.mySessions} />;
    }
  };
  const container = await renderWidget(elementFor(attributes));
  await macrotask();
  return {
    container,
    ref: () => refs[widget].value,
    update: async (next: Attributes) => {
      await render(container, elementFor(next));
      await macrotask();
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

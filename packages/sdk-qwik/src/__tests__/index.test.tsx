import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import manifestJson from "../../package.json";
import { $, createSignal, render, type Signal } from "@qwik.dev/core";
import { applyTerminalResume } from "@zitadel/api-mock";
import { businessLocales as componentsBusinessLocales } from "@zitadel/components";
import {
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
  type ZitadelWidgetTag,
  type ZitadelWidgetName,
  widgetTags,
} from "@zitadel/sdk-core/types";
import { afterAll, beforeAll, describe, expect, expectTypeOf, it, vi } from "vitest";

import {
  LoginConfigHarness,
  loginConfig,
  LogoutConfigHarness,
  logoutConfig,
  SessionConfigHarness,
  sessionConfig,
} from "./config-parity-harness";
import { PasswordToggleHarness, ResumeFlowIdHarness } from "./login-prop-harness";
import { closeServerMarkup, loadServerMarkup, resume } from "./resume-server-markup";
import type { ServerLoginProps } from "./server-markup";
import { UnsetPropHarness } from "./unset-prop-harness";
import { listenWithReplay, WRAPPER_MARKER } from "../early-events";
import {
  businessLocales,
  configureZitadel,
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
import type { PropsOf } from "@qwik.dev/core";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../index";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

function attributesOf(host: HTMLElement, tag: string, names: readonly string[]) {
  const el = host.querySelector(tag);
  return Object.fromEntries(names.map((name) => [name, el?.getAttribute(name) ?? null]));
}

const macrotask = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

function titleOf(host: ParentNode): string {
  return (
    host.querySelector(widgetTags.login)?.shadowRoot?.querySelector(".zl-card-title")
      ?.textContent ?? ""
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

  it("ZitadelSessionProps is accepted by ZitadelSession", () => {
    type Accepted = PropsOf<typeof ZitadelSession>;

    expectTypeOf<keyof ZitadelSessionProps>().toExtend<keyof Accepted>();
    expectTypeOf<ZitadelSessionProps>().toExtend<Accepted>();
  });
});

describe("ZitadelLogin", () => {
  it("emits its config as attributes, which survive SSR resume", async () => {
    const host = await renderWidget(
      <ZitadelLogin
        project={{ ...project, url: "http://auth.test" }}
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
      "project-id": "proj-test",
      "proxy-path": "/__nextgen",
      url: "http://auth.test",
      purpose: "register",
      "post-sign-in-url": "/profile",
      "flow-name": "signup",
      "suppress-header": "",
      "suppress-password-toggle": "",
    });
  });

  it("shows the sign-in step after mounting with a project", async () => {
    const host = await renderWidget(<ZitadelLogin project={project} purpose="login" />);

    await expect.poll(() => titleOf(host)).toContain("Sign in");
  });

  it("shows the register step on a client-only render", async () => {
    const host = await renderWidget(<ZitadelLogin project={project} purpose="register" />);

    await expect.poll(() => titleOf(host)).toContain("Create your account");
  });

  it("emits the discrete project id and proxy path as attributes", async () => {
    const host = await renderWidget(<ZitadelLogin projectId="proj-test" proxyPath="/__nextgen" />);

    expect(attributesOf(host, widgetTags.login, ["project-id", "proxy-path", "purpose"])).toEqual({
      "project-id": "proj-test",
      "proxy-path": "/__nextgen",
      purpose: "login",
    });
  });
  it("binds the project handle as a property", async () => {
    const host = await renderWidget(<ZitadelLogin project={project} purpose="login" />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const host = await renderWidget(<ZitadelLogin projectId="proj-test" proxyPath="/__nextgen" />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("binds an empty proxyPath as the origin root, matching its attribute", async () => {
    const received: Record<string, unknown>[] = [];
    const host = await renderWidget(
      <ZitadelLogin
        projectId="proj-test"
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

  it("forwards locales and lang to the widget", async () => {
    const locales = { en: { "identifier.title": "Welcome back" } };
    const host = await renderWidget(<ZitadelLogin project={project} locales={locales} lang="de" />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.locales).toEqual(locales);
    expect(el!.lang).toBe("de");
  });

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "forwards %s to its callback",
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

  it("populates a consumer ref with the underlying element", async () => {
    const consumerRef = { value: undefined } as Signal<ZitadelLoginElement | undefined>;
    const host = await renderWidget(<ZitadelLogin project={project} ref={consumerRef} />);
    await macrotask();
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(consumerRef.value).toBe(el);
    expect(consumerRef.value?.tagName.toLowerCase()).toBe(widgetTags.login);
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const completed: unknown[] = [];
    const host = await renderWidget(
      <ZitadelLogin
        project={globalProject}
        resumeFlowId="flow_123"
        onFlowComplete$={$((detail: unknown) => {
          completed.push(detail);
        })}
      />,
    );

    await expect.poll(() => completed).toHaveLength(1);
    expect(completed[0]).toBeTruthy();
    host.remove();
  });
});

describe("ZitadelLogout", () => {
  it("emits its config as attributes, which survive SSR resume", async () => {
    const host = await renderWidget(<ZitadelLogout project={project} postSignOutUrl="/login" />);

    expect(
      attributesOf(host, widgetTags.logout, ["project-id", "proxy-path", "post-sign-out-url"]),
    ).toEqual({
      "project-id": "proj-test",
      "proxy-path": "/__nextgen",
      "post-sign-out-url": "/login",
    });
  });
  it("binds the project handle as a property", async () => {
    const host = await renderWidget(<ZitadelLogout project={project} />);
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const host = await renderWidget(<ZitadelLogout projectId="proj-test" proxyPath="/__nextgen" />);
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("binds an empty proxyPath as the origin root, matching its attribute", async () => {
    const received: Record<string, unknown>[] = [];
    const host = await renderWidget(
      <ZitadelLogout
        projectId="proj-test"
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

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "forwards %s to its callback",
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

  it("passes an async callback's promise to the event's waitUntil", async () => {
    const ran: string[] = [];
    const registered: Array<Promise<unknown>> = [];
    const host = await renderWidget(
      <ZitadelLogout
        project={project}
        onSignout$={$(() => Promise.resolve().then(() => ran.push("signed out")))}
      />,
    );
    const el = widgetIn(host, widgetTags.logout);
    await vi.waitFor(() => {
      el.dispatchEvent(
        new CustomEvent("zitadel-signout", {
          detail: { waitUntil: (work: Promise<unknown>) => registered.push(work) },
        }),
      );
      expect(registered).not.toHaveLength(0);
    });
    await registered[0];
    expect(ran).toEqual(["signed out"]);
  });

  it("populates a consumer ref with the underlying element", async () => {
    const consumerRef = { value: undefined } as Signal<ZitadelLogoutElement | undefined>;
    const host = await renderWidget(<ZitadelLogout project={project} ref={consumerRef} />);
    await macrotask();
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(consumerRef.value).toBe(el);
    expect(consumerRef.value?.tagName.toLowerCase()).toBe(widgetTags.logout);
  });
});

describe("ZitadelSession", () => {
  it("emits its config as attributes, which survive SSR resume", async () => {
    const host = await renderWidget(
      <ZitadelSession project={project} postSignOutUrl="/login" heading="Hi" logoutLabel="Leave" />,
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
      "project-id": "proj-test",
      "proxy-path": "/__nextgen",
      "post-sign-out-url": "/login",
      heading: "Hi",
      "logout-label": "Leave",
    });
  });
  it("binds the project handle as a property", async () => {
    const host = await renderWidget(<ZitadelSession project={project} />);
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const host = await renderWidget(
      <ZitadelSession projectId="proj-test" proxyPath="/__nextgen" />,
    );
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("binds an empty proxyPath as the origin root, matching its attribute", async () => {
    const received: Record<string, unknown>[] = [];
    const host = await renderWidget(
      <ZitadelSession
        projectId="proj-test"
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
    "forwards %s to its callback",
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

  it("populates a consumer ref with the underlying element", async () => {
    const consumerRef = { value: undefined } as Signal<ZitadelSessionElement | undefined>;
    const host = await renderWidget(<ZitadelSession project={project} ref={consumerRef} />);
    await macrotask();
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(consumerRef.value).toBe(el);
    expect(consumerRef.value?.tagName.toLowerCase()).toBe(widgetTags.session);
  });
});

describe("businessLocales", () => {
  it("re-exports the business copy overlay from @zitadel/components", () => {
    expect(businessLocales).toBe(componentsBusinessLocales);
  });
});

describe("ZitadelLogin suppressPasswordToggle", () => {
  it("returns to the default when the prop goes from true back to unset", async () => {
    const host = await renderWidget(<PasswordToggleHarness />);
    const el = () => widgetIn(host, widgetTags.login);
    await expect.poll(() => el().suppressPasswordToggle).toBe(true);

    await expect.poll(() => window.__unsetSuppressPasswordToggle).toBeTypeOf("function");
    window.__unsetSuppressPasswordToggle!();
    await expect.poll(() => el().suppressPasswordToggle).toBe(false);
  });
});

describe("resumed server markup", () => {
  it("shows the register step for a login given attributes alone", async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML =
      '<zitadel-login project-id="proj-test" proxy-path="/__resumed" purpose="register"></zitadel-login>';

    await expect.poll(() => titleOf(host)).toContain("Create your account");
    host.remove();
  });
});

describe("resuming a server-rendered login", () => {
  let serverMarkup: (props: ServerLoginProps) => Promise<string>;

  beforeAll(async () => {
    serverMarkup = await loadServerMarkup();
  }, 60_000);

  afterAll(() => closeServerMarkup());

  it("shows the register step for the purpose the server rendered", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await serverMarkup({ project: globalProject, purpose: "register" });

    resume(host);

    await expect.poll(() => titleOf(host)).toContain("Create your account");
    host.remove();
  });

  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await serverMarkup({ project: globalProject, resumeFlowId: "flow_123" });
    const rendered = host.querySelector(widgetTags.login);
    expect(rendered?.getAttribute("resume-flow-id")).toBe("flow_123");

    resume(host);

    await expect.poll(() => titleOf(host)).toContain("Sign in");
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
    host.remove();
  });
});

describe("early event buffer", () => {
  const emit = (el: Element, name: string, detail: Record<string, unknown>): void => {
    el.dispatchEvent(
      new CustomEvent(name, {
        detail,
        bubbles: true,
        composed: true,
      }),
    );
  };
  const hostElement = (wrapper: boolean): HTMLElement => {
    const el = document.createElement("div");
    if (wrapper) {
      el.setAttribute(WRAPPER_MARKER, "");
    }
    document.body.appendChild(el);
    return el;
  };
  const replayed = (el: Element, names: readonly string[]): string[] => {
    const seen: string[] = [];
    const cleanup = listenWithReplay(
      el,
      Object.fromEntries(
        names.map((name) => [
          name,
          (e: Event) => seen.push(`${name}:${JSON.stringify((e as CustomEvent).detail)}`),
        ]),
      ),
    );
    cleanup();
    return seen;
  };
  const ALL = [
    "zitadel-flow-step",
    "zitadel-flow-input",
    "zitadel-flow-complete",
    "zitadel-flow-redirect",
    "zitadel-flow-error",
    "zitadel-signout",
  ];

  it("ignores events from a raw widget that no wrapper rendered", () => {
    const raw = hostElement(false);
    emit(raw, "zitadel-flow-complete", { handoff_token: "ht" });
    emit(raw, "zitadel-signout", {});

    expect(replayed(raw, ALL)).toEqual([]);
  });

  it("never retains flow input values, even for a wrapper host", () => {
    const el = hostElement(true);
    emit(el, "zitadel-flow-input", { name: "password", value: "hunter2" });
    emit(el, "zitadel-flow-step", { step: "password" });

    expect(replayed(el, ALL)).toEqual([]);
  });

  it("replays the terminal events of a wrapper host in order after a late attach", () => {
    const el = hostElement(true);
    emit(el, "zitadel-flow-error", { n: 1 });
    emit(el, "zitadel-flow-redirect", { n: 2 });
    emit(el, "zitadel-flow-complete", { n: 3 });
    emit(el, "zitadel-signout", { n: 4 });

    expect(replayed(el, ALL)).toEqual([
      'zitadel-flow-error:{"n":1}',
      'zitadel-flow-redirect:{"n":2}',
      'zitadel-flow-complete:{"n":3}',
      'zitadel-signout:{"n":4}',
    ]);
  });

  it("keeps only the newest events per host", () => {
    const el = hostElement(true);
    for (let n = 0; n < 20; n++) {
      emit(el, "zitadel-flow-error", { n });
    }

    const seen = replayed(el, ALL);
    expect(seen).toHaveLength(8);
    expect(seen[0]).toBe('zitadel-flow-error:{"n":12}');
    expect(seen[7]).toBe('zitadel-flow-error:{"n":19}');
  });

  it("drops the buffer once the listeners attach and stops collecting", () => {
    const el = hostElement(true);
    emit(el, "zitadel-flow-complete", { n: 1 });
    const live: string[] = [];
    const cleanup = listenWithReplay(el, {
      "zitadel-flow-complete": (e) => live.push(String((e as CustomEvent).detail.n)),
    });
    emit(el, "zitadel-flow-complete", { n: 2 });
    cleanup();

    expect(live).toEqual(["1", "2"]);
    expect(replayed(el, ALL)).toEqual([]);
  });

  it("marks the host each wrapper renders", async () => {
    const host = await renderWidget(
      <>
        <ZitadelLogin project={project} />
        <ZitadelLogout project={project} />
        <ZitadelSession project={project} />
      </>,
    );

    for (const tag of [widgetTags.login, widgetTags.logout, widgetTags.session]) {
      expect(host.querySelector(tag)?.hasAttribute(WRAPPER_MARKER)).toBe(true);
    }
  });
});

describe("unset props keep the element's defaults", () => {
  it.each([
    ["heading", "Signed in as"],
    ["logoutLabel", "Sign out"],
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
    ["heading", "Custom", "Signed in as"],
    ["logoutLabel", "Leave", "Sign out"],
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
  ] as const)("ZitadelSession restores the default %s", async (prop, given, expected) => {
    const host = await renderWidget(
      <UnsetPropHarness widget="session" prop={prop} given={given} />,
    );
    const el = () => widgetIn(host, widgetTags.session);
    await expect.poll(() => el()[prop]).toBe(given);

    await expect.poll(() => window.__unsetProp).toBeTypeOf("function");
    window.__unsetProp!();
    await expect.poll(() => el()[prop]).toBe(expected);
  });

  it.each([
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
    ["lang", "de", ""],
    ["suppressPasswordToggle", true, false],
  ] as const)("ZitadelLogin restores the default %s", async (prop, given, expected) => {
    const host = await renderWidget(<UnsetPropHarness widget="login" prop={prop} given={given} />);
    const el = () => widgetIn(host, widgetTags.login);
    await expect.poll(() => el()[prop]).toBe(given);

    await expect.poll(() => window.__unsetProp).toBeTypeOf("function");
    window.__unsetProp!();
    await expect.poll(() => el()[prop]).toBe(expected);
  });

  it("ZitadelLogout restores the default theme", async () => {
    const host = await renderWidget(
      <UnsetPropHarness widget="logout" prop="theme" given="light" />,
    );
    const el = () => widgetIn(host, widgetTags.logout);
    await expect.poll(() => el().theme).toBe("light");

    await expect.poll(() => window.__unsetProp).toBeTypeOf("function");
    window.__unsetProp!();
    await expect.poll(() => el().theme).toBe("");
  });
});

describe("package manifest", () => {
  const manifest = manifestJson as {
    main?: string;
    module?: string;
    types?: string;
    exports: unknown;
    peerDependencies: Record<string, string>;
  };
  const built = Object.keys(import.meta.glob("../../dist/**/*", { query: "?url" }));

  function targets(value: unknown): string[] {
    if (typeof value === "string") {
      return value.startsWith("./") ? [value] : [];
    }
    if (value && typeof value === "object") {
      return Object.values(value).flatMap(targets);
    }
    return [];
  }

  it("ships every exports target in dist", () => {
    const declared = targets([manifest.exports, manifest.main, manifest.module, manifest.types]);
    expect(declared.length).toBeGreaterThan(0);
    expect(
      declared.filter((file) => !built.includes(file.replace("./dist", "../../dist"))),
    ).toEqual([]);
  });

  it("declares its supported peer ranges", () => {
    expect(manifest.peerDependencies).toEqual({
      "@qwik.dev/core": "^2.0.0-beta.45",
    });
  });
});

describe("ZitadelLogin resumeFlowId", () => {
  it("drops the handle when the prop goes from a value back to unset", async () => {
    const host = await renderWidget(<ResumeFlowIdHarness />);
    const el = () => widgetIn(host, widgetTags.login);
    await expect.poll(() => el().resumeFlowId).toBe("flow_123");

    await expect.poll(() => window.__unsetResumeFlowId).toBeTypeOf("function");
    window.__unsetResumeFlowId!();
    await expect.poll(() => el().resumeFlowId).toBe("");
  });
});

const elementValues = (el: object, config: object): Record<string, unknown> =>
  Object.fromEntries(Object.keys(config).map((key) => [key, (el as Record<string, unknown>)[key]]));

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const host = await renderWidget(<LoginConfigHarness />);
    const el = host.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(elementValues(el!, loginConfig)).toEqual(loginConfig);
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", async () => {
    const host = await renderWidget(<SessionConfigHarness />);
    const el = host.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual(sessionConfig);
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", async () => {
    const host = await renderWidget(<LogoutConfigHarness />);
    const el = host.querySelector<ZitadelLogoutElement>(widgetTags.logout);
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
  const refs = {
    login: createSignal<ZitadelLoginElement | undefined>(undefined),
    logout: createSignal<ZitadelLogoutElement | undefined>(undefined),
    session: createSignal<ZitadelSessionElement | undefined>(undefined),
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
  mountWidget,
  staleOnRemoval,
  accepted: true,
  rejected: true,
});

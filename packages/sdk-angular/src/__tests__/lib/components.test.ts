import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import { Component } from "@angular/core";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { render, waitFor } from "@testing-library/angular";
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
  widgetNames,
  widgetTags,
} from "@zitadel/sdk-core/types";
import { commands } from "vitest/browser";
import { afterEach, describe, expect, it } from "vitest";

import { businessLocales } from "../../public-api";
import { ZitadelLogin } from "../../lib/zitadel-login.component";
import { ZitadelLogout } from "../../lib/zitadel-logout.component";
import { ZitadelSession } from "../../lib/zitadel-session.component";

import { describeServerRenderCases } from "@zitadel/client-sdk-contract/server-render";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../../public-api";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

describeSharedConfigHelpers(sdk);

afterEach(() => {
  document.body.innerHTML = "";
});

describe("ZitadelLogin", () => {
  it("binds the project handle as a property", async () => {
    const { container } = await render(ZitadelLogin, {
      inputs: { project },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const { container } = await render(ZitadelLogin, {
      inputs: { projectId: "proj-test", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards resumeFlowId to the widget", async () => {
    const { container } = await render(ZitadelLogin, {
      inputs: { project, resumeFlowId: "flow_123" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("flow_123");
  });

  it("reads a null resumeFlowId as no handle", async () => {
    const { container } = await render(ZitadelLogin, {
      inputs: { project, resumeFlowId: null },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.resumeFlowId).toBe("");
  });

  it("forwards locales and lang to the widget", async () => {
    const locales = { en: { "identifier.title": "Welcome back" } };
    const { container } = await render(ZitadelLogin, {
      inputs: {
        project,
        locales,
        lang: "de",
      },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.locales).toBe(locales);
    expect(el!.lang).toBe("de");
  });

  it.each(Object.entries(ZITADEL_LOGIN_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = await render(ZitadelLogin, {
        inputs: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      document.body.append(output);
      const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
      el?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
      output.remove();
    },
  );

  it("gives the ref the rendered widget element", async () => {
    const { fixture, container } = await render(ZitadelLogin, {
      inputs: { project },
    });
    fixture.detectChanges();
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    const exposed = fixture.componentInstance.element;
    expect(exposed).not.toBeNull();
    expect(exposed!.tagName.toLowerCase()).toBe(widgetTags.login);
    expect(exposed).toBe(el);
  });
});

describe("ZitadelLogout", () => {
  it("binds the project handle as a property", async () => {
    const { container } = await render(ZitadelLogout, {
      inputs: { project },
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const { container } = await render(ZitadelLogout, {
      inputs: { projectId: "proj-test", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it.each(Object.entries(ZITADEL_LOGOUT_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = await render(ZitadelLogout, {
        inputs: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      document.body.append(output);
      const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
      el?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
      output.remove();
    },
  );

  it("passes an async callback's promise to the event's waitUntil", async () => {
    const output = document.createElement("output");
    document.body.append(output);
    const { container } = await render(ZitadelLogout, {
      inputs: {
        project,
        onSignout: () =>
          Promise.resolve().then(() => {
            output.textContent = "signed out";
          }),
      },
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    await new Promise((resolve) => {
      el?.dispatchEvent(
        new CustomEvent("zitadel-signout", {
          detail: { waitUntil: resolve },
        }),
      );
    });
    expect(output.textContent).toBe("signed out");
    output.remove();
  });

  it("gives the ref the rendered widget element", async () => {
    const { fixture, container } = await render(ZitadelLogout, {
      inputs: { project },
    });
    fixture.detectChanges();
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    const exposed = fixture.componentInstance.element;
    expect(exposed).not.toBeNull();
    expect(exposed!.tagName.toLowerCase()).toBe(widgetTags.logout);
    expect(exposed).toBe(el);
  });
});

describe("ZitadelSession", () => {
  it("binds the project handle as a property", async () => {
    const { container } = await render(ZitadelSession, {
      inputs: { project },
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el).not.toBeNull();
    expect(el!.project).toBe(project);
  });

  it("binds discrete projectId/proxyPath", async () => {
    const { container } = await render(ZitadelSession, {
      inputs: { projectId: "proj-test", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
  });

  it("forwards the surface variant/theme", async () => {
    const { container } = await render(ZitadelSession, {
      inputs: {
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
    async (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = await render(ZitadelSession, {
        inputs: {
          project,
          [handlerProp]: (received: unknown) => {
            output.textContent = JSON.stringify(received);
          },
        },
      });
      document.body.append(output);
      const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
      el?.dispatchEvent(new CustomEvent(eventName, { detail }));
      expect(output.textContent).toBe(JSON.stringify(detail));
      output.remove();
    },
  );

  it("gives the ref the rendered widget element", async () => {
    const { fixture, container } = await render(ZitadelSession, {
      inputs: { project },
    });
    fixture.detectChanges();
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    const exposed = fixture.componentInstance.element;
    expect(exposed).not.toBeNull();
    expect(exposed!.tagName.toLowerCase()).toBe(widgetTags.session);
    expect(exposed).toBe(el);
  });
});

function titleOf(el: Element | null): string {
  return el?.shadowRoot?.querySelector(".zl-card-title")?.textContent?.trim() ?? "";
}

/** The attributes of the first `<tag>` in server-rendered HTML. */
function attributesOf(html: string, tag: string): Record<string, string> {
  const open = new RegExp(`<${tag}(\\s[^>]*)?>`).exec(html);
  expect(open, `<${tag}> missing from server HTML`).not.toBeNull();
  return Object.fromEntries(
    [...(open?.[1] ?? "").matchAll(/([a-z][\w-]*)(?:="([^"]*)")?/g)].map((m) => [m[1], m[2] ?? ""]),
  );
}

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
  };
  const selectors = {
    login: "zitadel-auth-login",
    logout: "zitadel-auth-logout",
    session: "zitadel-auth-session",
  };

  it.each(widgetNames)(
    "writes no property and no callback of the %s widget as an attribute",
    async (widget) => {
      const callbacks = Object.values(handlers[widget]);
      const properties = ["project", ...(widget === "login" ? ["locales"] : [])];
      const bound = [...properties, ...callbacks];
      const html = await commands.renderServer(
        `<${selectors[widget]} ${bound.map((name) => `[${name}]="${name}"`).join(" ")} />`,
        {
          project: { projectId: "p1", proxyPath: "/px" },
          locales: { en: {} },
          ...Object.fromEntries(callbacks.map((name) => [name, () => undefined])),
        },
      );
      const attributes = attributesOf(html, widgetTags[widget]);

      for (const name of bound) {
        expect(attributes).not.toHaveProperty(name.toLowerCase());
      }
      expect(Object.values(attributes).join(" ")).not.toContain("object Object");
      expect(Object.values(attributes).join(" ")).not.toContain("function");
    },
  );
});

describe("server-rendered widget config", () => {
  it("puts the login flow config into the server markup", async () => {
    const html = await commands.renderServer(
      `<zitadel-auth-login purpose="register" flowName="signup" resumeFlowId="flow_123" postSignInUrl="/home" />`,
    );
    expect(attributesOf(html, widgetTags.login)).toMatchObject({
      purpose: "register",
      "flow-name": "signup",
      "resume-flow-id": "flow_123",
      "post-sign-in-url": "/home",
    });
  });

  it("writes the login language into the server markup only when one is set", async () => {
    const unset = await commands.renderServer(`<zitadel-auth-login />`);
    expect(attributesOf(unset, widgetTags.login)).not.toHaveProperty("lang");
    const set = await commands.renderServer(`<zitadel-auth-login lang="de" />`);
    expect(attributesOf(set, widgetTags.login)).toMatchObject({ lang: "de" });
  });

  it("leaves the properties and the callbacks out of the server markup", async () => {
    const html = await commands.renderServer(
      `<zitadel-auth-login [project]="{ projectId: 'p1', proxyPath: '/px' }" [locales]="{ en: {} }" />`,
    );
    expect(attributesOf(html, widgetTags.login)).not.toHaveProperty("locales");
    expect(html).not.toMatch(/locales|flowStep|object Object/i);
  });

  it("puts the session config into the server markup", async () => {
    const html = await commands.renderServer(
      `<zitadel-auth-session postSignOutUrl="/bye" heading="Hi" />`,
    );
    expect(attributesOf(html, widgetTags.session)).toMatchObject({
      "post-sign-out-url": "/bye",
      heading: "Hi",
    });
  });
});

describe("hydrating a server-rendered login", () => {
  afterEach(() => {
    _resetConfigForTesting();
  });

  it("shows the step the server serves for a resumed flow id", async () => {
    configureZitadel({
      projectId: "proj-global",
      proxyPath: "/__nextgen",
    });
    const template = `<zitadel-auth-login resumeFlowId="flow_123" />`;
    const html = await commands.renderServer(template);
    const host = document.body;
    host.innerHTML = html
      .slice(html.indexOf("<body"), html.indexOf("</body>"))
      .replace(/^<body[^>]*>/, "");
    const rendered = host.querySelector(widgetTags.login);
    expect(rendered?.getAttribute("resume-flow-id")).toBe("flow_123");

    @Component({
      selector: "app-root",
      standalone: true,
      imports: [ZitadelLogin],
      template,
    })
    class Root {}
    await bootstrapApplication(Root, { providers: [provideClientHydration()] });

    await waitFor(() => expect(titleOf(host.querySelector(widgetTags.login))).toBe("Sign in"));
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
  });

  it("shows the register step once hydrated", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "/__nextgen",
    });
    const template = `<zitadel-auth-login purpose="register" />`;
    const html = await commands.renderServer(template);
    document.body.innerHTML = html
      .slice(html.indexOf("<body"), html.indexOf("</body>"))
      .replace(/^<body[^>]*>/, "");

    @Component({
      selector: "app-root",
      standalone: true,
      imports: [ZitadelLogin],
      template,
    })
    class Root {}
    await bootstrapApplication(Root, { providers: [provideClientHydration()] });

    await waitFor(() =>
      expect(titleOf(document.querySelector(widgetTags.login))).toBe("Create your account"),
    );
    expect(globalProject.projectId).toBe("proj-global");
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    configureZitadel({
      projectId: "proj-global",
      proxyPath: "/__nextgen",
    });
    const completed: unknown[] = [];
    const template = `<zitadel-auth-login resumeFlowId="flow_123" [onFlowComplete]="record" />`;
    const html = await commands.renderServer(template);
    const host = document.body;
    host.innerHTML = html
      .slice(html.indexOf("<body"), html.indexOf("</body>"))
      .replace(/^<body[^>]*>/, "");

    @Component({
      selector: "app-root",
      standalone: true,
      imports: [ZitadelLogin],
      template,
    })
    class Root {
      readonly record = (detail: unknown): void => {
        completed.push(detail);
      };
    }
    await bootstrapApplication(Root, { providers: [provideClientHydration()] });

    await waitFor(() => expect(completed).toHaveLength(1));
    expect(completed[0]).toBeTruthy();
  });

  it("shows the register step on a client-only render", async () => {
    configureZitadel({
      projectId: "proj-global",
      proxyPath: "/__nextgen",
    });
    const { container } = await render(ZitadelLogin, {
      inputs: { purpose: "register" },
    });

    await waitFor(() =>
      expect(titleOf(container.querySelector(widgetTags.login))).toBe("Create your account"),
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
    const { container } = await render(ZitadelLogin, { inputs: { project: keyedProject } });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);

    expect(el!.project).toBe(keyedProject);
    await waitFor(() => expect(titleOf(el)).toContain("Sign in"));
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
  ] as const)("ZitadelSession keeps the default %s", async (prop, expected) => {
    const { container } = await render(ZitadelSession, { inputs: { project } });

    expect(container.querySelector<ZitadelSessionElement>(widgetTags.session)![prop]).toBe(
      expected,
    );
  });

  it.each([
    ["variant", "widget"],
    ["theme", ""],
    ["suppressHeader", false],
    ["lang", ""],
    ["suppressPasswordToggle", false],
  ] as const)("ZitadelLogin keeps the default %s", async (prop, expected) => {
    const { container } = await render(ZitadelLogin, { inputs: { project } });

    expect(container.querySelector<ZitadelLoginElement>(widgetTags.login)![prop]).toBe(expected);
  });

  it("ZitadelLogout keeps the default theme", async () => {
    const { container } = await render(ZitadelLogout, { inputs: { project } });

    expect(container.querySelector<ZitadelLogoutElement>(widgetTags.logout)!.theme).toBe("");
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
    const { container, rerender } = await render(ZitadelSession, {
      inputs: { project, [prop]: given },
    });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session)!;
    expect(el[prop]).toBe(given);

    await rerender({ inputs: { [prop]: undefined }, partialUpdate: true });

    expect(el[prop]).toBe(expected);
  });

  it.each([
    ["variant", "page", "widget"],
    ["theme", "light", ""],
    ["suppressHeader", true, false],
    ["lang", "de", ""],
    ["suppressPasswordToggle", true, false],
  ] as const)("ZitadelLogin restores the default %s", async (prop, given, expected) => {
    const { container, rerender } = await render(ZitadelLogin, {
      inputs: { project, [prop]: given },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login)!;
    expect(el[prop]).toBe(given);

    await rerender({ inputs: { [prop]: undefined }, partialUpdate: true });

    expect(el[prop]).toBe(expected);
  });

  it("ZitadelLogout restores the default theme", async () => {
    const { container, rerender } = await render(ZitadelLogout, {
      inputs: { project, theme: "light" },
    });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout)!;
    expect(el.theme).toBe("light");

    await rerender({ inputs: { theme: undefined }, partialUpdate: true });

    expect(el.theme).toBe("");
  });
});

const loginConfig: Required<ZitadelLoginConfig> = {
  project,
  projectId: project.projectId,
  proxyPath: project.proxyPath,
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
  projectId: project.projectId,
  proxyPath: project.proxyPath,
  postSignOutUrl: "/parity-after-sign-out",
  heading: "Parity heading",
  logoutLabel: "Parity sign out",
  variant: "page",
  theme: "dark",
  suppressHeader: true,
};

const logoutConfig: Required<ZitadelLogoutConfig> = {
  project,
  projectId: project.projectId,
  proxyPath: project.proxyPath,
  postSignOutUrl: "/parity-after-sign-out",
  theme: "dark",
};

const elementValues = (el: object, config: object): Record<string, unknown> =>
  Object.fromEntries(Object.keys(config).map((key) => [key, (el as Record<string, unknown>)[key]]));

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const { container } = await render(ZitadelLogin, { inputs: { ...loginConfig } });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(elementValues(el!, loginConfig)).toEqual(loginConfig);
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", async () => {
    const { container } = await render(ZitadelSession, { inputs: { ...sessionConfig } });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual(sessionConfig);
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", async () => {
    const { container } = await render(ZitadelLogout, { inputs: { ...logoutConfig } });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual(logoutConfig);
  });
});

const SDK = "angular";

/** The attributes on the widget's element once the component has rendered. */
async function renderAttributes(
  widget: "login" | "session" | "logout",
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  const component = {
    login: ZitadelLogin,
    session: ZitadelSession,
    logout: ZitadelLogout,
  }[widget] as typeof ZitadelLogin;
  const { container } = await render(component, { inputs: { ...props } });
  const el = container.querySelector(`zitadel-${widget}`);
  expect(el, `<zitadel-${widget}> missing from the markup`).not.toBeNull();
  return Object.fromEntries(el!.getAttributeNames().map((n) => [n, el!.getAttribute(n) ?? ""]));
}

describeServerRenderCases(SDK, renderAttributes);

import { createApplication } from "@angular/platform-browser";
import { TestBed } from "@angular/core/testing";
import {
  NESTED_CONTENT,
  describeSessionComponents,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { sessionStore } from "@zitadel/sdk-core/session";
import { applySession } from "@zitadel/api-mock";
import {
  describeSessionComponentsServerRender,
  RENDERED_CONTENT,
} from "@zitadel/client-sdk-contract/session-components-server-render";
import { ZitadelSignedIn, ZitadelSignedOut } from "../../public-api";
import { it } from "@zitadel/api-mock/vitest-browser";
import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

import { Input, ChangeDetectionStrategy, Component, createComponent } from "@angular/core";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { render, waitFor } from "@testing-library/angular";
import { applyTerminalResume } from "@zitadel/api-mock";
import { businessLocales as componentsBusinessLocales } from "@zitadel/components";
import {
  ZITADEL_MY_EVENT_HANDLERS,
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENT_HANDLERS,
  widgetNames,
  type ZitadelWidgetName,
  widgetTags,
} from "@zitadel/sdk-core/types";
import { commands } from "vitest/browser";
import { afterEach, describe, expect, onTestFinished, vi } from "vitest";

import { businessLocales, configureZitadel } from "../../public-api";
import { ZitadelLogin } from "../../lib/zitadel-login.component";
import { ZitadelLogout } from "../../lib/zitadel-logout.component";
import { ZitadelSession } from "../../lib/zitadel-session.component";
import { ZitadelMyProfile } from "../../lib/zitadel-my-profile.component";
import { ZitadelMyDetails } from "../../lib/zitadel-my-details.component";
import { ZitadelMySessions } from "../../lib/zitadel-my-sessions.component";
import { ZitadelMyPassword } from "../../lib/zitadel-my-password.component";
import { ZitadelMyAccounts } from "../../lib/zitadel-my-accounts.component";
import { ZitadelMyApps } from "../../lib/zitadel-my-apps.component";
import { ZitadelMyPasskeys } from "../../lib/zitadel-my-passkeys.component";
import { ZitadelMyDeletion } from "../../lib/zitadel-my-deletion.component";

import { describeServerRenderCases } from "@zitadel/client-sdk-contract/server-render";
import { describeSharedConfigHelpers } from "@zitadel/client-sdk-contract/config-helpers";
import * as sdk from "../../public-api";

import {
  elementValues,
  firstStepShown,
  handleWins,
  loginConfig,
  logoutConfig,
  sessionConfig,
} from "../config-parity";

const project = { projectId: "proj-test", proxyPath: "/__nextgen" };

/**
 * A component of the app's own, for inside the session directives.
 */
@Component({
  selector: "test-session-text",
  template: `{{ text }}`,
})
class SessionText {
  @Input() text = "";
}

/**
 * Both session directives side by side, each around the content the shared cases look for.
 */
@Component({
  selector: "test-session-components",
  imports: [SessionText, ZitadelSignedIn, ZitadelSignedOut],
  template: `<table><tbody><tr *zitadelSignedIn><td><test-session-text [text]="signedIn" /><span *zitadelSignedOut>{{ nested }}</span></td></tr><tr *zitadelSignedOut><td><test-session-text [text]="signedOut" /><span *zitadelSignedIn>{{ nested }}</span></td></tr></tbody></table>`,
})
class SessionComponents {
  protected readonly signedIn = SIGNED_IN_CONTENT;
  protected readonly signedOut = SIGNED_OUT_CONTENT;
  protected readonly nested = NESTED_CONTENT;
}

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const app = await createApplication();
    const host = document.createElement("div");
    document.body.appendChild(host);
    const component = createComponent(SessionComponents, {
      environmentInjector: app.injector,
      hostElement: host,
    });
    app.attachView(component.hostView);
    app.tick();
    return {
      root: host,
      text: () => {
        app.tick();
        return host.textContent ?? "";
      },
      unmount: () => {
        app.destroy();
        host.remove();
      },
    };
  },
  mountReading: async (read) => {
    configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
    const app = await createApplication();
    const host = document.createElement("div");
    document.body.appendChild(host);
    const component = createComponent(ReadingSessionComponents, {
      environmentInjector: app.injector,
      hostElement: host,
    });
    component.instance.read = read;
    app.attachView(component.hostView);
    app.tick();
    return {
      root: host,
      text: () => {
        app.tick();
        return host.textContent ?? "";
      },
      unmount: () => {
        app.destroy();
        host.remove();
      },
    };
  },
});

@Component({
  selector: "test-session-components-reading",
  imports: [ZitadelSignedIn, ZitadelSignedOut],
  template: `<span *zitadelSignedIn>{{ read(signedIn) }}</span
    ><span *zitadelSignedOut>{{ read(signedOut) }}</span>`,
})
class ReadingSessionComponents {
  read = (content: string): string => {
    return content;
  };
  protected readonly signedIn = SIGNED_IN_CONTENT;
  protected readonly signedOut = SIGNED_OUT_CONTENT;
}

/**
 * A host that change detection skips unless something marks it, around content with a binding.
 */
@Component({
  selector: "test-session-components-on-push",
  imports: [ZitadelSignedIn],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<span *zitadelSignedIn>{{ signedIn }}</span>`,
})
class OnPushSessionComponents {
  protected readonly signedIn = SIGNED_IN_CONTENT;
}

it("fills the bindings of its content in an OnPush host", async () => {
  applySession(null);
  configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });
  await sessionStore().refresh();
  const { fixture } = await render(OnPushSessionComponents);
  onTestFinished(() => {
    fixture.destroy();
    TestBed.resetTestingModule();
  });
  await fixture.whenStable();

  applySession({ project_id: "session-components", user_id: "user-1" });
  await sessionStore().refresh();

  await vi.waitFor(() => {
    expect(fixture.nativeElement.textContent).toBe(SIGNED_IN_CONTENT);
  });
});

describeSessionComponentsServerRender(async () => {
  return commands.renderServer(
    `${RENDERED_CONTENT}<span *zitadelSignedIn>${SIGNED_IN_CONTENT}<span *zitadelSignedOut>${NESTED_CONTENT}</span></span><span *zitadelSignedOut>${SIGNED_OUT_CONTENT}<span *zitadelSignedIn>${NESTED_CONTENT}</span></span>`,
  );
});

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

  it("shows the sign-in step after mounting with a project", async () => {
    const globalProject = configureZitadel(project);
    const { container } = await render(ZitadelLogin, {
      inputs: { project: globalProject, purpose: "login" },
    });

    await waitFor(() => {
      expect(titleOf(container)).toBe("Sign in");
    });
  });

  it("binds discrete projectId/proxyPath", async () => {
    const { container } = await render(ZitadelLogin, {
      inputs: { projectId: "proj-test", proxyPath: "/__nextgen" },
    });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    expect(el!.projectId).toBe("proj-test");
    expect(el!.proxyPath).toBe("/__nextgen");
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
  it("passes its children to the slots of the element", async () => {
    const { container } = await render(
      `<zitadel-auth-logout [project]="project"><a slot="actions" href="/help">Help</a></zitadel-auth-logout>`,
      {
        imports: [ZitadelLogout],
        componentProperties: { project },
      },
    );

    expect(container.querySelector(`${widgetTags.logout} > [slot="actions"]`)).not.toBeNull();
  });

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

describe.each([
  ["zitadel-auth-my-profile", ZitadelMyProfile, widgetTags.myProfile],
  ["zitadel-auth-my-details", ZitadelMyDetails, widgetTags.myDetails],
  ["zitadel-auth-my-sessions", ZitadelMySessions, widgetTags.mySessions],
  ["zitadel-auth-my-password", ZitadelMyPassword, widgetTags.myPassword],
  ["zitadel-auth-my-accounts", ZitadelMyAccounts, widgetTags.myAccounts],
  ["zitadel-auth-my-apps", ZitadelMyApps, widgetTags.myApps],
  ["zitadel-auth-my-passkeys", ZitadelMyPasskeys, widgetTags.myPasskeys],
  ["zitadel-auth-my-deletion", ZitadelMyDeletion, widgetTags.myDeletion],
] as const)("%s", (selector, Widget, tag) => {
  it("passes its children to the slots of the element", async () => {
    const { container } = await render(
      `<${selector} [project]="project"><a slot="actions" href="/help">Help</a></${selector}>`,
      {
        imports: [Widget],
        componentProperties: { project },
      },
    );

    expect(container.querySelector(`${tag} > [slot="actions"]`)).not.toBeNull();
  });

  it.each(Object.entries(ZITADEL_MY_EVENT_HANDLERS))(
    "runs its callback when %s fires",
    async (eventName, handlerProp) => {
      const output = document.createElement("output");
      const detail = { probe: eventName };
      const { container } = await render(Widget as typeof ZitadelMyProfile, {
        inputs: {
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

describe("ZitadelMyProfile nesting", () => {
  it("takes a section nested inside the Angular host as its tab", async () => {
    const { container } = await render(
      `<zitadel-auth-my-profile [project]="project"><zitadel-auth-my-details></zitadel-auth-my-details></zitadel-auth-my-profile>`,
      {
        imports: [ZitadelMyProfile, ZitadelMyDetails],
        componentProperties: { project },
      },
    );

    await waitFor(() => {
      expect(container.querySelector('zitadel-my-profile > [slot="details"]')).not.toBeNull();
    });
  });
});

describe("ZitadelSession", () => {
  it("passes its children to the slots of the element", async () => {
    const { container } = await render(
      `<zitadel-auth-session [project]="project"><a slot="actions" href="/help">Help</a></zitadel-auth-session>`,
      {
        imports: [ZitadelSession],
        componentProperties: { project },
      },
    );

    expect(container.querySelector(`${widgetTags.session} > [slot="actions"]`)).not.toBeNull();
  });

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

describe("hydrating a server-rendered login", () => {
  it("shows the step the server serves for a resumed flow id", async () => {
    const template = `<zitadel-auth-login resumeFlowId="flow_123" [projectId]="'hyd-1'" [proxyPath]="'/__nextgen'" />`;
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

    await waitFor(() => expect(titleOf(host)).toBe("Sign in"));
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const completed: unknown[] = [];
    const template = `<zitadel-auth-login resumeFlowId="flow_123" [onFlowComplete]="record" [projectId]="'hyd-3'" [proxyPath]="'/__nextgen'" />`;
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

  it("shows the register step once hydrated", async () => {
    const template = `<zitadel-auth-login purpose="register" [projectId]="'hyd-2'" [proxyPath]="'/__nextgen'" />`;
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

    await waitFor(() => expect(titleOf(document)).toBe("Create your account"));
  });

  it("shows the register step on a client-only render", async () => {
    const { container } = await render(ZitadelLogin, {
      inputs: {
        project: { projectId: "hyd-4", proxyPath: "https://flow.test.invalid" },
        purpose: "register",
      },
    });

    await waitFor(() => expect(titleOf(container)).toBe("Create your account"));
  });
});

describe("a login with a keyed project handle", () => {
  it("shows the sign-in step for a project that carries a publishable key", async () => {
    const keyedProject = {
      projectId: "proj-keyed",
      proxyPath: "https://flow.test.invalid",
      publishableKey: "pk_test_123",
    };
    const { container } = await render(ZitadelLogin, { inputs: { project: keyedProject } });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);

    expect(el!.project).toBe(keyedProject);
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
    ["heading", "Custom", ""],
    ["logoutLabel", "Leave", ""],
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

describe("wrapper config parity", () => {
  it("forwards every ZitadelLoginConfig key to <zitadel-login>", async () => {
    const { container } = await render(ZitadelLogin, { inputs: { ...loginConfig } });
    const el = container.querySelector<ZitadelLoginElement>(widgetTags.login);
    await firstStepShown(el!);
    expect(elementValues(el!, loginConfig)).toEqual({ ...loginConfig, ...handleWins });
  });

  it("forwards every ZitadelSessionConfig key to <zitadel-session>", async () => {
    const { container } = await render(ZitadelSession, { inputs: { ...sessionConfig } });
    const el = container.querySelector<ZitadelSessionElement>(widgetTags.session);
    expect(elementValues(el!, sessionConfig)).toEqual({ ...sessionConfig, ...handleWins });
  });

  it("forwards every ZitadelLogoutConfig key to <zitadel-logout>", async () => {
    const { container } = await render(ZitadelLogout, { inputs: { ...logoutConfig } });
    const el = container.querySelector<ZitadelLogoutElement>(widgetTags.logout);
    expect(elementValues(el!, logoutConfig)).toEqual({ ...logoutConfig, ...handleWins });
  });
});

/**
 * Reads the attributes of the first `<tag>` in server-rendered HTML.
 *
 * @param html - The document the server renderer returned.
 * @param tag - The element name whose opening tag is read.
 * @returns The element's attributes by lower-cased name, an empty string for a bare attribute.
 */
function attributesOf(html: string, tag: string): Record<string, string> {
  const open = new RegExp(`<${tag}(\\s[^>]*)?>`).exec(html);
  expect(open, `<${tag}> missing from server HTML`).not.toBeNull();
  return Object.fromEntries(
    [...(open?.[1] ?? "").matchAll(/([a-z][\w-]*)(?:="([^"]*)")?/gi)].map((m) => [
      m[1]?.toLowerCase(),
      m[2] ?? "",
    ]),
  );
}

/**
 * The attributes the Angular server renderer writes onto the widget's element.
 *
 * The shared cases describe server markup, so they go through the same Node-side renderer the
 * hydration specs use rather than a TestBed render in the browser. Every prop is bound by name,
 * because a property or a callback has no attribute form to write into the template.
 *
 * @param widget - The widget whose `zitadel-auth-*` component is rendered.
 * @param props - The inputs bound by name onto the component.
 * @returns The attributes of the widget's element in the server markup.
 */
async function renderAttributes(
  widget: ZitadelWidgetName,
  props: Readonly<Record<string, unknown>>,
): Promise<Record<string, string>> {
  const bound = Object.keys(props)
    .map((name) => `[${name}]="${name}"`)
    .join(" ");
  const html = await commands.renderServer(
    `<${widgetTags[widget].replace("zitadel-", "zitadel-auth-")} ${bound} />`,
    props,
  );
  return attributesOf(html, widgetTags[widget]);
}

const SDK = "angular";

describeServerRenderCases(SDK, renderAttributes);

describe("properties and callbacks stay out of the server markup", () => {
  const handlers = {
    login: ZITADEL_LOGIN_EVENT_HANDLERS,
    logout: ZITADEL_LOGOUT_EVENT_HANDLERS,
    session: ZITADEL_SESSION_EVENT_HANDLERS,
    myProfile: ZITADEL_MY_EVENT_HANDLERS,
    myDetails: ZITADEL_MY_EVENT_HANDLERS,
    myPassword: ZITADEL_MY_EVENT_HANDLERS,
    myAccounts: ZITADEL_MY_EVENT_HANDLERS,
    myApps: ZITADEL_MY_EVENT_HANDLERS,
    myPasskeys: ZITADEL_MY_EVENT_HANDLERS,
    myDeletion: ZITADEL_MY_EVENT_HANDLERS,
    mySessions: ZITADEL_MY_EVENT_HANDLERS,
  };
  const selectors = {
    login: "zitadel-auth-login",
    logout: "zitadel-auth-logout",
    session: "zitadel-auth-session",
    myProfile: "zitadel-auth-my-profile",
    myPassword: "zitadel-auth-my-password",
    myAccounts: "zitadel-auth-my-accounts",
    myApps: "zitadel-auth-my-apps",
    myPasskeys: "zitadel-auth-my-passkeys",
    myDeletion: "zitadel-auth-my-deletion",
    myDetails: "zitadel-auth-my-details",
    mySessions: "zitadel-auth-my-sessions",
  };

  it.each(widgetNames)(
    "writes no property and no callback of the %s widget as an attribute",
    async (widget) => {
      const callbacks = Object.values(handlers[widget]);
      const properties = [
        "project",
        ...(widget === "login" || widget === "myPassword" ? ["locales"] : []),
        ...(widget === "login" || widget === "myAccounts" ? ["locales"] : []),
        ...(widget === "login" || widget === "myApps" ? ["locales"] : []),
        ...(widget === "login" || widget === "myPasskeys" ? ["locales"] : []),
        ...(widget === "login" || widget === "myDeletion" ? ["locales"] : []),
        ...(widget === "login" || widget === "myProfile" ? ["locales"] : []),
        ...(widget === "login" || widget === "myDetails" ? ["locales"] : []),
        ...(widget === "login" || widget === "mySessions" ? ["locales"] : []),
      ];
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

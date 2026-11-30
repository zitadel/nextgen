import { render, waitFor } from "@solidjs/testing-library";
import { applyTerminalResume } from "@zitadel/api-mock";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { hydrate } from "solid-js/web";
import { commands } from "vitest/browser";
import { afterEach, beforeAll, describe, expect, it } from "vitest";

import { ZitadelLogin } from "../index";
import { widgetTags } from "@zitadel/sdk-core/types";

function stepTitle(login: Element | null): string | undefined {
  return login?.shadowRoot?.querySelector(".zl-card-title")?.textContent ?? undefined;
}

beforeAll(() => commands.loadServerLogin(), 60_000);

describe("hydrating a server-rendered login", () => {
  afterEach(() => {
    _resetConfigForTesting();
  });

  it("shows the step the server serves for a resumed flow id", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      resumeFlowId: "flow_123",
    });
    const rendered = host.querySelector(widgetTags.login);
    expect(rendered?.getAttribute("resume-flow-id")).toBe("flow_123");

    Object.assign(window, {
      _$HY: {
        events: [],
        completed: new WeakSet(),
        r: {},
      },
    });
    const dispose = hydrate(
      () => <ZitadelLogin project={globalProject} resumeFlowId="flow_123" />,
      host,
    );

    await waitFor(() => expect(stepTitle(rendered)).toBe("Sign in"));
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
    dispose();
    host.remove();
  });

  it("shows the register step once hydrated", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      purpose: "register",
    });
    const rendered = host.querySelector(widgetTags.login);

    Object.assign(window, {
      _$HY: {
        events: [],
        completed: new WeakSet(),
        r: {},
      },
    });
    const dispose = hydrate(
      () => <ZitadelLogin project={globalProject} purpose="register" />,
      host,
    );

    await waitFor(() => expect(stepTitle(rendered)).toBe("Create your account"));
    dispose();
    host.remove();
  });

  it("runs onFlowComplete for a flow that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const completed: unknown[] = [];
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      resumeFlowId: "flow_123",
    });

    Object.assign(window, {
      _$HY: {
        events: [],
        completed: new WeakSet(),
        r: {},
      },
    });
    const dispose = hydrate(
      () => (
        <ZitadelLogin
          project={globalProject}
          resumeFlowId="flow_123"
          onFlowComplete={(detail) => {
            completed.push(detail);
          }}
        />
      ),
      host,
    );

    await waitFor(() => expect(completed).toHaveLength(1));
    expect(completed[0]).toBeTruthy();
    dispose();
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const globalProject = configureZitadel({
      projectId: "proj-global",
      proxyPath: "https://flow.test.invalid",
    });
    const { container, unmount } = render(() => (
      <ZitadelLogin project={globalProject} purpose="register" />
    ));

    await waitFor(() =>
      expect(stepTitle(container.querySelector(widgetTags.login))).toBe("Create your account"),
    );
    unmount();
  });
});

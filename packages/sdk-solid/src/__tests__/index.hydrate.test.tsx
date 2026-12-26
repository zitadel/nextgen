import { it } from "@zitadel/api-mock/vitest-browser";
import { render, waitFor } from "@solidjs/testing-library";
import { applyTerminalResume } from "@zitadel/api-mock";
import { hydrate } from "solid-js/web";
import { commands } from "vitest/browser";
import { describe, expect } from "vitest";

import { ZitadelLogin } from "../index";
import { widgetTags } from "@zitadel/sdk-core/types";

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
  it("shows the step the server serves for a sign-in it resumes", async () => {
    const globalProject = { projectId: "t0-0", proxyPath: "https://auth.test.invalid" };
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      resumeAttemptId: "att_123",
    });
    const rendered = host.querySelector(widgetTags.login);
    expect(rendered?.getAttribute("resume-attempt-id")).toBe("att_123");

    Object.assign(window, {
      _$HY: {
        events: [],
        completed: new WeakSet(),
        r: {},
      },
    });
    const dispose = hydrate(
      () => <ZitadelLogin project={globalProject} resumeAttemptId="att_123" />,
      host,
    );

    await waitFor(() => expect(titleOf(host)).toBe("Sign in"));
    expect(host.querySelector(widgetTags.login)).toBe(rendered);
    dispose();
    host.remove();
  });

  it("runs onLoginComplete for a login that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const globalProject = { projectId: "t2-0", proxyPath: "https://auth.test.invalid" };
    const completed: unknown[] = [];
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      resumeAttemptId: "att_123",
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
          resumeAttemptId="att_123"
          onLoginComplete={(detail) => {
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

  it("shows the register step once hydrated", async () => {
    const globalProject = { projectId: "t1-0", proxyPath: "https://auth.test.invalid" };
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderServerLogin({
      project: globalProject,
      purpose: "register",
    });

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

    await waitFor(() => expect(titleOf(host)).toBe("Create your account"));
    dispose();
    host.remove();
  });

  it("shows the register step on a client-only render", async () => {
    const globalProject = { projectId: "t3-0", proxyPath: "https://auth.test.invalid" };
    const { container, unmount } = render(() => (
      <ZitadelLogin project={globalProject} purpose="register" />
    ));

    await waitFor(() => expect(titleOf(container)).toBe("Create your account"));
    unmount();
  });
});

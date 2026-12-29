/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import { applyTerminalResume } from "@zitadel/api-mock";
import { run } from "remix/component";
import { render } from "remix/component/test";
import { commands } from "vitest/browser";
import { describe, expect, vi } from "vitest";

import { ZitadelLogin } from "../components";
import { completed, LoginEntry, type LoginEntryProps } from "./login-entry";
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

/** Puts the server markup on the page and hydrates its client entry. */
async function hydrated(props: LoginEntryProps) {
  const host = document.createElement("div");
  document.body.appendChild(host);
  host.innerHTML = await commands.renderServerLogin(props);
  const rendered = host.querySelector(widgetTags.login);
  const app = run({ loadModule: async () => LoginEntry });
  await app.ready();
  const dispose = () => {
    app.dispose();
    host.remove();
  };
  return { host, rendered, dispose };
}

describe("hydrating a server-rendered login", () => {
  it("shows the step the server serves for a sign-in it resumes", async () => {
    const project = { projectId: "t0-0", proxyPath: "https://auth.test.invalid" };
    const page = await hydrated({ project, resumeAttemptId: "att_123" });

    await vi.waitFor(() => expect(titleOf(page.host)).toBe("Sign in"), { timeout: 30_000 });
    expect(page.rendered?.getAttribute("resume-attempt-id")).toBe("att_123");
    expect(page.host.querySelector(widgetTags.login)).toBe(page.rendered);
    page.dispose();
  });

  it("runs onLoginComplete for a login that finished before the callbacks attached", async () => {
    applyTerminalResume();
    const project = { projectId: "t2-0", proxyPath: "https://auth.test.invalid" };
    completed.length = 0;
    const page = await hydrated({ project, resumeAttemptId: "att_123" });

    await vi.waitFor(() => expect(completed).toHaveLength(1));
    expect(completed[0]).toBeTruthy();
    page.dispose();
  });

  it("shows the register step once hydrated", async () => {
    const project = { projectId: "t1-0", proxyPath: "https://auth.test.invalid" };
    const page = await hydrated({ project, purpose: "register" });

    await vi.waitFor(() => expect(titleOf(page.host)).toBe("Create your account"), {
      timeout: 30_000,
    });
    page.dispose();
  });

  it("shows the register step on a client-only render", async () => {
    const project = { projectId: "t3-0", proxyPath: "https://auth.test.invalid" };
    const { container, cleanup } = render(<ZitadelLogin project={project} purpose="register" />);

    await vi.waitFor(() => expect(titleOf(container)).toBe("Create your account"), {
      timeout: 30_000,
    });
    cleanup();
  });
});

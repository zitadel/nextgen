/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { type Handle, run } from "remix/component";
import { render } from "remix/component/test";
import { commands } from "vitest/browser";
import { describe, expect } from "vitest";

import { bindResource } from "../../hooks/bind-resource";
import { BindHarness } from "./bind-harness";

const PROJECT_ID = "remix-bind-hydrate";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

/**
 * A component that binds the session store, renders its status, and reports every status it renders.
 *
 * @param handle - The component's handle, with the callback that receives each rendered status.
 * @returns The render function.
 */
function Warm(handle: Handle<{ onRender: (status: string) => void }>) {
  const bound = bindResource(handle, "useThing", "session");
  return () => {
    handle.props.onRender(bound.status);
    return <span>{bound.status}</span>;
  };
}

describe("bindResource()", () => {
  it("server markup resumes, subscribes, and a refresh after resumption updates the view", async () => {
    applySession(null);
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderBindHarness();
    expect(host.querySelector("span")?.textContent).toBe("loading");
    const rendered = host.querySelector("span");

    applySession(SIGNED_IN);
    const app = run({ loadModule: async () => BindHarness });
    await app.ready();

    await expect.poll(() => host.querySelector("span")?.textContent).toBe("authenticated");
    expect(host.querySelector("span")).toBe(rendered);
    applySession(null);
    await sessionStore().refresh();

    await expect.poll(() => host.querySelector("span")?.textContent).toBe("unauthenticated");
    app.dispose();
    host.remove();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
    const rendered: string[] = [];
    const { $, cleanup } = render(<Warm onRender={(status) => rendered.push(status)} />);

    expect(rendered[0]).toBe("loading");
    await expect.poll(() => $("span")?.textContent).toBe("authenticated");
    cleanup();
    unwarm();
  });
});

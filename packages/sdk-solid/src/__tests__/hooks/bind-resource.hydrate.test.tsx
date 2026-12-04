import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { render, waitFor } from "@solidjs/testing-library";
import { hydrate } from "solid-js/web";
import { commands } from "vitest/browser";
import { describe, expect } from "vitest";

import { bindResource } from "../../hooks/bind-resource";
import { BindHarness } from "./bind-harness";

const PROJECT_ID = "solid-bind-hydrate";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

describe("bindResource()", () => {
  it("server markup resumes, subscribes, and a refresh after resumption updates the view", async () => {
    applySession(null);
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderBindHarness();
    expect(host.textContent).toBe("loading");
    const rendered = host.querySelector("span");

    Object.assign(window, {
      _$HY: {
        events: [],
        completed: new WeakSet(),
        r: {},
      },
    });
    applySession(SIGNED_IN);
    const dispose = hydrate(() => <BindHarness />, host);

    await waitFor(() => expect(host.textContent).toBe("authenticated"));
    expect(host.querySelector("span")).toBe(rendered);
    applySession(null);
    await sessionStore().refresh();

    await waitFor(() => expect(host.textContent).toBe("unauthenticated"));
    dispose();
    host.remove();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
    const rendered: string[] = [];
    const screen = render(() => {
      const bound = bindResource("useThing", sessionStore());
      rendered.push(bound.status);
      return <span>{bound.status}</span>;
    });

    expect(rendered[0]).toBe("loading");
    await waitFor(() => {
      expect(screen.container.textContent).toBe("authenticated");
    });
    screen.unmount();
    unwarm();
  });
});

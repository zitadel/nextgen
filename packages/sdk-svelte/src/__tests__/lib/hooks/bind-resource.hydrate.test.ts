import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { hydrate, unmount } from "svelte";
import { commands } from "vitest/browser";
import { describe, expect, vi } from "vitest";

import BindHarness from "./BindHarness.svelte";

const PROJECT_ID = "svelte-bind-hydrate";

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

    applySession(SIGNED_IN);
    const app = hydrate(BindHarness, { target: host, props: {} });

    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    expect(host.querySelector("span")).toBe(rendered);
    applySession(null);
    await sessionStore().refresh();

    await vi.waitFor(() => {
      expect(host.textContent).toBe("unauthenticated");
    });
    unmount(app);
    host.remove();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
    const host = document.createElement("div");
    document.body.appendChild(host);
    host.innerHTML = await commands.renderBindHarness();
    const rendered = host.querySelector("span");

    const app = hydrate(BindHarness, { target: host, props: {} });

    expect(host.textContent).toBe("loading");
    await vi.waitFor(() => {
      expect(host.textContent).toBe("authenticated");
    });
    expect(host.querySelector("span")).toBe(rendered);
    unmount(app);
    unwarm();
    host.remove();
  });
});

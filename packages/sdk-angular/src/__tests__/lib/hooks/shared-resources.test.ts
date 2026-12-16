import { TestBed } from "@angular/core/testing";
import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { describe, expect, vi } from "vitest";

import { SharedResources } from "../../../lib/hooks/shared-resources";

const PROJECT_ID = "angular-shared";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

/**
 * `it` with a root element that looks server-rendered, as Angular's server renderer marks it.
 */
const it = mockIt.extend<{ serverRendered: HTMLElement }>({
  serverRendered: async ({ task }, use) => {
    const root = document.createElement("div");
    root.setAttribute("ng-server-context", "ssr");
    root.setAttribute("data-test", task.id);
    document.body.append(root);
    await use(root);
    root.remove();
  },
});

describe("SharedResources", () => {
  it("returns one binding per store", () => {
    const shared = TestBed.inject(SharedResources);

    expect(shared.bind(sessionStore())).toBe(shared.bind(sessionStore()));
    expect(shared.bind(userStore())).not.toBe(shared.bind(sessionStore()));
  });

  it("shows a cached answer at once in a client-rendered application", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    expect(TestBed.inject(SharedResources).bind(sessionStore()).status()).toBe("authenticated");
  });

  it("shows loading until a server-rendered application is stable", async ({ serverRendered }) => {
    expect(serverRendered.isConnected).toBe(true);
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const bound = TestBed.inject(SharedResources).bind(sessionStore());

    expect(bound.status()).toBe("loading");
    await vi.waitFor(() => {
      expect(bound.status()).toBe("authenticated");
    });
  });

  it("stops following the store when the application is destroyed", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const bound = TestBed.inject(SharedResources).bind(sessionStore());

    TestBed.resetTestingModule();
    applySession(null);
    await sessionStore().refresh();

    expect(bound.status()).toBe("authenticated");
  });
});

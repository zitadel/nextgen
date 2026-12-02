import { render } from "@qwik.dev/core";
import { useBindResource } from "../hooks/bind-resource";
import { BindResourceHarness } from "./bind-resource-harness";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

function useOutside() {
  return useBindResource("useThing", "session", { projectId: "proj-1" });
}

async function mount(): Promise<View> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  await render(host, <BindResourceHarness />);
  const text = (selector: string): string => {
    return host.querySelector(selector)?.textContent ?? "";
  };
  return {
    keys: () => text("[data-keys]").split(","),
    refreshType: () => text("[data-refresh-type]"),
    status: () => text("[data-status]"),
    display: () => text("[data-display]") || undefined,
    unmount: () => host.remove(),
  };
}

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

interface View {
  keys: () => string[];
  refreshType: () => string;
  status: () => string;
  display: () => string | null | undefined;
  unmount: () => void;
}

async function settle(check: () => boolean): Promise<void> {
  await vi.waitFor(() => {
    if (!check()) {
      throw new Error("not yet");
    }
  });
}

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  applySession(null);
  _resetSessionStoresForTesting();
});

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", async () => {
    const view = await mount();

    expect(view.keys()).toEqual(["error", "isRefreshing", "refresh", "session", "status"]);
    view.unmount();
  });

  it("returns the refresh of the store it looked up for the options", async () => {
    const view = await mount();

    expect(view.refreshType()).toBe("function");
    view.unmount();
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const view = await mount();
    await settle(() => view.status() === "unauthenticated");

    applySession(BOB);
    await sessionStore({ projectId: "proj-1" }).refresh();
    await settle(() => view.status() === "authenticated");

    expect(view.display()).toBe("Bob");
    view.unmount();
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = await mount();
    await settle(() => first.status() === "authenticated");
    first.unmount();

    const second = await mount();
    await settle(() => second.status() === "authenticated");
    second.unmount();
  });

  it("starts from the loading snapshot before the first read", async () => {
    const view = await mount();

    expect(view.status()).toBe("loading");
    view.unmount();
  });

  it("throws outside a component", () => {
    expect(() => useOutside()).toThrow(/useThing\(\)/);
  });
});

import { render } from "@qwik.dev/core";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useBindResource } from "../hooks/bind-resource";
import { BindResourceHarness } from "./bind-resource-harness";

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  applySession(null);
  document.body.replaceChildren();
  _resetSessionStoresForTesting();
});

function mount(): HTMLElement {
  const host = document.createElement("div");
  document.body.appendChild(host);
  return host;
}

describe("useBindResource()", () => {
  it("returns the fields of the bound store's snapshot and refresh, nothing else", async () => {
    const host = mount();

    await render(host, <BindResourceHarness />);

    expect(host.querySelector("[data-keys]")?.textContent).toBe(
      "error,isRefreshing,refresh,session,status",
    );
  });

  it("returns the refresh of the store it looked up for the options", async () => {
    const host = mount();

    await render(host, <BindResourceHarness />);

    expect(host.querySelector("[data-refresh-type]")?.textContent).toBe("function");
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    const host = mount();
    await render(host, <BindResourceHarness />);
    await expect
      .poll(() => host.querySelector("[data-status]")?.textContent)
      .toBe("unauthenticated");

    applySession(BOB);
    await sessionStore({ projectId: "proj-1" }).refresh();

    await expect.poll(() => host.querySelector("[data-status]")?.textContent).toBe("authenticated");
  });

  it("keeps the answer for a remount made within one second", async () => {
    applySession(BOB);
    const first = mount();
    await render(first, <BindResourceHarness />);
    await expect
      .poll(() => first.querySelector("[data-status]")?.textContent)
      .toBe("authenticated");
    first.remove();

    const second = mount();
    await render(second, <BindResourceHarness />);

    await expect
      .poll(() => second.querySelector("[data-status]")?.textContent)
      .toBe("authenticated");
  });

  it("starts from the loading snapshot before the first read", async () => {
    const host = mount();

    await render(host, <BindResourceHarness />);

    expect(host.querySelector("[data-status]")?.textContent).toBe("loading");
  });

  it("throws outside a component", () => {
    expect(() => {
      useBindResource("useThing", "session", { projectId: "proj-1" });
    }).toThrow(/useThing\(\)/);
  });
});

import { createSignal, render, type Signal } from "@qwik.dev/core";
import { applySession, clearSession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { SessionHarness } from "./session-harness";

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

async function mount(
  refreshes?: Signal<number>,
  refreshed?: Signal<ZitadelSessionSnapshot | undefined>,
): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  await render(host, <SessionHarness refreshes={refreshes} refreshed={refreshed} />);
  return host;
}

async function eventually(check: () => boolean): Promise<void> {
  const deadline = Date.now() + 10_000;
  while (!check()) {
    if (Date.now() > deadline) {
      throw new Error("the condition was not met in time");
    }
    await new Promise((resolve) => setTimeout(resolve, 20));
  }
}

const status = (host: HTMLElement): string =>
  host.querySelector("[data-status]")?.textContent ?? "";

beforeEach(() => {
  _resetSessionStoresForTesting();
  clearSession();
});

afterEach(() => {
  document.body.replaceChildren();
  _resetSessionStoresForTesting();
  clearSession();
});

describe("useSession()", () => {
  it("renders loading in the first render, then the signed-out answer", async () => {
    const host = await mount();

    expect(status(host)).toBe("loading");
    await eventually(() => status(host) === "unauthenticated");
  });

  it("renders the signed-in user the mock answers", async () => {
    applySession(BOB);

    const host = await mount();

    await eventually(() => status(host) === "authenticated");
    expect(host.querySelector("[data-name]")?.textContent).toBe("Bob");
  });

  it("refresh() updates the component and resolves with the new snapshot", async () => {
    const refreshed = createSignal<ZitadelSessionSnapshot | undefined>(undefined);
    const refreshes = createSignal(0);
    const host = await mount(refreshes, refreshed);
    await eventually(() => status(host) === "unauthenticated");

    applySession(BOB);
    refreshes.value = 1;

    await eventually(() => status(host) === "authenticated");
    await eventually(() => refreshed.value !== undefined);
    expect(refreshed.value).toMatchObject({ status: "authenticated" });
  });

  it("shows the same answer in every component of the same project", async () => {
    applySession(BOB);

    const first = await mount();
    const second = await mount();

    await eventually(() => status(first) === "authenticated" && status(second) === "authenticated");
  });
});

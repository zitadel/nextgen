import { createSignal, render, type Signal } from "@qwik.dev/core";
import { applySession, clearSession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { NoProjectHarness, SessionHarness } from "./session-harness";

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
    await expect.poll(() => status(host)).toBe("unauthenticated");
  });

  it("renders the signed-in user the mock answers", async () => {
    applySession(BOB);

    const host = await mount();

    await expect.poll(() => status(host)).toBe("authenticated");
    expect(host.querySelector("[data-name]")?.textContent).toBe("Bob");
  });

  it("refresh() updates the component and resolves with the new snapshot", async () => {
    const refreshed = createSignal<ZitadelSessionSnapshot | undefined>(undefined);
    const refreshes = createSignal(0);
    const host = await mount(refreshes, refreshed);
    await expect.poll(() => status(host)).toBe("unauthenticated");

    applySession(BOB);
    refreshes.value = 1;

    await expect.poll(() => status(host)).toBe("authenticated");
    await expect.poll(() => refreshed.value?.status).toBe("authenticated");
  });

  it("reports a missing project as an error, never as signed out", async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    await render(host, <NoProjectHarness />);

    await expect
      .poll(() => host.querySelector("[data-code]")?.textContent)
      .toBe("session.no_project");
    expect(host.querySelector("[data-status]")?.textContent).toBe("error");
  });

  it("reads a session of another project as signed out", async () => {
    applySession({ ...BOB, project_id: "proj-other" });

    const host = await mount();

    await expect.poll(() => status(host)).toBe("unauthenticated");
    expect(host.querySelector("[data-name]")?.textContent).toBe("none");
  });

  it("shows the same answer in every component of the same project", async () => {
    applySession(BOB);

    const first = await mount();
    const second = await mount();

    await expect
      .poll(() => [status(first), status(second)])
      .toEqual(["authenticated", "authenticated"]);
  });
});

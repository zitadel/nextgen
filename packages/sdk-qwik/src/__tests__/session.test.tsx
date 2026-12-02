import { it } from "@zitadel/api-mock/vitest-browser";
import { createSignal, render, type Signal } from "@qwik.dev/core";
import { applySession, clearSession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";
import { afterEach, describe, expect, vi } from "vitest";

import { SessionHarness } from "./session-harness";

const PROJECT_ID = "qwik-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

type RenderPage = Awaited<ReturnType<typeof render>>;

const pages: RenderPage[] = [];

async function mount(
  refreshes?: Signal<number>,
  refreshed?: Signal<ZitadelSessionSnapshot | undefined>,
): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  pages.push(await render(host, <SessionHarness refreshes={refreshes} refreshed={refreshed} />));
  return host;
}

const status = (host: HTMLElement): string =>
  host.querySelector("[data-status]")?.textContent ?? "";

/**
 * Removes every page and waits out the store's one-second hold, so the next test starts from loading.
 */
afterEach(async () => {
  if (!vi.isFakeTimers()) {
    vi.useFakeTimers();
  }
  for (const page of pages.splice(0)) {
    page.cleanup();
  }
  document.body.replaceChildren();
  clearSession();
  await vi.advanceTimersByTimeAsync(1000);
  vi.useRealTimers();
});

describe("useSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const host = await mount();

    expect(host.querySelector("[data-first]")?.textContent).toBe("loading");
    await expect.poll(() => status(host)).toBe("unauthenticated");
  });

  it("shows the same status in every component", async () => {
    const first = await mount();
    const second = await mount();

    await expect
      .poll(() => [status(first), status(second)])
      .toEqual(["unauthenticated", "unauthenticated"]);
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    const refreshed = createSignal<ZitadelSessionSnapshot | undefined>(undefined);
    const refreshes = createSignal(0);
    const host = await mount(refreshes, refreshed);
    const other = await mount();
    await expect.poll(() => status(host)).toBe("unauthenticated");

    applySession(SIGNED_IN);
    refreshes.value = 1;

    await expect.poll(() => status(host)).toBe("authenticated");
    await expect.poll(() => status(other)).toBe("authenticated");
    await expect.poll(() => refreshed.value?.status).toBe("authenticated");
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);

    const host = await mount();

    expect(host.querySelector("[data-first]")?.textContent).toBe("loading");
    await expect.poll(() => status(host)).toBe("authenticated");
    expect(host.querySelector("[data-name]")?.textContent).toBe("Bob");
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);

    const first = await mount();
    const second = await mount();

    await expect.poll(() => status(first)).toBe("authenticated");
    await expect.poll(() => status(second)).toBe("authenticated");
    expect(first.querySelector("[data-name]")?.textContent).toBe("Bob");
    expect(second.querySelector("[data-name]")?.textContent).toBe("Bob");
  });
});

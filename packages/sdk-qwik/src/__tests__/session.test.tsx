import { it } from "@zitadel/api-mock/vitest-browser";
import { createSignal, render, type Signal } from "@qwik.dev/core";
import { applySession, clearSession } from "@zitadel/api-mock";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect } from "vitest";

import { NoProjectHarness, SessionHarness } from "./session-harness";

async function mount(
  projectId: string,
  refreshes?: Signal<number>,
  refreshed?: Signal<ZitadelSessionSnapshot | undefined>,
): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  await render(
    host,
    <SessionHarness projectId={projectId} refreshes={refreshes} refreshed={refreshed} />,
  );
  return host;
}

const status = (host: HTMLElement): string =>
  host.querySelector("[data-status]")?.textContent ?? "";

beforeEach(() => {
  clearSession();
});

afterEach(() => {
  document.body.replaceChildren();
  clearSession();
});

describe("useSession()", () => {
  it("renders loading in the first render, then the signed-out answer", async () => {
    const host = await mount("qs0");

    expect(status(host)).toBe("loading");
    await expect.poll(() => status(host)).toBe("unauthenticated");
  });

  it("renders the signed-in user the mock answers", async () => {
    applySession({
      project_id: "qs1",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });

    const host = await mount("qs1");

    await expect.poll(() => status(host)).toBe("authenticated");
    expect(host.querySelector("[data-name]")?.textContent).toBe("Bob");
  });

  it("refresh() updates the component and resolves with the new snapshot", async () => {
    const refreshed = createSignal<ZitadelSessionSnapshot | undefined>(undefined);
    const refreshes = createSignal(0);
    const host = await mount("qs2", refreshes, refreshed);
    await expect.poll(() => status(host)).toBe("unauthenticated");

    applySession({
      project_id: "qs2",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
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
    applySession({
      project_id: "t4-0-other",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });

    const host = await mount("t4-0");

    await expect.poll(() => status(host)).toBe("unauthenticated");
    expect(host.querySelector("[data-name]")?.textContent).toBe("none");
  });

  it("shows the same answer in every component of the same project", async () => {
    applySession({
      project_id: "qs5",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });

    const first = await mount("qs5");
    const second = await mount("qs5");

    await expect
      .poll(() => [status(first), status(second)])
      .toEqual(["authenticated", "authenticated"]);
  });
});

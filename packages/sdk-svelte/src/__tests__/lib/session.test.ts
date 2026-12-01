import { applySession } from "@zitadel/api-mock";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { zitadelSession } from "../../lib/hooks/session";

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
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  vi.useRealTimers();
  _resetConfigForTesting();
});

describe("zitadelSession()", () => {
  it("reports a missing project as an error, never as signed out", async () => {
    const codes: string[] = [];

    const unsubscribe = zitadelSession().subscribe((value) => {
      codes.push(`${value.status}:${value.error?.code ?? ""}`);
    });

    await expect.poll(() => codes.at(-1)).toBe("error:session.no_project");
    unsubscribe();
  });

  it("holds loading in the first value, then the signed-out status the mock answers", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const statuses: string[] = [];

    const unsubscribe = zitadelSession({ project }).subscribe((value) => {
      statuses.push(value.status);
    });

    expect(statuses).toEqual(["loading"]);
    await expect.poll(() => statuses.at(-1)).toBe("unauthenticated");
    unsubscribe();
  });

  it("holds the signed-in user the mock answers", async () => {
    applySession(BOB);
    const project = configureZitadel({ projectId: "proj-1" });
    const store = zitadelSession({ project });
    let value = get(store);

    const unsubscribe = store.subscribe((next) => {
      value = next;
    });

    expect(value).toMatchObject({ status: "loading", session: null, error: null });
    await expect.poll(() => value.status).toBe("authenticated");
    expect(value.session).toMatchObject({ userId: "user-1", display: "Bob" });
    unsubscribe();
  });

  it("reads a session of another project as signed out", async () => {
    applySession({ ...BOB, project_id: "proj-other" });
    const project = configureZitadel({ projectId: "proj-1" });
    let value = get(zitadelSession({ project }));

    const unsubscribe = zitadelSession({ project }).subscribe((next) => {
      value = next;
    });

    await expect.poll(() => value.status).toBe("unauthenticated");
    expect(value.session).toBeNull();
    unsubscribe();
  });

  it("shows the same answer in every store of the same project", async () => {
    applySession(BOB);
    const project = configureZitadel({ projectId: "proj-1" });
    const seen: string[] = [];
    const first = zitadelSession({ project }).subscribe((value) => {
      seen.push(`first:${value.status}`);
    });
    const second = zitadelSession({ project }).subscribe((value) => {
      seen.push(`second:${value.status}`);
    });

    await expect.poll(() => seen).toContain("first:authenticated");
    await expect.poll(() => seen).toContain("second:authenticated");
    first();
    second();
  });

  it("refresh() resolves with the new snapshot and updates the store", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const store = zitadelSession({ project });
    let value = get(store);
    const unsubscribe = store.subscribe((next) => {
      value = next;
    });
    await expect.poll(() => value.status).toBe("unauthenticated");

    applySession(BOB);
    const snapshot = await value.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(value.status).toBe("authenticated");
    expect(await store.refresh()).toMatchObject({ status: "authenticated" });
    unsubscribe();
  });

  it("drops the read 1000 ms after the last subscriber leaves and reads again for the next", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const store = zitadelSession({ project });
    let value = get(store);
    const unsubscribe = store.subscribe((next) => {
      value = next;
    });
    await expect.poll(() => value.status).toBe("unauthenticated");
    vi.useFakeTimers();
    unsubscribe();
    await vi.advanceTimersByTimeAsync(1000);
    vi.useRealTimers();

    applySession(BOB);
    const again = store.subscribe((next) => {
      value = next;
    });

    await expect.poll(() => value.status).toBe("authenticated");
    again();
  });
});

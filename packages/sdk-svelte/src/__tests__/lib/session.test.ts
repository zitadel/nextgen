import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";

import { zitadelSession } from "../../lib/hooks/session";

beforeEach(() => {});

afterEach(() => {
  vi.useRealTimers();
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
    const project = { proxyPath: "/__nextgen", projectId: "t1-0" };
    const statuses: string[] = [];

    const unsubscribe = zitadelSession({ project }).subscribe((value) => {
      statuses.push(value.status);
    });

    expect(statuses).toEqual(["loading"]);
    await expect.poll(() => statuses.at(-1)).toBe("unauthenticated");
    unsubscribe();
  });

  it("holds the signed-in user the mock answers", async () => {
    applySession({
      project_id: "t2-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t2-0" };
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
    applySession({
      project_id: "t3-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t3-1" };
    let value = get(zitadelSession({ project }));

    const unsubscribe = zitadelSession({ project }).subscribe((next) => {
      value = next;
    });

    await expect.poll(() => value.status).toBe("unauthenticated");
    expect(value.session).toBeNull();
    unsubscribe();
  });

  it("shows the same answer in every store of the same project", async () => {
    applySession({
      project_id: "t4-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t4-0" };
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
    const project = { proxyPath: "/__nextgen", projectId: "t5-0" };
    const store = zitadelSession({ project });
    let value = get(store);
    const unsubscribe = store.subscribe((next) => {
      value = next;
    });
    await expect.poll(() => value.status).toBe("unauthenticated");

    applySession({
      project_id: "t5-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const snapshot = await value.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(value.status).toBe("authenticated");
    expect(await store.refresh()).toMatchObject({ status: "authenticated" });
    unsubscribe();
  });

  it("drops the read 1000 ms after the last subscriber leaves and reads again for the next", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t6-0" };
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

    applySession({
      project_id: "t6-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const again = store.subscribe((next) => {
      value = next;
    });

    await expect.poll(() => value.status).toBe("authenticated");
    again();
  });
});

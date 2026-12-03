import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { get } from "svelte/store";
import { describe, expect, vi } from "vitest";

import { zitadelSession } from "../../lib/hooks/session";

const PROJECT_ID = "svelte-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

/**
 * `it` that leaves the session store forgotten after each test, so the next test starts from loading.
 *
 * A test releases its subscribers on real timers, which starts the store's one-second hold there.
 * Holding and releasing the stores again on fake timers starts the hold anew, and advancing past
 * both holds (the user view's, then the session's) forgets the answer without waiting.
 */
const it = mockIt.extend<{ forgetSession: undefined }>({
  forgetSession: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      applySession(null);
      vi.useFakeTimers();
      const releaseUser = userStore().subscribe(() => {});
      const releaseSession = sessionStore().subscribe(() => {});
      releaseUser();
      releaseSession();
      await vi.advanceTimersByTimeAsync(2000);
      vi.useRealTimers();
    },
    { auto: true },
  ],
});

describe("zitadelSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const statuses: string[] = [];

    const unsubscribe = zitadelSession().subscribe((value) => {
      statuses.push(value.status);
    });

    expect(statuses).toEqual(["loading"]);
    await expect.poll(() => statuses.at(-1)).toBe("unauthenticated");
    unsubscribe();
  });

  it("shows the same status in every component", async () => {
    const seen: string[] = [];
    const first = zitadelSession().subscribe((value) => {
      seen.push(`first:${value.status}`);
    });
    const second = zitadelSession().subscribe((value) => {
      seen.push(`second:${value.status}`);
    });

    await expect.poll(() => seen).toContain("first:unauthenticated");
    await expect.poll(() => seen).toContain("second:unauthenticated");
    first();
    second();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    const first = zitadelSession();
    let latest = "";
    const unsubscribe = first.subscribe((value) => {
      latest = value.status;
    });
    const second = zitadelSession();
    let other = "";
    const unsubscribeOther = second.subscribe((value) => {
      other = value.status;
    });
    await expect.poll(() => other).toBe("unauthenticated");

    applySession(SIGNED_IN);
    const snapshot = await first.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(latest).toBe("authenticated");
    await expect.poll(() => other).toBe("authenticated");
    unsubscribe();
    unsubscribeOther();
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    const store = zitadelSession();
    let value = get(store);

    const unsubscribe = store.subscribe((next) => {
      value = next;
    });

    expect(value.status).toBe("loading");
    await expect.poll(() => value.status).toBe("authenticated");
    expect(value.session).toMatchObject({ userId: "user-1", display: "Bob" });
    unsubscribe();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    const seen: string[] = [];
    const first = zitadelSession().subscribe((value) => {
      seen.push(`first:${value.session?.display ?? ""}`);
    });
    const second = zitadelSession().subscribe((value) => {
      seen.push(`second:${value.session?.display ?? ""}`);
    });

    await expect.poll(() => seen).toContain("first:Bob");
    await expect.poll(() => seen).toContain("second:Bob");
    first();
    second();
  });
});

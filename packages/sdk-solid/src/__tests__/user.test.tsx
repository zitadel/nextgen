import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { cleanup, render, renderHook, waitFor } from "@solidjs/testing-library";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { describe, expect, vi } from "vitest";

import { createUser } from "../index";

const PROJECT_ID = "solid-user";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

function Status() {
  const user = createUser();
  return <span>{user.status}</span>;
}

function Name() {
  const user = createUser();
  return <span>{user.user?.display ?? "…"}</span>;
}

/**
 * `it` that leaves the session store forgotten after each test, so the next test starts from loading.
 *
 * A test releases its subscribers on real timers, which starts the store's one-second hold there, and the user view's after it.
 * Holding and releasing the store again on fake timers starts the hold anew, and advancing past it
 * forgets the answer without waiting.
 */
const it = mockIt.extend<{ forgetSession: undefined }>({
  forgetSession: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      vi.useFakeTimers();
      applySession(null);
      cleanup();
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

describe("useUser()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const { container, findByText } = render(() => <Status />);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
  });

  it("shows the same status in every component", async () => {
    const { findAllByText } = render(() => (
      <>
        <Status />
        <Status />
        <Status />
      </>
    ));

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    const first = renderHook(() => createUser());
    const second = renderHook(() => createUser());
    await waitFor(() => expect(second.result.status).toBe("unauthenticated"));

    applySession(SIGNED_IN);
    const snapshot = await first.result.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    await waitFor(() => expect(first.result.status).toBe("authenticated"));
    await waitFor(() => expect(second.result.status).toBe("authenticated"));
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);

    const { result } = renderHook(() => createUser());

    expect(result).toMatchObject({ status: "loading", user: null, error: null });
    await waitFor(() => expect(result.status).toBe("authenticated"));
    expect(result.user).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);

    const { findAllByText } = render(() => (
      <>
        <Name />
        <Name />
        <Name />
      </>
    ));

    expect(await findAllByText("Bob")).toHaveLength(3);
  });
});

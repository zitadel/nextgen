import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { sessionStore, userStore } from "@zitadel/sdk-core/session";
import { act, cleanup, render, renderHook, waitFor } from "@testing-library/react";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, vi } from "vitest";

import { useUser } from "../index";

const PROJECT_ID = "react-user";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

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

function Status() {
  return <span>{useUser().status}</span>;
}

function Name() {
  const { user } = useUser();
  return <span>{user?.display ?? "…"}</span>;
}

describe("useUser()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const { container, findByText } = render(<Status />);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
  });

  it("shows the same status in every component", async () => {
    const { findAllByText } = render(
      <StrictMode>
        <Status />
        <Status />
        <Status />
      </StrictMode>,
    );

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    const first = renderHook(() => useUser());
    const second = renderHook(() => useUser());
    await waitFor(() => expect(second.result.current.status).toBe("unauthenticated"));

    applySession({
      project_id: PROJECT_ID,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
    let snapshot: unknown;
    await act(async () => {
      snapshot = await first.result.current.refresh();
    });

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(first.result.current.status).toBe("authenticated");
    expect(second.result.current.status).toBe("authenticated");
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });

    const { result } = renderHook(() => useUser());

    expect(result.current).toMatchObject({ status: "loading", user: null, error: null });
    await waitFor(() => expect(result.current.status).toBe("authenticated"));
    expect(result.current.user).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  it("shows the signed-in user in every component", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });

    const { findAllByText } = render(
      <StrictMode>
        <Name />
        <Name />
        <Name />
      </StrictMode>,
    );

    expect(await findAllByText("Bob")).toHaveLength(3);
  });

  it("renders the loading status on the server", () => {
    expect(renderToString(<Status />)).toContain("loading");
  });
});

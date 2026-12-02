import { it } from "@zitadel/api-mock/vitest-browser";
import { cleanup, render, renderHook, waitFor } from "@solidjs/testing-library";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { afterEach, describe, expect, vi } from "vitest";

import { createSession } from "../index";

const PROJECT_ID = "solid-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

function Status() {
  const session = createSession();
  return <span>{session.status}</span>;
}

function Name() {
  const session = createSession();
  return <span>{session.session?.display ?? "…"}</span>;
}

/**
 * Disposes every owner and waits out the store's one-second hold, so the next test starts from loading.
 */
afterEach(async () => {
  applySession(null);
  if (!vi.isFakeTimers()) {
    vi.useFakeTimers();
  }
  cleanup();
  await vi.advanceTimersByTimeAsync(1000);
  vi.useRealTimers();
});

describe("createSession()", () => {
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
    const first = renderHook(() => createSession());
    const second = renderHook(() => createSession());
    await waitFor(() => expect(second.result.status).toBe("unauthenticated"));

    applySession(SIGNED_IN);
    const snapshot = await first.result.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    await waitFor(() => expect(first.result.status).toBe("authenticated"));
    await waitFor(() => expect(second.result.status).toBe("authenticated"));
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);

    const { result } = renderHook(() => createSession());

    expect(result).toMatchObject({ status: "loading", session: null, error: null });
    await waitFor(() => expect(result.status).toBe("authenticated"));
    expect(result.session).toMatchObject({ userId: "user-1", display: "Bob" });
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

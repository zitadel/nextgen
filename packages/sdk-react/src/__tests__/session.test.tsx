import { it } from "@zitadel/api-mock/vitest-browser";
import { act, cleanup, render, renderHook, waitFor } from "@testing-library/react";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, vi } from "vitest";

import { useSession } from "../index";

const PROJECT_ID = "react-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

/**
 * Unmounts every tree and waits out the store's one-second hold, so the next test starts from loading.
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

function Status() {
  return <span>{useSession().status}</span>;
}

function Name() {
  const { session } = useSession();
  return <span>{session?.display ?? "…"}</span>;
}

describe("useSession()", () => {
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
    const first = renderHook(() => useSession());
    const second = renderHook(() => useSession());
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

    const { result } = renderHook(() => useSession());

    expect(result.current).toMatchObject({ status: "loading", session: null, error: null });
    await waitFor(() => expect(result.current.status).toBe("authenticated"));
    expect(result.current.session).toMatchObject({ userId: "user-1", display: "Bob" });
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

import { it } from "@zitadel/api-mock/vitest-browser";
import { act, render, renderHook, waitFor } from "@testing-library/react";
import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { StrictMode, useEffect, useState } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect } from "vitest";

import { useSession } from "../../index";

const PROJECT_ID = "react-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

function Status() {
  return <span>{useSession().status}</span>;
}

function Name() {
  const { session } = useSession();
  return <span>{session?.display ?? "…"}</span>;
}

function LateStatus() {
  const [late, setLate] = useState("not called");
  useEffect(() => {
    try {
      // biome-ignore lint/correctness/useHookAtTopLevel: the test calls the hook where React forbids it, to check the refusal.
      setLate(useSession().status);
    } catch (error) {
      setLate((error as { code?: string }).code ?? String(error));
    }
  }, []);
  return <span>{late}</span>;
}

describe("useSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const { container, findByText, unmount } = render(<Status />);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
    unmount();
  });

  it("refuses a call made after the component mounted", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { findByText, unmount } = render(<LateStatus />);

    expect(await findByText("E_ZITADEL_HOOK_OUTSIDE_COMPONENT")).toBeTruthy();
    unmount();
  });

  it("shows the same status in every component of the page", async () => {
    applySession(null);
    await sessionStore().refresh();

    const { findAllByText, unmount } = render(
      <StrictMode>
        <Status />
        <Status />
        <Status />
      </StrictMode>,
    );

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
    unmount();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const first = renderHook(() => useSession());
    const second = renderHook(() => useSession());
    await waitFor(() => {
      expect(second.result.current.status).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    let snapshot: unknown;
    await act(async () => {
      snapshot = await first.result.current.refresh();
    });

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(first.result.current.status).toBe("authenticated");
    expect(second.result.current.status).toBe("authenticated");
    first.unmount();
    second.unmount();
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { result, unmount } = renderHook(() => useSession());

    await waitFor(() => {
      expect(result.current.status).toBe("authenticated");
    });
    expect(result.current.session).toMatchObject({ userId: "user-1", display: "Bob" });
    unmount();
  });

  it("shows the signed-in user in every component of the page", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { findAllByText, unmount } = render(
      <StrictMode>
        <Name />
        <Name />
        <Name />
      </StrictMode>,
    );

    expect(await findAllByText("Bob")).toHaveLength(3);
    unmount();
  });

  it("renders the loading status on the server", () => {
    expect(renderToString(<Status />)).toContain("loading");
  });
});

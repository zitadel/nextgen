import { it } from "@zitadel/api-mock/vitest-browser";
import { act, cleanup, render, renderHook, waitFor } from "@testing-library/react";
import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect } from "vitest";

import { useSession } from "../index";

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

afterEach(() => {
  cleanup();
});

describe("useSession()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { findByText } = render(<Status />);

    expect(await findByText("unauthenticated")).toBeTruthy();
  });

  it("shows the same status in every component of the page", async () => {
    applySession(null);
    await sessionStore().refresh();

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
    applySession(null);
    await sessionStore().refresh();
    const first = renderHook(() => useSession());
    const second = renderHook(() => useSession());
    await waitFor(() => expect(second.result.current.status).toBe("unauthenticated"));

    applySession(SIGNED_IN);
    let snapshot: unknown;
    await act(async () => {
      snapshot = await first.result.current.refresh();
    });

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(first.result.current.status).toBe("authenticated");
    expect(second.result.current.status).toBe("authenticated");
  });

  it("keeps the answer for a component that mounts later", async () => {
    applySession(SIGNED_IN);
    const first = renderHook(() => useSession());
    await act(async () => {
      await first.result.current.refresh();
    });
    first.unmount();

    const { result } = renderHook(() => useSession());

    expect(result.current.status).toBe("authenticated");
    expect(result.current.session).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  it("shows the signed-in user in every component of the page", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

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

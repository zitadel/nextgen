import { it } from "@zitadel/api-mock/vitest-browser";
import { sessionStore } from "@zitadel/sdk-core/session";
import { act, render, renderHook, waitFor } from "@testing-library/react";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect } from "vitest";

import { useUser } from "../../index";

const PROJECT_ID = "react-user";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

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
    const first = renderHook(() => useUser());
    const second = renderHook(() => useUser());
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
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { result } = renderHook(() => useUser());

    await waitFor(() => {
      expect(result.current.status).toBe("authenticated");
    });
    expect(result.current.user).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  it("shows the signed-in user in every component", async () => {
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

import { it } from "@zitadel/api-mock/vitest-browser";
import { sessionStore } from "@zitadel/sdk-core/session";
import { render, renderHook, waitFor } from "@solidjs/testing-library";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { createSignal, onMount } from "solid-js";
import { describe, expect } from "vitest";

import { type ZitadelSessionResult, createSession } from "../../index";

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

function LateStatus() {
  const [late, setLate] = createSignal<ZitadelSessionResult | null>(null);
  onMount(() => {
    setLate(createSession());
  });
  return <span>{late()?.status ?? "not called"}</span>;
}

describe("createSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const { container, findByText, unmount } = render(() => <Status />);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
    unmount();
  });

  it("shows the session when it is called after the component mounted", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { findByText, unmount } = render(() => <LateStatus />);

    expect(await findByText("authenticated")).toBeTruthy();
    unmount();
  });

  it("shows the same status in every component", async () => {
    applySession(null);
    await sessionStore().refresh();

    const { findAllByText, unmount } = render(() => (
      <>
        <Status />
        <Status />
        <Status />
      </>
    ));

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
    unmount();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const first = renderHook(() => createSession());
    const second = renderHook(() => createSession());
    await waitFor(() => {
      expect(second.result.status).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    const snapshot = await first.result.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    await waitFor(() => {
      expect(first.result.status).toBe("authenticated");
    });
    await waitFor(() => {
      expect(second.result.status).toBe("authenticated");
    });
    first.cleanup();
    second.cleanup();
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { result, cleanup } = renderHook(() => createSession());

    await waitFor(() => {
      expect(result.status).toBe("authenticated");
    });
    expect(result.session).toMatchObject({ userId: "user-1", display: "Bob" });
    cleanup();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { findAllByText, unmount } = render(() => (
      <>
        <Name />
        <Name />
        <Name />
      </>
    ));

    expect(await findAllByText("Bob")).toHaveLength(3);
    unmount();
  });
});

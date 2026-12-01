import { act, render, renderHook, waitFor } from "@testing-library/react";
import { _resetConfigForTesting, configureZitadel, type ZitadelProject } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useSession } from "../index";

function Status({ project }: { project: ZitadelProject }) {
  return <span>{useSession({ project }).status}</span>;
}

function Name({ project }: { project: ZitadelProject }) {
  const { session } = useSession({ project });
  return <span>{session?.display ?? "…"}</span>;
}

const BOB = {
  project_id: "proj-1",
  user_id: "user-1",
  user: {
    user_id: "user-1",
    identifier: "bob@example.com",
    display: "Bob",
  },
};

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetConfigForTesting();
});

describe("useSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const project = configureZitadel({ projectId: "proj-1" });

    const { container, findByText } = render(<Status project={project} />);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
  });

  it("reports a missing project as an error, never as signed out", async () => {
    const { result } = renderHook(() => useSession());

    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(result.current.error).toMatchObject({ code: "session.no_project" });
    expect(result.current.session).toBeNull();
  });

  it("shows the same status in every component of the same project", async () => {
    const project = configureZitadel({ projectId: "proj-1" });

    const { findAllByText } = render(
      <StrictMode>
        <Status project={project} />
        <Status project={project} />
        <Status project={project} />
      </StrictMode>,
    );

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    const project = configureZitadel({ projectId: "proj-1" });
    const first = renderHook(() => useSession({ project }));
    const second = renderHook(() => useSession({ project }));
    await waitFor(() => expect(second.result.current.status).toBe("unauthenticated"));

    applySession(BOB);
    let snapshot: unknown;
    await act(async () => {
      snapshot = await first.result.current.refresh();
    });

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(first.result.current.status).toBe("authenticated");
    expect(second.result.current.status).toBe("authenticated");
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession(BOB);
    const project = configureZitadel({ projectId: "proj-1" });

    const { result } = renderHook(() => useSession({ project }));

    expect(result.current).toMatchObject({
      status: "loading",
      session: null,
      error: null,
    });
    await waitFor(() => expect(result.current.status).toBe("authenticated"));
    expect(result.current.session).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  it("shows the signed-in user in every component of the same project", async () => {
    applySession(BOB);
    const project = configureZitadel({ projectId: "proj-1" });

    const { findAllByText } = render(
      <StrictMode>
        <Name project={project} />
        <Name project={project} />
        <Name project={project} />
      </StrictMode>,
    );

    expect(await findAllByText("Bob")).toHaveLength(3);
  });

  it("reads a session of another project as signed out", async () => {
    applySession({ ...BOB, project_id: "proj-other" });
    const project = configureZitadel({ projectId: "proj-1" });

    const { result } = renderHook(() => useSession({ project }));

    await waitFor(() => expect(result.current.status).toBe("unauthenticated"));
    expect(result.current.session).toBeNull();
  });

  it("renders the loading status on the server", () => {
    const project = configureZitadel({ projectId: "proj-1" });

    expect(renderToString(<Status project={project} />)).toContain("loading");
  });
});

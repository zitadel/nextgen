import { it } from "@zitadel/api-mock/vitest-browser";
import { render, renderHook, waitFor } from "@solidjs/testing-library";
import type { ZitadelProject } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { createEffect, createRoot } from "solid-js";
import { afterEach, beforeEach, describe, expect } from "vitest";

import { createSession } from "../index";

function Status(props: { project: ZitadelProject }) {
  const session = createSession({ project: props.project });
  return <span>{session.status}</span>;
}

function Name(props: { project: ZitadelProject }) {
  const session = createSession({ project: props.project });
  return <span>{session.session?.display ?? "…"}</span>;
}

function NoProject() {
  const session = createSession();
  return <span>{`${session.status}:${session.error?.code ?? ""}`}</span>;
}

beforeEach(() => {});

afterEach(() => {});

describe("createSession()", () => {
  it("throws the stable code when it is called outside a root", () => {
    expect(() => createSession({ projectId: "t0-0" })).toThrow(
      expect.objectContaining({ code: "E_ZITADEL_HOOK_OUTSIDE_COMPONENT" }),
    );
  });

  it("renders loading, then the signed-out status the mock answers", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t1-0" };

    const { container, findByText } = render(() => <Status project={project} />);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
  });

  it("shows a changed identity after a refresh", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t2-0" };
    applySession({
      project_id: "t2-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const { result } = renderHook(() => createSession({ project }));
    await waitFor(() => expect(result.session?.display).toBe("Bob"));

    applySession({
      project_id: "t2-0",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Alice" },
    });
    await result.refresh();

    expect(result.session?.display).toBe("Alice");
  });

  it("reports a missing project as an error, never as signed out", async () => {
    const { findByText } = render(() => <NoProject />);

    expect(await findByText("error:session.no_project")).toBeTruthy();
  });

  it("shows the same status in every component of the same project", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t4-0" };

    const { findAllByText } = render(() => (
      <>
        <Status project={project} />
        <Status project={project} />
        <Status project={project} />
      </>
    ));

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession({
      project_id: "t5-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t5-0" };

    const { result } = renderHook(() => createSession({ project }));

    expect(result).toMatchObject({ status: "loading", session: null, error: null });
    await waitFor(() => expect(result.status).toBe("authenticated"));
    expect(result.session).toMatchObject({ userId: "user-1", display: "Bob" });
  });

  it("shows the signed-in user in every component of the same project", async () => {
    applySession({
      project_id: "t6-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t6-0" };

    const { findAllByText } = render(() => (
      <>
        <Name project={project} />
        <Name project={project} />
        <Name project={project} />
      </>
    ));

    expect(await findAllByText("Bob")).toHaveLength(3);
  });

  it("reads a session of another project as signed out", async () => {
    applySession({
      project_id: "t7-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t7-1" };

    const { result } = renderHook(() => createSession({ project }));

    await waitFor(() => expect(result.status).toBe("unauthenticated"));
    expect(result.session).toBeNull();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t8-0" };
    const first = renderHook(() => createSession({ project }));
    const second = renderHook(() => createSession({ project }));
    await waitFor(() => expect(second.result.status).toBe("unauthenticated"));

    applySession({
      project_id: "t8-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const snapshot = await first.result.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    await waitFor(() => expect(first.result.status).toBe("authenticated"));
    await waitFor(() => expect(second.result.session?.display).toBe("Bob"));
  });

  it("stops updating once its owner is disposed", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t9-0" };
    const first = renderHook(() => createSession({ project }));
    await waitFor(() => expect(first.result.status).toBe("unauthenticated"));
    first.cleanup();
    const second = renderHook(() => createSession({ project }));
    await waitFor(() => expect(second.result.status).toBe("unauthenticated"));

    applySession({
      project_id: "t9-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    await second.result.refresh();

    await waitFor(() => expect(second.result.status).toBe("authenticated"));
    expect(first.result.status).toBe("unauthenticated");
  });

  it("updates a reactive reader when the status changes", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t10-0" };
    const seen: string[] = [];
    const dispose = createRoot((disposeRoot) => {
      const session = createSession({ project });
      createEffect(() => {
        seen.push(session.status);
      });
      return disposeRoot;
    });

    await waitFor(() => expect(seen).toContain("unauthenticated"));
    dispose();

    expect(seen[0]).toBe("loading");
  });
});

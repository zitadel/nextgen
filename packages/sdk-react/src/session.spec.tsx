import { act, render, renderHook, waitFor } from "@testing-library/react";
import { _resetConfigForTesting, configureZitadel, type ZitadelProject } from "@zitadel/api/config";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { StrictMode } from "react";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useSession } from "./index";

function Status({ project }: { project: ZitadelProject }) {
  return <span>{useSession({ project }).status}</span>;
}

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

    let snapshot: unknown;
    await act(async () => {
      snapshot = await first.result.current.refresh();
    });

    expect(snapshot).toMatchObject({ status: "unauthenticated" });
    expect(first.result.current.status).toBe("unauthenticated");
    expect(second.result.current.status).toBe("unauthenticated");
  });

  it("renders the loading status on the server", () => {
    const project = configureZitadel({ projectId: "proj-1" });

    expect(renderToString(<Status project={project} />)).toContain("loading");
  });
});

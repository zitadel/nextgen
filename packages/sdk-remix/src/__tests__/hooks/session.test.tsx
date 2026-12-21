/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import type { Handle } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect } from "vitest";

import { type ZitadelSessionResult, useSession } from "../../components";

const PROJECT_ID = "remix-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

/**
 * A component that renders the status of the session it reads.
 *
 * @param handle - The component's handle.
 * @returns The render function.
 */
function Status(handle: Handle) {
  const session = useSession(handle);
  return () => <span>{session.status}</span>;
}

/**
 * A component that renders the name of the signed-in user, or a placeholder.
 *
 * @param handle - The component's handle.
 * @returns The render function.
 */
function Name(handle: Handle) {
  const session = useSession(handle);
  return () => <span>{session.session?.display ?? "…"}</span>;
}

/**
 * A component that reads the session and hands the result to the test.
 *
 * @param handle - The component's handle, with the callback that receives the result.
 * @returns The render function.
 */
function Probe(handle: Handle<{ onRead: (result: ZitadelSessionResult) => void }>) {
  handle.props.onRead(useSession(handle));
  return () => <span>{"probe"}</span>;
}

/**
 * A component that calls the hook after it is in the DOM, by queueing the call as a task, and then
 * renders the status it read.
 *
 * @param handle - The component's handle.
 * @returns The render function.
 */
function LateStatus(handle: Handle) {
  let late: ZitadelSessionResult | null = null;
  handle.queueTask(() => {
    late = useSession(handle);
    handle.update();
  });
  return () => <span>{late?.status ?? "not called"}</span>;
}

describe("useSession()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Status />);

    await expect.poll(() => $("span")?.textContent).toBe("unauthenticated");
    cleanup();
  });

  it("shows the session when it is called after the component mounted", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { $, cleanup } = render(<LateStatus />);

    await expect.poll(() => $("span")?.textContent).toBe("authenticated");
    cleanup();
  });

  it("shows the same status in every component", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { $$, cleanup } = render(
      <>
        <Status />
        <Status />
        <Status />
      </>,
    );

    await expect
      .poll(() => [...$$("span")].map((span) => span.textContent))
      .toEqual(["unauthenticated", "unauthenticated", "unauthenticated"]);
    cleanup();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const firstReads: ZitadelSessionResult[] = [];
    const secondReads: ZitadelSessionResult[] = [];
    const first = render(<Probe onRead={(result) => firstReads.push(result)} />);
    const second = render(<Probe onRead={(result) => secondReads.push(result)} />);
    await expect.poll(() => secondReads[0]?.status).toBe("unauthenticated");

    applySession(SIGNED_IN);
    const snapshot = await firstReads[0]?.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    await expect.poll(() => firstReads[0]?.status).toBe("authenticated");
    await expect.poll(() => secondReads[0]?.status).toBe("authenticated");
    first.cleanup();
    second.cleanup();
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const reads: ZitadelSessionResult[] = [];
    const { cleanup } = render(<Probe onRead={(result) => reads.push(result)} />);

    await expect.poll(() => reads[0]?.status).toBe("authenticated");
    expect(reads[0]?.session).toMatchObject({ userId: "user-1", display: "Bob" });
    cleanup();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const { $$, cleanup } = render(
      <>
        <Name />
        <Name />
        <Name />
      </>,
    );

    await expect
      .poll(() => [...$$("span")].map((span) => span.textContent))
      .toEqual(["Bob", "Bob", "Bob"]);
    cleanup();
  });
});

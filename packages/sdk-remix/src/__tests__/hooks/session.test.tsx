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

function Status(handle: Handle) {
  const session = useSession(handle);
  return () => <span>{session.status}</span>;
}

function Name(handle: Handle) {
  const session = useSession(handle);
  return () => <span>{session.session?.display ?? "…"}</span>;
}

function Probe(handle: Handle<{ onRead: (result: ZitadelSessionResult) => void }>) {
  handle.props.onRead(useSession(handle));
  return () => <span>{"probe"}</span>;
}

describe("useSession()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Status />);

    await expect.poll(() => $("span")?.textContent).toBe("unauthenticated");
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

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Name />);

    await expect.poll(() => $("span")?.textContent).toBe("Bob");
    cleanup();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const reads: ZitadelSessionResult[] = [];
    const first = render(<Probe onRead={(result) => reads.push(result)} />);
    const second = render(<Status />);
    await expect.poll(() => second.$("span")?.textContent).toBe("unauthenticated");

    applySession(SIGNED_IN);
    const snapshot = await reads[0]?.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    await expect.poll(() => second.$("span")?.textContent).toBe("authenticated");
    first.cleanup();
    second.cleanup();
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

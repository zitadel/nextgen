/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import type { Handle } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect } from "vitest";

import { type ZitadelUserResult, useSession, useUser } from "../../components";

const PROJECT_ID = "remix-user";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-2",
  user: { user_id: "user-2", identifier: "ada@example.com", display: "Ada" },
};

function Greeting(handle: Handle) {
  const user = useUser(handle);
  return () => (
    <span>{user.status === "authenticated" ? (user.user?.display ?? "") : user.status}</span>
  );
}

function Probe(handle: Handle<{ onRead: (result: ZitadelUserResult) => void }>) {
  handle.props.onRead(useUser(handle));
  return () => <span>{"probe"}</span>;
}

describe("useUser()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Greeting />);

    await expect.poll(() => $("span")?.textContent).toBe("unauthenticated");
    cleanup();
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Greeting />);

    await expect.poll(() => $("span")?.textContent).toBe("Ada");
    cleanup();
  });

  it("shares one read with useSession in the same page", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    function Both(handle: Handle) {
      const session = useSession(handle);
      const user = useUser(handle);
      return () => <span>{`${session.status}:${user.status}`}</span>;
    }
    const { $, cleanup } = render(<Both />);

    await expect.poll(() => $("span")?.textContent).toBe("authenticated:authenticated");
    cleanup();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const { $$, cleanup } = render(
      <>
        <Greeting />
        <Greeting />
        <Greeting />
      </>,
    );

    await expect
      .poll(() => [...$$("span")].map((span) => span.textContent))
      .toEqual(["Ada", "Ada", "Ada"]);
    cleanup();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const reads: ZitadelUserResult[] = [];
    const first = render(<Probe onRead={(result) => reads.push(result)} />);
    const second = render(<Greeting />);
    await expect.poll(() => second.$("span")?.textContent).toBe("unauthenticated");

    applySession(SIGNED_IN);
    const snapshot = await reads[0]?.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    await expect.poll(() => second.$("span")?.textContent).toBe("Ada");
    first.cleanup();
    second.cleanup();
  });
});

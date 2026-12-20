/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import type { Handle } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect } from "vitest";

import { bindResource } from "../../hooks/bind-resource";
import { useSession, type ZitadelRemixHandle, type ZitadelSessionResult } from "../../components";

const PROJECT_ID = "remix-bind";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

/**
 * The handle of the last component {@link Capture} rendered, kept so a test can call a hook with a
 * handle whose component has already been removed.
 */
let captured: ZitadelRemixHandle | undefined;

/**
 * A component that binds the session store and renders its status.
 *
 * @param handle - The component's handle.
 * @returns The render function.
 */
function Bound(handle: Handle) {
  const bound = bindResource(handle, "useThing", "session");
  return () => <span>{bound.status}</span>;
}

/**
 * A component that binds the session store and hands the result to the test.
 *
 * @param handle - The component's handle, with the callback that receives the result.
 * @returns The render function.
 */
function Probe(handle: Handle<{ onRead: (bound: ZitadelSessionResult) => void }>) {
  handle.props.onRead(bindResource(handle, "useThing", "session"));
  return () => <span>{"probe"}</span>;
}

/**
 * A component that keeps its handle for the test. It reads the handle's signal during setup, as the
 * hooks do, so removing the component aborts that signal.
 *
 * @param handle - The component's handle.
 * @returns The render function.
 */
function Capture(handle: Handle) {
  captured = handle;
  const { signal } = handle;
  return () => <span>{signal.aborted ? "removed" : "capture"}</span>;
}

describe("bindResource()", () => {
  it("shows the store's status after the component is in the DOM", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Bound />);

    await expect.poll(() => $("span")?.textContent).toBe("unauthenticated");
    cleanup();
  });

  it("returns the fields of the bound store's snapshot and refresh, nothing else", () => {
    const reads: ZitadelSessionResult[] = [];
    const { cleanup } = render(<Probe onRead={(result) => reads.push(result)} />);

    expect(Object.keys(reads[0] ?? {}).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
    cleanup();
  });

  it("returns the refresh of the store", () => {
    const reads: ZitadelSessionResult[] = [];
    const { cleanup } = render(<Probe onRead={(result) => reads.push(result)} />);

    expect(typeof reads[0]?.refresh).toBe("function");
    cleanup();
  });

  it("shows a change of the store after a refresh", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Bound />);
    await expect.poll(() => $("span")?.textContent).toBe("unauthenticated");

    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await expect.poll(() => $("span")?.textContent).toBe("authenticated");
    cleanup();
  });

  it("stops reading the store once the component is removed", async () => {
    applySession(null);
    await sessionStore().refresh();
    const reads: ZitadelSessionResult[] = [];
    const { cleanup } = render(<Probe onRead={(result) => reads.push(result)} />);
    await expect.poll(() => reads[0]?.status).toBe("unauthenticated");
    cleanup();

    applySession(SIGNED_IN);
    await sessionStore().refresh();

    expect(reads[0]?.status).toBe("unauthenticated");
  });

  it("never reads the store when its component was removed before the hook ran", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { cleanup } = render(<Capture />);
    cleanup();
    const removed = captured as ZitadelRemixHandle;
    await expect.poll(() => removed.signal.aborted).toBe(true);

    const late = bindResource(removed, "useThing", "session");
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    expect(late.status).toBe("loading");
  });

  it("throws the hook guard when a hook is called without a component", () => {
    expect(() => useSession(undefined as unknown as ZitadelRemixHandle)).toThrow(
      "useSession() must be called in a component's setup",
    );
  });

  it("throws outside a component when the handle is undefined", () => {
    expect(() => {
      bindResource(undefined as unknown as ZitadelRemixHandle, "useThing", "session");
    }).toThrow(/useThing\(\)/);
  });

  it("throws outside a component when the handle is null", () => {
    expect(() => {
      bindResource(null as unknown as ZitadelRemixHandle, "useThing", "session");
    }).toThrow(/useThing\(\)/);
  });
});

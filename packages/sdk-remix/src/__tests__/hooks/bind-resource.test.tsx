/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import type { Handle } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect, vi } from "vitest";

import { bindResource } from "../../hooks/bind-resource";
import type { ZitadelRemixHandle, ZitadelSessionResult } from "../../components";

const PROJECT_ID = "remix-bind";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

/**
 * A component that binds the session store and hands the result to the test.
 *
 * @param handle - The component's handle, with the callback that receives the result.
 * @returns The render function.
 */
function Probe(handle: Handle<{ onRead: (result: ZitadelSessionResult) => void }>) {
  handle.props.onRead(bindResource(handle, "useThing", "session"));
  return () => <span>{"probe"}</span>;
}

/**
 * The handle of the last component {@link Capture} rendered, kept so a test can call a hook with a
 * handle whose component has already been removed.
 */
let captured: ZitadelRemixHandle | undefined;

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
    const reads: ZitadelSessionResult[] = [];
    const { cleanup } = render(<Probe onRead={(result) => reads.push(result)} />);
    await expect.poll(() => reads[0]?.status).toBe("unauthenticated");

    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await expect.poll(() => reads[0]?.status).toBe("authenticated");
    expect(reads[0]?.session?.display).toBe("Bob");
    cleanup();
  });

  it("keeps the answer for a later remount", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const first: ZitadelSessionResult[] = [];
    const firstView = render(<Probe onRead={(result) => first.push(result)} />);
    await expect.poll(() => first[0]?.status).toBe("authenticated");
    firstView.cleanup();
    applySession(null);
    vi.useFakeTimers();
    await vi.advanceTimersByTimeAsync(5000);
    vi.useRealTimers();

    const second: ZitadelSessionResult[] = [];
    const secondView = render(<Probe onRead={(result) => second.push(result)} />);
    await secondView.act(() => {});

    expect(second[0]?.status).toBe("authenticated");
    secondView.cleanup();
  });

  it("throws outside a component", () => {
    expect(() => {
      bindResource(undefined as unknown as ZitadelRemixHandle, "useThing", "session");
    }).toThrow(/useThing\(\)/);
  });

  it("shares a refresh with a component that mounts after another left", async () => {
    applySession(null);
    await sessionStore().refresh();
    const holder = render(<Probe onRead={() => {}} />);
    holder.cleanup();

    const reads: ZitadelSessionResult[] = [];
    const after = render(<Probe onRead={(result) => reads.push(result)} />);
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await expect.poll(() => reads[0]?.status).toBe("authenticated");
    after.cleanup();
  });

  it("shares a refresh with a component that stays after another leaves", async () => {
    applySession(null);
    await sessionStore().refresh();
    const holder = render(<Probe onRead={() => {}} />);
    const reads: ZitadelSessionResult[] = [];
    const late = render(<Probe onRead={(result) => reads.push(result)} />);
    holder.cleanup();
    await expect.poll(() => reads[0]?.status).toBe("unauthenticated");

    applySession(SIGNED_IN);
    await sessionStore().refresh();

    await expect.poll(() => reads[0]?.status).toBe("authenticated");
    late.cleanup();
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
});

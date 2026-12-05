import { it } from "@zitadel/api-mock/vitest-browser";
import { sessionStore } from "@zitadel/sdk-core/session";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { mount, unmount } from "svelte";
import { describe, expect } from "vitest";

import { zitadelSession } from "../../../lib/hooks/session";
import LateSessionHarness from "./LateSessionHarness.svelte";

const PROJECT_ID = "svelte-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

describe("zitadelSession()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const statuses: string[] = [];

    const unsubscribe = zitadelSession().subscribe((value) => {
      statuses.push(value.status);
    });

    await expect.poll(() => statuses.at(-1)).toBe("unauthenticated");
    unsubscribe();
  });

  it("shows the session when it is called after the component mounted", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const host = document.createElement("div");
    document.body.appendChild(host);

    const app = mount(LateSessionHarness, { target: host, props: {} });

    await expect.poll(() => host.textContent).toBe("authenticated");
    unmount(app);
    host.remove();
  });

  it("shows the same status in every component", async () => {
    applySession(null);
    await sessionStore().refresh();
    const seen: string[] = [];
    const first = zitadelSession().subscribe((value) => {
      seen.push(`first:${value.status}`);
    });
    const second = zitadelSession().subscribe((value) => {
      seen.push(`second:${value.status}`);
    });

    await expect.poll(() => seen).toContain("first:unauthenticated");
    await expect.poll(() => seen).toContain("second:unauthenticated");
    first();
    second();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const first = zitadelSession();
    let latest = "";
    const unsubscribe = first.subscribe((value) => {
      latest = value.status;
    });
    const second = zitadelSession();
    let other = "";
    const unsubscribeOther = second.subscribe((value) => {
      other = value.status;
    });
    await expect.poll(() => other).toBe("unauthenticated");

    applySession(SIGNED_IN);
    const snapshot = await first.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(latest).toBe("authenticated");
    await expect.poll(() => other).toBe("authenticated");
    unsubscribe();
    unsubscribeOther();
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const seen: { status: string; display: string | null | undefined }[] = [];

    const unsubscribe = zitadelSession().subscribe((next) => {
      seen.push({ status: next.status, display: next.session?.display });
    });

    await expect.poll(() => seen.at(-1)).toEqual({ status: "authenticated", display: "Bob" });
    unsubscribe();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const seen: string[] = [];
    const first = zitadelSession().subscribe((value) => {
      seen.push(`first:${value.session?.display ?? ""}`);
    });
    const second = zitadelSession().subscribe((value) => {
      seen.push(`second:${value.session?.display ?? ""}`);
    });

    await expect.poll(() => seen).toContain("first:Bob");
    await expect.poll(() => seen).toContain("second:Bob");
    first();
    second();
  });
});

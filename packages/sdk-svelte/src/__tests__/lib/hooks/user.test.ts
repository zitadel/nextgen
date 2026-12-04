import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect } from "vitest";

import { zitadelUser } from "../../../lib/hooks/user";

const PROJECT_ID = "svelte-user";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

describe("zitadelUser()", () => {
  it("renders the signed-out status the mock answers", async () => {
    applySession(null);
    await sessionStore().refresh();
    const statuses: string[] = [];

    const unsubscribe = zitadelUser().subscribe((value) => {
      statuses.push(value.status);
    });

    await expect.poll(() => statuses.at(-1)).toBe("unauthenticated");
    unsubscribe();
  });

  it("shows the same status in every component", async () => {
    applySession(null);
    await sessionStore().refresh();
    const seen: string[] = [];
    const first = zitadelUser().subscribe((value) => {
      seen.push(`first:${value.status}`);
    });
    const second = zitadelUser().subscribe((value) => {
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
    const first = zitadelUser();
    let latest = "";
    const unsubscribe = first.subscribe((value) => {
      latest = value.status;
    });
    const second = zitadelUser();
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

    const unsubscribe = zitadelUser().subscribe((next) => {
      seen.push({ status: next.status, display: next.user?.display });
    });

    await expect.poll(() => seen.at(-1)).toEqual({ status: "authenticated", display: "Bob" });
    unsubscribe();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const seen: string[] = [];
    const first = zitadelUser().subscribe((value) => {
      seen.push(`first:${value.user?.display ?? ""}`);
    });
    const second = zitadelUser().subscribe((value) => {
      seen.push(`second:${value.user?.display ?? ""}`);
    });

    await expect.poll(() => seen).toContain("first:Bob");
    await expect.poll(() => seen).toContain("second:Bob");
    first();
    second();
  });
});

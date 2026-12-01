import { render } from "@qwik.dev/core";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession, clearSession } from "@zitadel/api-mock";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { DefaultUserProbe } from "./user-harness";

async function mount(): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  await render(host, <DefaultUserProbe />);
  return host;
}

beforeEach(() => {
  _resetConfigForTesting();
  _resetSessionStoresForTesting();
  clearSession();
});

afterEach(() => {
  document.body.replaceChildren();
  _resetSessionStoresForTesting();
  _resetConfigForTesting();
  clearSession();
});

describe("useUser()", () => {
  it("reads the project configureZitadel() set up when it is called without options", async () => {
    applySession({ project_id: "proj-1", user_id: "user-1", user: { user_id: "user-1" } });
    configureZitadel({ projectId: "proj-1" });

    const host = await mount();

    await expect.poll(() => host.querySelector("[data-status]")?.textContent).toBe("authenticated");
  });

  it("returns the user fields and refresh", async () => {
    configureZitadel({ projectId: "proj-1" });

    const host = await mount();

    expect(host.querySelector("[data-keys]")?.textContent).toBe(
      "error,isRefreshing,refresh,status,user",
    );
  });
});

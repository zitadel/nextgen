import { render } from "@qwik.dev/core";
import { clearSession } from "@zitadel/api-mock";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { DefaultUserProbe } from "./user-harness";

async function mount(): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.appendChild(host);
  await render(host, <DefaultUserProbe />);
  return host;
}

beforeEach(() => {
  clearSession();
});

afterEach(() => {
  document.body.replaceChildren();
  clearSession();
});

describe("useUser()", () => {
  it("returns the user fields and refresh", async () => {
    const host = await mount();

    expect(host.querySelector("[data-keys]")?.textContent).toBe(
      "error,isRefreshing,refresh,status,user",
    );
  });
});

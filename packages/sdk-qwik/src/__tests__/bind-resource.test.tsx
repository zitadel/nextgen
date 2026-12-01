import { render } from "@qwik.dev/core";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { BindResourceHarness } from "./bind-resource-harness";

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  document.body.replaceChildren();
  _resetSessionStoresForTesting();
});

describe("useBindResource()", () => {
  it("returns the fields of the snapshot of the resource it names and refresh, nothing else", async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);

    await render(host, <BindResourceHarness />);

    expect(host.querySelector("[data-keys]")?.textContent).toBe(
      "error,isRefreshing,refresh,session,status",
    );
  });

  it("renders again with the answer and keeps rendering the same fields", async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);

    await render(host, <BindResourceHarness />);

    await expect
      .poll(() => host.querySelector("[data-status]")?.textContent)
      .toBe("unauthenticated");
    expect(host.querySelector("[data-keys]")?.textContent).toBe(
      "error,isRefreshing,refresh,session,status",
    );
  });
});

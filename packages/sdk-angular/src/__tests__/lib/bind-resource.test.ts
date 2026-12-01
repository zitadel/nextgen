import { EnvironmentInjector, runInInjectionContext } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { _resetSessionStoresForTesting, sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { bindResource } from "../../lib/hooks/bind-resource";

beforeEach(() => {
  _resetSessionStoresForTesting();
});

afterEach(() => {
  _resetSessionStoresForTesting();
});

function bound() {
  return runInInjectionContext(TestBed.inject(EnvironmentInjector), () => {
    return bindResource("injectThing", sessionStore, { projectId: "proj-1" });
  });
}

describe("bindResource()", () => {
  it("returns a signal per field of the bound store's snapshot and refresh, nothing else", () => {
    expect(Object.keys(bound()).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "session",
      "status",
    ]);
  });

  it("returns the refresh of the store it looked up for the options", () => {
    expect(bound().refresh).toBe(sessionStore({ projectId: "proj-1" }).refresh);
  });
});

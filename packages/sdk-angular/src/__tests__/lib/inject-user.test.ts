import { EnvironmentInjector, runInInjectionContext } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { describe, expect, it } from "vitest";

import { injectUser } from "../../public-api";

describe("injectUser()", () => {
  it("returns a signal per user field and refresh", () => {
    const user = runInInjectionContext(TestBed.inject(EnvironmentInjector), () => {
      return injectUser({ projectId: "t1-0" });
    });

    expect(Object.keys(user).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "status",
      "user",
    ]);
  });
});

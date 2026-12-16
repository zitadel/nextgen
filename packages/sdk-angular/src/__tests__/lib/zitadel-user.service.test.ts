import { TestBed } from "@angular/core/testing";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { describe, expect } from "vitest";

import { injectUser, ZitadelUserService } from "../../public-api";

const PROJECT_ID = "angular-user-service";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

describe("ZitadelUserService", () => {
  it("holds the signed-in user once settled() resolves", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const service = TestBed.inject(ZitadelUserService);

    await service.settled();

    expect(service.status()).toBe("authenticated");
    expect(service.user()?.display).toBe("Bob");
    expect(service.error()).toBeNull();
    expect(service.isRefreshing()).toBe(false);
  });

  it("refresh() resolves with the user snapshot and updates the signals", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const service = TestBed.inject(ZitadelUserService);
    applySession(null);

    await expect(service.refresh()).resolves.toMatchObject({
      status: "unauthenticated",
      user: null,
    });
    expect(service.user()).toBeNull();
  });

  it("shares its signals with injectUser() in an environment injection context", () => {
    const service = TestBed.inject(ZitadelUserService);
    const hook = TestBed.runInInjectionContext(() => injectUser());

    expect(hook.user).toBe(service.user);
  });
});

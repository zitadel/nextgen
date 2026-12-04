import { beforeEach, describe, expect, it, vi } from "vitest";

import plugin from "../runtime/plugin";

const configureZitadel = vi.hoisted(() => vi.fn());
const privateReads = vi.hoisted(() => ({ count: 0 }));
const request = vi.hoisted(() => ({ event: undefined as unknown }));
const seeded = vi.hoisted(() => ({ key: "", value: undefined as unknown }));
const publicConfig = vi.hoisted(
  (): Record<string, string> => ({ zitadelProxyPath: "/__nextgen", zitadelProjectId: "proj-1" }),
);

vi.mock("@zitadel/api/config", () => ({ configureZitadel }));

// `defineNuxtPlugin` returns the setup function untouched here, so the test
// calls it the way Nuxt would. The private `zitadel` key counts every read, as
// Nuxt warns (NUXT_E1003) when the browser touches it.
vi.mock("#imports", () => ({
  defineNuxtPlugin: (setup: () => unknown) => setup,
  useRequestEvent: () => request.event,
  useState: (key: string, factory: () => unknown) => {
    seeded.key = key;
    seeded.value = factory();
    return { value: seeded.value };
  },
  useRuntimeConfig: () => ({
    public: publicConfig,
    get zitadel() {
      privateReads.count += 1;
      return { url: "http://zitadel.example" };
    },
  }),
}));

describe("zitadel plugin", () => {
  beforeEach(() => {
    configureZitadel.mockClear();
    privateReads.count = 0;
    request.event = undefined;
    seeded.key = "";
    seeded.value = undefined;
    delete publicConfig.zitadelRelease;
  });

  it("hands the release a build requests to configureZitadel", () => {
    publicConfig.zitadelRelease = "rel_build";

    (plugin as unknown as () => void)();

    expect(configureZitadel).toHaveBeenCalledWith(
      expect.objectContaining({ release: "rel_build" }),
    );
  });

  it("requests nothing for an empty release", () => {
    publicConfig.zitadelRelease = "";

    (plugin as unknown as () => void)();

    expect(configureZitadel.mock.calls[0]?.[0]).toHaveProperty("release", undefined);
  });

  it("does not read the server-only runtime config outside the server", () => {
    (plugin as unknown as () => void)();

    expect(privateReads.count).toBe(0);
    expect(configureZitadel).toHaveBeenCalledWith({
      proxyPath: "/__nextgen",
      projectId: "proj-1",
      url: "http://localhost:8080",
    });
  });

  it("keeps the bearer token out of the state it seeds for the browser", () => {
    request.event = {
      context: {
        zitadelAuth: {
          isAuthenticated: true,
          session: {
            userId: "user-1",
            identifier: "alice@example.com",
            identifierProperty: "email",
            display: "Alice",
            token: "header.payload.signature",
          },
        },
      },
    };

    (plugin as unknown as () => void)();

    expect(seeded.value).toEqual({
      isAuthenticated: true,
      session: {
        userId: "user-1",
        identifier: "alice@example.com",
        identifierProperty: "email",
        display: "Alice",
      },
    });
    expect(JSON.stringify(seeded.value)).not.toContain("header.payload.signature");
  });

  it("seeds the state under the key the useAuth composable reads", () => {
    (plugin as unknown as () => void)();

    expect(seeded.key).toBe("zitadel-auth");
  });
});

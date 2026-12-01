import { afterEach, describe, expect, it } from "vitest";

import {
  _resetSessionStoresForTesting,
  createKeyedResource,
  createResourceStore,
  isBrowser,
  type ResourceSnapshot,
} from "../../hooks/resource-store.js";

type Item = ResourceSnapshot & { value: string | null };

function makeStore() {
  return createResourceStore<Item>({
    initial: { value: null, isRefreshing: false },
    hasAnswer: (snapshot) => snapshot.value !== null,
    read: () => {
      return { value: "answer", isRefreshing: false };
    },
  });
}

afterEach(() => {
  _resetSessionStoresForTesting();
});

describe("createKeyedResource()", () => {
  it("shares a handle across what keyOf ignores, and keys on the resolved project by default", () => {
    const ignoringProxyPath = createKeyedResource({
      server: makeStore(),
      create: () => makeStore(),
      keyOf: (options) => {
        return options.projectId ?? "";
      },
    });
    const byDefault = createKeyedResource({ server: makeStore(), create: () => makeStore() });

    expect(ignoringProxyPath({ projectId: "proj-1", proxyPath: "/a" })).toBe(
      ignoringProxyPath({ projectId: "proj-1", proxyPath: "/b" }),
    );
    expect(byDefault({ projectId: "proj-1", proxyPath: "/a" })).not.toBe(
      byDefault({ projectId: "proj-1", proxyPath: "/b" }),
    );
  });
});

describe("isBrowser()", () => {
  it("is true in a browser page, which defines both window and document", () => {
    expect(isBrowser()).toBe(true);
  });
});

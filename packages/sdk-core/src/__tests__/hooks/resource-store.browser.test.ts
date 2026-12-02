import { afterEach, describe, expect, it, vi } from "vitest";

import { configureZitadel } from "../../config.js";

import {
  createKeyedResource,
  createResourceStore,
  isBrowser,
  listenForSignout,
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

function countingStore(name: string, reads: string[]) {
  return createResourceStore<Item>({
    initial: { value: null, isRefreshing: false },
    hasAnswer: (snapshot) => snapshot.value !== null,
    read: () => {
      reads.push(name);
      return { value: name, isRefreshing: false };
    },
  });
}

function refreshingOnSignout(reads: string[]) {
  return createKeyedResource({
    server: makeStore(),
    create: (options) => countingStore(options.projectId ?? "", reads),
    onSignout: (handle) => {
      void handle.refresh();
    },
  });
}

async function nextTask(): Promise<void> {
  await new Promise((resolve) => {
    setTimeout(resolve, 0);
  });
}

async function unhandledDuring(run: () => void): Promise<unknown[]> {
  const reasons: unknown[] = [];
  const record = (event: PromiseRejectionEvent) => {
    reasons.push(event.reason);
  };
  window.addEventListener("unhandledrejection", record);
  try {
    run();
    await nextTask();
    await nextTask();
  } finally {
    window.removeEventListener("unhandledrejection", record);
  }
  return reasons;
}

afterEach(() => {
  vi.useRealTimers();
});

describe("createKeyedResource()", () => {
  it("keys on the project id, and throws when a later caller names another proxy path", () => {
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const first = keyed({ projectId: "proj-1", proxyPath: "/a" });

    expect(keyed({ projectId: "proj-1", proxyPath: "/a" })).toBe(first);
    expect(() => keyed({ projectId: "proj-1", proxyPath: "/b" })).toThrow(
      'reads through "/a", not "/b"',
    );
  });

  it("shares one handle for proxy paths that differ only by a trailing slash", () => {
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const first = keyed({ projectId: "proj-2", proxyPath: "/__nextgen" });

    expect(keyed({ projectId: "proj-2", proxyPath: "/__nextgen/" })).toBe(first);
  });
});

describe("createKeyedResource() after the last holder leaves", () => {
  it("returns a new handle once the handle's answer is forgotten", async () => {
    vi.useFakeTimers();
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const first = keyed({ projectId: "proj-1" });
    first.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(1000);

    expect(keyed({ projectId: "proj-1" })).not.toBe(first);
  });

  it("keeps the handle while its answer is kept", async () => {
    vi.useFakeTimers();
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const first = keyed({ projectId: "proj-1" });
    first.subscribe(() => {})();
    await vi.advanceTimersByTimeAsync(999);

    expect(keyed({ projectId: "proj-1" })).toBe(first);
  });
});

describe("createKeyedResource() on a revived handle", () => {
  it("hands a handle that a holder registered again back to the lookup, so it stays the shared one", () => {
    vi.useFakeTimers();
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const first = keyed({ projectId: "proj-3" });
    first.subscribe(() => {})();
    vi.advanceTimersByTime(1000);
    first.subscribe(() => {});

    expect(keyed({ projectId: "proj-3" })).toBe(first);
  });

  it("accepts a repeated lookup with the same proxy path that is not a string", () => {
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const proxyPath = 42 as unknown as string;
    keyed({ projectId: "proj-4", proxyPath });

    expect(() => keyed({ projectId: "proj-4", proxyPath })).not.toThrow();
  });
});

describe("createKeyedResource() on a sign-out", () => {
  it("reads a handle that a subscriber holds again", () => {
    const reads: string[] = [];
    const keyed = refreshingOnSignout(reads);
    keyed({ projectId: "held" }).subscribe(() => {});

    document.dispatchEvent(new CustomEvent("zitadel-signout"));

    expect(reads).toEqual(["held", "held"]);
  });

  it("leaves no unhandled rejection when the handler of a held handle rejects", async () => {
    const keyed = createKeyedResource({
      server: makeStore(),
      create: () => makeStore(),
      onSignout: () => {
        return Promise.reject(new Error("sign-out failed"));
      },
    });
    keyed({ projectId: "held" }).subscribe(() => {});

    const reasons = await unhandledDuring(() => {
      document.dispatchEvent(new CustomEvent("zitadel-signout"));
    });

    expect(reasons).toEqual([]);
  });

  it("does not read a handle that nothing holds", () => {
    const reads: string[] = [];
    const keyed = refreshingOnSignout(reads);
    keyed({ projectId: "idle" });

    document.dispatchEvent(new CustomEvent("zitadel-signout"));

    expect(reads).toEqual([]);
  });
});

describe("listenForSignout()", () => {
  it("listens once per page however often it runs", () => {
    let signouts = 0;
    const keyed = createKeyedResource({
      server: makeStore(),
      create: () => makeStore(),
      onSignout: () => {
        signouts++;
      },
    });
    keyed({ projectId: "held" }).subscribe(() => {});
    listenForSignout();
    listenForSignout();

    document.dispatchEvent(new CustomEvent("zitadel-signout"));

    expect(signouts).toBe(1);
  });
});

describe("isBrowser()", () => {
  it("is true in a browser page, which defines both window and document", () => {
    expect(isBrowser()).toBe(true);
  });
});

describe("createKeyedResource() with options the caller changes later", () => {
  it("detects a conflicting path that the caller set on the options it passed earlier", () => {
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const options = { projectId: "proj-5", proxyPath: "/a" };
    keyed(options);

    options.proxyPath = "/b";

    expect(() => keyed({ projectId: "proj-5", proxyPath: "/b" })).toThrow(
      'reads through "/a", not "/b"',
    );
  });
});

describe("createKeyedResource() after configureZitadel()", () => {
  it("compares a handle's path as configured now, so a lookup after configuration shares it", () => {
    const keyed = createKeyedResource({ server: makeStore(), create: () => makeStore() });
    const before = keyed({ projectId: "proj-late" });

    configureZitadel({ proxyPath: "/proxy", projectId: "proj-late" });

    expect(keyed({ projectId: "proj-late" })).toBe(before);
  });
});

import { describe, expect, it, vi } from "vitest";

import { createResourceBinding } from "../../hooks/resource-binding.js";
import type { ZitadelBindableStore } from "../../hooks/resource-binding.js";

interface Item {
  readonly value: string;
}

/**
 * A store that records its listeners, so a test can publish a change to them.
 */
function fakeStore(value: string) {
  const listeners = new Set<() => void>();
  const current: { snapshot: Item } = { snapshot: { value } };
  const refresh = vi.fn(() => Promise.resolve(current.snapshot));
  const store: ZitadelBindableStore<Item> = {
    getSnapshot: () => current.snapshot,
    getServerSnapshot: () => ({ value: "server" }),
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    refresh,
  };
  const publish = (next: string): void => {
    current.snapshot = { value: next };
    for (const listener of listeners) {
      listener();
    }
  };
  return { store, listeners, refresh, publish };
}

describe("createResourceBinding()", () => {
  it("takes its initial snapshot from the store's server snapshot", () => {
    const { store } = fakeStore("live");

    expect(createResourceBinding(store).initial).toEqual({ value: "server" });
  });

  it("delivers each change to the listener, and stops after disconnect", () => {
    const { store, listeners, publish } = fakeStore("live");
    const seen: string[] = [];
    const binding = createResourceBinding(store);

    const disconnect = binding.connect((snapshot) => {
      seen.push(snapshot.value);
    });
    publish("changed");
    disconnect();
    publish("after");

    expect({ seen, left: listeners.size }).toEqual({ seen: ["changed"], left: 0 });
  });

  it("refreshes the store it is bound to", async () => {
    const { store, refresh } = fakeStore("live");

    await createResourceBinding(store).refresh();

    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("reports the store's current snapshot", () => {
    const { store } = fakeStore("now");

    expect(createResourceBinding(store).snapshot()).toEqual({ value: "now" });
  });
});

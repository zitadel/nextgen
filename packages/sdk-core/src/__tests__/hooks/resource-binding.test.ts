import { describe, expect, it, vi } from "vitest";

import { createResourceBinding } from "../../hooks/resource-binding.js";
import type { BindableStore } from "../../hooks/resource-store.js";

interface Item {
  readonly value: string;
}

/**
 * A store that records its listeners, so a test can publish a change to them.
 */
function fakeStore(value: string) {
  const listeners = new Set<() => void>();
  const snapshot: Item = { value };
  const refresh = vi.fn(() => Promise.resolve(snapshot));
  const store: BindableStore<Item> = {
    getSnapshot: () => snapshot,
    getServerSnapshot: () => ({ value: "server" }),
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    refresh,
  };
  return { store, listeners, refresh };
}

describe("createResourceBinding()", () => {
  it("takes its initial snapshot from the store's server snapshot", () => {
    const { store } = fakeStore("live");
    const binding = createResourceBinding(() => store, {});

    expect(binding.initial).toEqual({ value: "server" });
  });

  it("looks the store up when it connects, not when it is created", () => {
    const { store } = fakeStore("live");
    const lookup = vi.fn(() => store);
    const binding = createResourceBinding(lookup, {});
    const calledAtCreation = lookup.mock.calls.length;

    binding.connect(() => {});

    expect({ atCreation: calledAtCreation, afterConnect: lookup.mock.calls.length }).toEqual({
      atCreation: 1,
      afterConnect: 2,
    });
  });

  it("delivers each change of the connected store, and stops after disconnect", () => {
    const { store, listeners } = fakeStore("live");
    const binding = createResourceBinding(() => store, {});
    const seen: string[] = [];

    const disconnect = binding.connect((snapshot) => {
      seen.push(snapshot.value);
    });
    for (const listener of listeners) {
      listener();
    }
    disconnect();
    for (const listener of listeners) {
      listener();
    }

    expect({ seen, left: listeners.size }).toEqual({ seen: ["live"], left: 0 });
  });

  it("refreshes the connected store, and looks up again once disconnected", async () => {
    const connected = fakeStore("connected");
    const other = fakeStore("other");
    const lookup = vi.fn(() => (lookup.mock.calls.length <= 2 ? connected.store : other.store));
    const binding = createResourceBinding(lookup, {});
    const disconnect = binding.connect(() => {});

    await binding.refresh();
    disconnect();
    await binding.refresh();

    expect({
      connected: connected.refresh.mock.calls.length,
      other: other.refresh.mock.calls.length,
    }).toEqual({ connected: 1, other: 1 });
  });

  it("reports the snapshot of the store the options resolve to now", () => {
    const { store } = fakeStore("now");
    const binding = createResourceBinding(() => store, {});

    expect(binding.snapshot()).toEqual({ value: "now" });
  });
});

import { describe, expect, it } from "vitest";

import { createResourceBinding } from "../../hooks/resource-binding.js";
import type { ZitadelBindableStore } from "../../hooks/resource-binding.js";

interface Item {
  readonly value: string;
}

/**
 * A minimal store: it keeps its listeners, counts its refreshes, and publishes a change on demand.
 */
class ListStore implements ZitadelBindableStore<Item> {
  /**
   * The listeners subscribed now.
   */
  readonly listeners = new Set<() => void>();

  /**
   * How many times `refresh()` has run.
   */
  refreshes = 0;

  /**
   * The current snapshot.
   */
  private snapshot: Item;

  /**
   * @param value - The value of the first snapshot.
   */
  constructor(value: string) {
    this.snapshot = { value };
  }

  /**
   * @returns The current snapshot.
   */
  getSnapshot = (): Item => {
    return this.snapshot;
  };

  /**
   * @returns The snapshot a server renders.
   */
  getServerSnapshot = (): Item => {
    return { value: "server" };
  };

  /**
   * @param listener - Called after each change.
   * @returns The function that removes the listener.
   */
  subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  /**
   * @returns The current snapshot, after counting the refresh.
   */
  refresh = (): Promise<Item> => {
    this.refreshes += 1;
    return Promise.resolve(this.snapshot);
  };

  /**
   * Replaces the snapshot and tells every listener.
   *
   * @param next - The value of the new snapshot.
   */
  publish(next: string): void {
    this.snapshot = { value: next };
    for (const listener of this.listeners) {
      listener();
    }
  }
}

describe("createResourceBinding()", () => {
  it("takes its initial snapshot from the store's server snapshot", () => {
    const store = new ListStore("live");

    expect(createResourceBinding(store).initial).toEqual({ value: "server" });
  });

  it("delivers each change to the listener, and stops after disconnect", () => {
    const store = new ListStore("live");
    const seen: string[] = [];
    const binding = createResourceBinding(store);

    const disconnect = binding.connect((snapshot) => {
      seen.push(snapshot.value);
    });
    store.publish("changed");
    disconnect();
    store.publish("after");

    expect({ seen, left: store.listeners.size }).toEqual({ seen: ["changed"], left: 0 });
  });

  it("refreshes the store it is bound to", async () => {
    const store = new ListStore("live");

    await createResourceBinding(store).refresh();

    expect(store.refreshes).toBe(1);
  });

  it("reports the store's current snapshot", () => {
    const store = new ListStore("now");

    expect(createResourceBinding(store).snapshot()).toEqual({ value: "now" });
  });
});

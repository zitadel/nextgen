import { describe, expect, it } from "vitest";

import { createResourceBinding } from "../../hooks/resource-binding.js";
import type { ZitadelBindableStore, ZitadelHookLifecycle } from "../../hooks/resource-binding.js";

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

/**
 * A framework lifecycle that keeps the callbacks a binding registers, so a test runs them itself.
 */
class TestLifecycle implements ZitadelHookLifecycle {
  /**
   * The callbacks to run once the component is mounted.
   */
  readonly mounts: (() => void)[] = [];

  /**
   * The callbacks to run when the component goes.
   */
  readonly disposals: (() => void)[] = [];

  /**
   * Whether the component is already mounted.
   */
  readonly mounted: boolean;

  /**
   * @param mounted - Whether the component is already mounted.
   */
  constructor(mounted: boolean) {
    this.mounted = mounted;
  }

  /**
   * @param start - Kept until the test mounts the component.
   */
  afterMount = (start: () => void): void => {
    this.mounts.push(start);
  };

  /**
   * @param stop - Kept until the test disposes of the component.
   */
  onDispose = (stop: () => void): void => {
    this.disposals.push(stop);
  };

  /**
   * Runs every callback kept for the mount.
   */
  mount(): void {
    for (const start of this.mounts) {
      start();
    }
  }

  /**
   * Runs every callback kept for the disposal.
   */
  dispose(): void {
    for (const stop of this.disposals) {
      stop();
    }
  }
}

describe("createResourceBinding()", () => {
  it("shows the server snapshot first before the component mounts", () => {
    const store = new ListStore("live");

    expect(createResourceBinding(store).first(new TestLifecycle(false))).toEqual({
      value: "server",
    });
  });

  it("shows the store's answer first once the component has mounted", () => {
    const store = new ListStore("live");

    expect(createResourceBinding(store).first(new TestLifecycle(true))).toEqual({
      value: "live",
    });
  });

  it("delivers nothing before the component mounts, and the answer once it does", () => {
    const store = new ListStore("live");
    const lifecycle = new TestLifecycle(false);
    const seen: string[] = [];
    createResourceBinding(store).attach(lifecycle, (snapshot) => {
      seen.push(snapshot.value);
    });
    const before = [...seen];

    lifecycle.mount();

    expect({ before, after: seen }).toEqual({ before: [], after: ["live"] });
  });

  it("delivers the answer at once when the component has already mounted", () => {
    const store = new ListStore("live");
    const seen: string[] = [];

    createResourceBinding(store).attach(new TestLifecycle(true), (snapshot) => {
      seen.push(snapshot.value);
    });

    expect(seen).toEqual(["live"]);
  });

  it("stops delivering once the component is disposed", () => {
    const store = new ListStore("live");
    const lifecycle = new TestLifecycle(true);
    const seen: string[] = [];
    createResourceBinding(store).attach(lifecycle, (snapshot) => {
      seen.push(snapshot.value);
    });

    lifecycle.dispose();
    store.publish("after");

    expect({ seen, left: store.listeners.size }).toEqual({ seen: ["live"], left: 0 });
  });

  it("connects nothing when the component is disposed before it mounts", () => {
    const store = new ListStore("live");
    const lifecycle = new TestLifecycle(false);
    createResourceBinding(store).attach(lifecycle, () => {
      return;
    });

    lifecycle.dispose();
    lifecycle.mount();

    expect(store.listeners.size).toBe(0);
  });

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

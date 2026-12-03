import {
  sessionStore,
  type ZitadelSessionSnapshot,
  type ZitadelUserSnapshot,
} from "./session-store.js";
import { userStore } from "./user-store.js";

/**
 * A store a binding reads: a snapshot, a server snapshot for hydration, subscriptions and a refresh.
 *
 * @typeParam S - The snapshot of the resource.
 * @internal
 */
export interface ZitadelBindableStore<S> {
  /**
   * Returns the current snapshot. It returns the same object until the snapshot changes.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   *
   * @param listener - Called after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again and resolves with the newest snapshot. It never rejects.
   */
  refresh: () => Promise<S>;
}

/**
 * The part of every resource hook's result that reads the resource again. Every framework returns
 * it as it is, beside the snapshot's fields.
 *
 * @typeParam S - The snapshot of the resource, such as {@link ZitadelSessionSnapshot}.
 */
export interface ZitadelResourceRefresh<S> {
  /**
   * Reads the resource again and updates every component that uses the hook.
   *
   * Call it after your code changes the session, for example from a sign-out handler, to update
   * every component that uses the hook without a page load. It resolves with the snapshot of the
   * newest read, which can be a read that started after this call, and it never rejects. A failed
   * read resolves with a snapshot whose `error` is set, and the earlier answer stays visible.
   *
   * @returns The snapshot of the newest read.
   */
  readonly refresh: () => Promise<S>;
}

/**
 * What a resource hook returns, before a framework wraps its fields: the snapshot, and a way to read
 * it again.
 *
 * React, Solid, Svelte and Qwik return this shape as it is. Vue and Angular wrap each snapshot field
 * in a ref or a signal and keep {@link ZitadelResourceRefresh} as it is.
 *
 * @typeParam S - The snapshot of the resource, such as {@link ZitadelSessionSnapshot}.
 */
export type ZitadelResourceResult<S> = S & ZitadelResourceRefresh<S>;

/**
 * The resources a hook can bind, by name, and the snapshot of each.
 *
 * @internal
 */
export interface ZitadelResourceSnapshots {
  /**
   * The page's session.
   */
  session: ZitadelSessionSnapshot;
  /**
   * The user view of the page's session.
   */
  user: ZitadelUserSnapshot;
}

/**
 * The name of a resource a hook can bind.
 *
 * @internal
 */
export type ZitadelResourceKind = keyof ZitadelResourceSnapshots;

/**
 * The store of each resource. A framework that can pass only serializable values, as Qwik's QRLs
 * can, names a resource by kind and looks its store up here.
 */
const STORES: {
  [K in ZitadelResourceKind]: () => ZitadelBindableStore<ZitadelResourceSnapshots[K]>;
} = {
  session: sessionStore,
  user: userStore,
};

/**
 * Returns the store of a resource. Every hook binds its store through this table, so a new resource
 * is one entry here and one hook per framework.
 *
 * @param kind - The resource, such as `session`.
 * @returns The resource's store.
 *
 * @internal
 */
export function resourceStore<K extends ZitadelResourceKind>(
  kind: K,
): ZitadelBindableStore<ZitadelResourceSnapshots[K]> {
  return STORES[kind]();
}

/**
 * One subscription of a framework binding to its store, started and stopped by the framework's
 * lifecycle.
 *
 * It is the one place that decides what a subscription does: starting it subscribes and delivers
 * the current snapshot at once, starting it again does nothing, and once stopped it never starts,
 * so a lifecycle callback that runs after the component is gone connects nothing.
 *
 * @internal
 */
export interface ZitadelResourceConnection {
  /**
   * Subscribes to the store and delivers its current snapshot. It does nothing when the connection
   * already runs or has been stopped.
   */
  start(): void;
  /**
   * Unsubscribes, if the connection runs, and keeps it from starting later.
   */
  stop(): void;
}

/**
 * The lifecycle every framework binding shares, so each binding is only glue around it.
 *
 * A framework binding asks it for the first value to render, opens one connection per component
 * and starts and stops it with the framework's lifecycle, builds one reactive field per entry of
 * `fields`, and returns `result` of the snapshot. A store has one answer for the page, so there is
 * nothing to look up.
 *
 * @typeParam S - The snapshot of the resource.
 * @internal
 */
export interface ZitadelResourceBinding<S extends object> {
  /**
   * The snapshot a server renders and a hydration starts from.
   */
  readonly initial: S;
  /**
   * The fields of the snapshot, the ones a framework makes reactive one by one.
   */
  readonly fields: readonly (keyof S)[];
  /**
   * Returns the store's current snapshot.
   *
   * @returns The current snapshot.
   */
  snapshot(): S;
  /**
   * Returns the value a binding shows before its connection delivers one. Inside a component it is
   * the server's snapshot, so a hydrating render matches the server's markup, and the store's answer
   * follows once the component is mounted. Outside a component nothing hydrates, so it is the
   * store's current answer.
   *
   * @param insideComponent - Whether the binding is made inside a component.
   * @returns The snapshot to show first.
   */
  first(insideComponent: boolean): S;
  /**
   * Subscribes the listener to the store's changes and returns the function that unsubscribes. The
   * listener is not called on connect; call it yourself for the current snapshot.
   *
   * @param listener - Called with the snapshot after each change.
   * @returns The function that disconnects.
   */
  connect(listener: (snapshot: S) => void): () => void;
  /**
   * Opens a connection that delivers every snapshot to `update`, once the framework starts it.
   *
   * @param update - Called with the current snapshot on start, and with each change after.
   * @returns The connection, not yet started.
   */
  open(update: (snapshot: S) => void): ZitadelResourceConnection;
  /**
   * Returns what the hook hands to the app for a snapshot: the snapshot and `refresh`.
   *
   * @param snapshot - The snapshot to show.
   * @returns The snapshot with `refresh`.
   */
  result(snapshot: S): ZitadelResourceResult<S>;
  /**
   * Reads the resource again and resolves with the newest snapshot.
   *
   * @returns The snapshot of the newest read.
   */
  refresh(): Promise<S>;
}

/**
 * Creates the binding of one store.
 *
 * @param store - The store, such as `sessionStore()`.
 * @returns The binding.
 * @internal
 */
export function createResourceBinding<S extends object>(
  store: ZitadelBindableStore<S>,
): ZitadelResourceBinding<S> {
  const initial = store.getServerSnapshot();
  const snapshot = (): S => store.getSnapshot();
  const refresh = (): Promise<S> => store.refresh();
  const connect = (listener: (snapshot: S) => void): (() => void) => {
    return store.subscribe(() => {
      listener(store.getSnapshot());
    });
  };
  return {
    initial,
    fields: Object.keys(initial) as (keyof S)[],
    snapshot,
    first: (insideComponent) => {
      return insideComponent ? initial : snapshot();
    },
    connect,
    open: (update) => {
      const link: { disconnect?: () => void; stopped: boolean } = { stopped: false };
      return {
        start: () => {
          if (link.stopped || link.disconnect) {
            return;
          }
          link.disconnect = connect(update);
          update(snapshot());
        },
        stop: () => {
          link.stopped = true;
          link.disconnect?.();
          link.disconnect = undefined;
        },
      };
    },
    result: (current) => {
      return { ...current, refresh };
    },
    refresh,
  };
}

import type { ReactiveController, ReactiveControllerHost } from "lit";

/**
 * What {@link ConnectedWork.run} settles with: the work's value while it is still the answer the
 * host is waiting for, or a marker that the answer is stale and must be dropped.
 */
export type WorkOutcome<T> =
  | { readonly current: true; readonly value: T }
  | { readonly current: false };

const STALE: WorkOutcome<never> = { current: false };

/**
 * Ties a widget's requests and navigations to the time it is on the page.
 *
 * Lit's `@lit/task` aborts a run only when its arguments change, not when the host leaves the
 * page, so a removed widget would still act on answers to requests it started before. This
 * controller holds one `AbortController` per connected lifetime: it is aborted when the host
 * disconnects and replaced when it connects again. Work started through {@link run} receives that
 * signal, optionally combined with a per-key signal so a newer run of the same kind aborts the
 * older one, and its outcome says whether the answer is still current. A host drops a stale
 * answer without touching its state, firing events or navigating.
 *
 * A host moved in the DOM disconnects and connects again, which aborts what was in flight. The
 * `onResume` callback runs on that reconnect so the host can redo the interrupted work.
 */
export class ConnectedWork implements ReactiveController {
  private readonly host: ReactiveControllerHost & HTMLElement;

  private readonly onResume: (() => void) | undefined;

  private lifetime = new AbortController();

  private readonly latest = new Map<string, AbortController>();

  // The per-key controllers of parked runs, so a host can tell a parked run of a key in flight.
  private readonly parked = new WeakSet<AbortController>();

  private pending = 0;

  private interrupted = false;

  // Resolved while the host is connected; a disconnect replaces it with one the next connect
  // resolves, which is what a parked answer waits on.
  private connected: Promise<void> = Promise.resolve();

  private reconnect: () => void = () => {};

  /**
   * Registers the controller with its host.
   *
   * @param host - The element whose connected lifetime bounds the work.
   * @param onResume - Runs when the host connects again after a disconnect aborted work in flight.
   */
  constructor(host: ReactiveControllerHost & HTMLElement, onResume?: () => void) {
    this.host = host;
    this.onResume = onResume;
    host.addController(this);
  }

  /**
   * The signal of the current connected lifetime, aborted once the host disconnects.
   *
   * @returns The lifetime signal.
   */
  get signal(): AbortSignal {
    return this.lifetime.signal;
  }

  /**
   * Starts a new lifetime when the host connects again, and asks the host to redo what the
   * disconnect interrupted.
   *
   * @returns Nothing.
   */
  hostConnected(): void {
    if (this.lifetime.signal.aborted) {
      this.lifetime = new AbortController();
    }
    this.reconnect();
    if (this.interrupted) {
      this.interrupted = false;
      this.onResume?.();
    }
  }

  /**
   * Aborts every request of the ending lifetime, and parks the answers of parked runs until the
   * host connects again.
   *
   * @returns Nothing.
   */
  hostDisconnected(): void {
    if (this.pending > 0) {
      this.interrupted = true;
    }
    // `latest` is kept across the disconnect: a parked run of a key must still lose to a newer run
    // of it, and a lifetime-bound run's entry goes once its run settles.
    this.lifetime.abort();
    this.connected = new Promise((resolve) => {
      this.reconnect = resolve;
    });
  }

  /**
   * Runs one asynchronous step bound to the host's lifetime.
   *
   * The step receives a signal that aborts when the host disconnects and, with a `key`, when a
   * newer run of the same key starts. A step that rejects because that signal aborted settles as
   * stale instead of rejecting, so an aborted request never reaches the host's error handling.
   *
   * @param work - The step to run; it should pass the signal to every request it makes.
   * @param key - Names the kind of work, so the newest run of the kind wins.
   * @returns The step's value while it is current, or a stale outcome to drop.
   * @throws {unknown} What the step rejected with, when its signal did not abort.
   */
  async run<T>(work: (signal: AbortSignal) => Promise<T>, key?: string): Promise<WorkOutcome<T>> {
    const lifetime = this.lifetime.signal;
    let signal = lifetime;
    let own: AbortController | undefined;
    if (key !== undefined) {
      this.latest.get(key)?.abort();
      own = new AbortController();
      this.latest.set(key, own);
      signal = AbortSignal.any([lifetime, own.signal]);
    }
    if (signal.aborted) {
      if (lifetime.aborted) {
        this.interrupted = true;
      }
      return STALE;
    }
    this.pending += 1;
    try {
      const value = await work(signal);
      return signal.aborted ? STALE : { current: true, value };
    } catch (error) {
      if (signal.aborted) {
        return STALE;
      }
      throw error;
    } finally {
      this.pending -= 1;
      if (key !== undefined && this.latest.get(key) === own) {
        this.latest.delete(key);
      }
    }
  }

  /**
   * Runs one asynchronous step that a move in the DOM must not abort, such as a request the server
   * may already have acted on and that cannot be sent twice.
   *
   * The step's signal aborts only when a newer run of the same `key` starts, never when the host
   * disconnects, so the request reaches its answer. An answer that arrives while the host is off
   * the page is parked until the host connects again, and then handed back as current in the new
   * lifetime; for a host that never comes back the returned promise never settles, so a removed
   * widget never acts on it. A parked run is not interrupted work: the host's `onResume` does not
   * run for it.
   *
   * @param work - The step to run; it should pass the signal to every request it makes.
   * @param key - Names the kind of work, so the newest run of the kind wins.
   * @returns The step's value once the host is on the page, or a stale outcome when a newer run of
   *   the key superseded it.
   * @throws {unknown} What the step rejected with, once the host is on the page, when a newer run
   *   did not supersede it.
   */
  async runParked<T>(
    work: (signal: AbortSignal) => Promise<T>,
    key?: string,
  ): Promise<WorkOutcome<T>> {
    const own = new AbortController();
    this.parked.add(own);
    if (key !== undefined) {
      this.latest.get(key)?.abort();
      this.latest.set(key, own);
    }
    try {
      let settled:
        | { readonly failed: false; readonly value: T }
        | { readonly failed: true; readonly error: unknown };
      try {
        settled = { failed: false, value: await work(own.signal) };
      } catch (error) {
        settled = { failed: true, error };
      }
      await this.whenConnected(own.signal);
      if (own.signal.aborted) {
        return STALE;
      }
      if (settled.failed) {
        throw settled.error;
      }
      return { current: true, value: settled.value };
    } finally {
      if (key !== undefined && this.latest.get(key) === own) {
        this.latest.delete(key);
      }
    }
  }

  /**
   * Whether a parked run of `key` is in flight and still the newest run of it. A host that would
   * redo work of that kind after a move waits for the parked answer instead, since starting a newer
   * run of the key would supersede it.
   *
   * @param key - The kind of work, as passed to {@link runParked}.
   * @returns Whether the newest run of `key` is a parked one that has not handed its answer back.
   */
  hasParked(key: string): boolean {
    const newest = this.latest.get(key);
    return newest !== undefined && this.parked.has(newest);
  }

  /**
   * Settles once the host is on the page: at once while it is connected, after the next connect
   * while it is not, and never for a host that stays removed. Parked work awaits it before it
   * starts a write, so a widget that left the page sends nothing new, while a write already sent
   * survives a move.
   *
   * @param signal - Ends the wait when it aborts, such as when a newer run of the kind superseded
   *   the waiting one.
   * @returns Once the host is connected, or the signal aborted.
   */
  async whenConnected(signal?: AbortSignal): Promise<void> {
    const aborted = new Promise<void>((resolve) => {
      signal?.addEventListener("abort", () => resolve(), { once: true });
    });
    while (this.lifetime.signal.aborted && !signal?.aborted) {
      await Promise.race([this.connected, aborted]);
    }
  }

  /**
   * Starts a write only while the host is on the page. It waits until the host is connected and
   * checks the connection again in the same step as the send, because a removal can land between
   * a wait and its continuation. A host that stays removed never sends; a write already sent
   * survives a later move.
   *
   * @param send - Starts the write; it runs synchronously right after the connection check.
   * @param signal - Ends the wait when it aborts.
   * @returns What `send` returned.
   * @throws {unknown} The signal's reason when it aborts before the host is back.
   */
  async sendWhenConnected<T>(send: () => T, signal?: AbortSignal): Promise<T> {
    while (!this.host.isConnected || this.lifetime.signal.aborted) {
      await this.whenConnected(signal);
      signal?.throwIfAborted();
    }
    return send();
  }

  /**
   * Navigates only while the host is on the page and its lifetime has not ended.
   *
   * @param go - Performs the navigation.
   * @returns Whether `go` ran.
   */
  navigate(go: () => void): boolean {
    if (!this.host.isConnected || this.lifetime.signal.aborted) {
      return false;
    }
    go();
    return true;
  }
}

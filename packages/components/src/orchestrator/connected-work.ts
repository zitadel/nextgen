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

  private pending = 0;

  private interrupted = false;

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
    if (this.interrupted) {
      this.interrupted = false;
      this.onResume?.();
    }
  }

  /**
   * Aborts every request of the ending lifetime.
   *
   * @returns Nothing.
   */
  hostDisconnected(): void {
    if (this.pending > 0) {
      this.interrupted = true;
    }
    this.lifetime.abort();
    this.latest.clear();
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

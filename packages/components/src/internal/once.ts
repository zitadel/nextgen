/**
 * Wraps `action` so that only one run of it is in flight: a call made while a run is in flight gets
 * that run's promise, and the first call after it has settled starts a new run.
 *
 * @typeParam T - What a run resolves with.
 * @param action - Starts one run.
 * @returns The wrapped action.
 */
export function once<T>(action: () => Promise<T>): () => Promise<T> {
  let running: Promise<T> | undefined;
  return () => {
    running ??= action().finally(() => {
      running = undefined;
    });
    return running;
  };
}

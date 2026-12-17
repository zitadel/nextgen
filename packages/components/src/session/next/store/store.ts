/**
 * What a store knows right now.
 *
 * @typeParam T - The data the store holds.
 */
export type Snapshot<T> = {
  /**
   * The last answer, or `null` before the first one.
   */
  readonly data: T | null;
  /**
   * What the last read failed with, or `null`.
   */
  readonly error: unknown;
  /**
   * Whether a read is running.
   */
  readonly loading: boolean;
};

/**
 * Data that is read from somewhere and can be changed by an action.
 *
 * @typeParam T - The data the store holds.
 * @typeParam O - What a caller can say about a change.
 */
export interface Store<T, O = object> {
  /**
   * @returns The current snapshot.
   */
  get(): Snapshot<T>;
  /**
   * @param listener - Called now, and after each change.
   * @returns The function that stops listening.
   */
  subscribe(listener: (snapshot: Snapshot<T>) => void): () => void;
  /**
   * Reads the data again. It never rejects: a failure is in the snapshot.
   */
  refresh(): Promise<void>;
  /**
   * Runs an action that changes the data on the server, then reads the data again.
   *
   * @param action - The change.
   * @param options - What to do about the change.
   * @returns What the action returned.
   * @throws What the action threw. Nothing is read then.
   */
  mutate<R>(action: () => Promise<R>, options?: O): Promise<R>;
}

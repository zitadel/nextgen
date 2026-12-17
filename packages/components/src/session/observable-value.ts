/**
 * A value that tells its subscribers when it is replaced.
 *
 * @typeParam T - The type of the value. Values are replaced, never changed in place.
 */
export class ObservableValue<T> {
  private readonly listeners = new Set<(value: T) => void>();

  private readonly equals: (left: T, right: T) => boolean;

  private held: T;

  /**
   * @param initial - The value held until the first {@link ObservableValue.set}.
   * @param equals - Whether two values are the same, in which case nobody is told.
   */
  constructor(initial: T, equals: (left: T, right: T) => boolean) {
    this.held = initial;
    this.equals = equals;
  }

  /**
   * The value held now. It is the same object until it is replaced.
   */
  get value(): T {
    return this.held;
  }

  /**
   * Replaces the value and tells the subscribers. A subscriber that throws does not stop the others.
   *
   * @param value - The new value.
   */
  set(value: T): void {
    if (this.equals(this.held, value)) {
      return;
    }
    this.held = Object.freeze(value);
    for (const listener of [...this.listeners]) {
      try {
        listener(this.held);
      } catch (error) {
        console.error("[zitadel] a session subscriber threw:", error);
      }
    }
  }

  /**
   * Calls `listener` after each replacement.
   *
   * @param listener - Called with the new value.
   * @returns The function that stops listening.
   */
  subscribe(listener: (value: T) => void): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }
}

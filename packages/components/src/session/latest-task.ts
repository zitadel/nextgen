/**
 * One task that was started, and the promise of the moment no task is running any more.
 */
interface Run {
  readonly idle: Promise<void>;
  readonly finish: () => void;
  readonly running: boolean;
}

/**
 * Makes a promise and the function that resolves it.
 *
 * @returns The promise and its resolver.
 */
function deferred(): { readonly promise: Promise<void>; readonly resolve: () => void } {
  const settle: (() => void)[] = [];
  const promise = new Promise<void>((resolve) => {
    settle.push(resolve);
  });
  return {
    promise,
    resolve: () => {
      settle.forEach((resolve) => {
        resolve();
      });
    },
  };
}

/**
 * Runs tasks of which only the newest counts. Starting a task, or calling
 * {@link LatestTask.cancel}, makes every earlier task stale, and a stale task must not apply its
 * result. Everybody who waits is released by the newest task, so nobody waits for a stale one.
 */
export class LatestTask {
  private run: Run | null = null;

  /**
   * Identifies the newest task. It is a different object after every start and every cancel.
   */
  get marker(): object | null {
    return this.run;
  }

  /**
   * Whether a task is running.
   */
  get running(): boolean {
    return this.run?.running ?? false;
  }

  /**
   * Resolves once no task is running.
   *
   * @returns A promise that never rejects.
   */
  idle(): Promise<void> {
    return this.run?.idle ?? Promise.resolve();
  }

  /**
   * Starts a task and makes it the newest one.
   *
   * @param task - The work. It calls `isLatest` before it applies anything, and handles its own errors.
   * @returns A promise that resolves once no task is running.
   */
  start(task: (isLatest: () => boolean) => Promise<void>): Promise<void> {
    const previous = this.run;
    const { promise, resolve } = previous?.running
      ? { promise: previous.idle, resolve: previous.finish }
      : deferred();
    const run: Run = {
      idle: promise,
      finish: resolve,
      running: true,
    };
    this.run = run;
    void task(() => this.run === run).finally(() => {
      if (this.run === run) {
        this.run = { ...run, running: false };
        resolve();
      }
    });
    return promise;
  }

  /**
   * Makes the running task stale and releases everybody who waits for it.
   */
  cancel(): void {
    const previous = this.run;
    this.run = {
      idle: Promise.resolve(),
      finish: () => {},
      running: false,
    };
    previous?.finish();
  }
}

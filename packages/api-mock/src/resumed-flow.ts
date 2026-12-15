/**
 * Module-level switch for the state a resumed flow comes back in.
 *
 * A host that server-renders `resume-flow-id` reads the flow before anything on the page has
 * attached its listeners, and a flow that finished already answers that read with its terminal
 * step. `applyTerminalResume()` is how a test reaches that case: every read of a flow answers with
 * the `done` step and its handoff token, as the server would for a sign-in that completed, until
 * the flag is cleared.
 *
 * `clearTerminalResume()` (and `reset()`) go back to the default, where a read answers with the
 * step the flow actually sits on.
 */
let terminal = false;

/**
 * Makes every read of a flow answer with its terminal step, as the server does for a sign-in that
 * already completed.
 */
export function applyTerminalResume(): void {
  terminal = true;
}

/**
 * Goes back to the default, where a read answers with the step the flow actually sits on.
 */
export function clearTerminalResume(): void {
  terminal = false;
}

/**
 * Whether a read of a flow answers with its terminal step.
 */
export function resumesTerminal(): boolean {
  return terminal;
}

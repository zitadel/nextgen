/**
 * Console copy the suites assert on, retyped rather than imported: this
 * project does not compile console source. It imports nothing, so it stays
 * that cheap to depend on.
 */

/**
 * The title of any of the console's error states: the error boundary's
 * "No access", "Not found", "Request failed" and "Something went wrong",
 * "Console API not authorized" for a session the server did not accept, and
 * "Page not found". For asserting that no error state rendered at all: a
 * state left off it — "Console API not authorized" once was — lets a refused
 * request pass as a loaded screen.
 */
export const ERROR_STATE_TITLE =
  /^(?:No access|Not found|Request failed|Something went wrong|Console API not authorized|Page not found)$/;

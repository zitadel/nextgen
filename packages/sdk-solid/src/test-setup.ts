/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * Specs get the mock sign-in API from the `it` fixture of `@zitadel/api-mock/vitest-browser`, so a
 * mounted widget talks to the same handlers the components suite and Storybook use rather than a
 * network that is not there. It unmounts what a spec rendered, so a component cannot survive into
 * the next spec.
 */
import { cleanup, configure } from "@solidjs/testing-library";
import { afterEach } from "vitest";

/**
 * A widget loads its template engine and locale on its first render, which on a cold run has taken
 * seconds, so `waitFor` and `findBy…` allow 30 s, as `expect.poll` does in `vitest.config.ts`.
 */
configure({ asyncUtilTimeout: 30_000 });

afterEach(() => {
  cleanup();
});

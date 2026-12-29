/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * Specs get the mock sign-in API from the `it` fixture of `@zitadel/api-mock/vitest-browser`, so a
 * mounted widget talks to the same handlers the components suite and Storybook use rather than a
 * network that is not there. It unmounts what a spec rendered, so a component cannot survive into
 * the next spec.
 */
import { cleanup } from "@solidjs/testing-library";
import { afterEach } from "vitest";

afterEach(() => {
  cleanup();
});

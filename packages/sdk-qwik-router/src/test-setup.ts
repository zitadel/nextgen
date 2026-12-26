/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * Specs get the mock sign-in API from the `it` fixture of `@zitadel/api-mock/vitest-browser`, so a
 * mounted widget talks to the same handlers the components suite and Storybook use rather than a
 * network that is not there. It also clears the document, so a widget cannot survive into the next
 * spec. This package mounts without a testing library, so the teardown empties the body itself
 * instead of calling a framework's `cleanup`.
 */
import { afterEach } from "vitest";

afterEach(() => {
  document.body.innerHTML = "";
});

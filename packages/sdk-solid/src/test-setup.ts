/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * It serves the mock Flow API, so a mounted widget talks to the same handlers the components
 * suite and Storybook use rather than a network that is not there, and unmounts what a spec
 * rendered, so a component cannot survive into the next spec.
 */
import { cleanup } from "@solidjs/testing-library";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach } from "vitest";

serveMockFlowApi();

afterEach(() => {
  cleanup();
});

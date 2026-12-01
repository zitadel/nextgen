/**
 * The per-spec bootstrap every browser spec in this package runs.
 *
 * It serves the mock Flow API, so a mounted widget talks to the same handlers the components
 * suite and Storybook use rather than a network that is not there, and clears the document, so a
 * widget cannot survive into the next spec. This package mounts without a testing library, so the
 * teardown empties the body itself instead of calling a framework's `cleanup`.
 */
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach } from "vitest";

serveMockFlowApi();

afterEach(() => {
  document.body.innerHTML = "";
});

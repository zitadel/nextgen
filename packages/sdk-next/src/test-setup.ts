import { cleanup } from "@testing-library/react";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest-browser";
import { afterEach } from "vitest";

serveMockFlowApi();

afterEach(() => {
  cleanup();
});
